package coordinator

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// requests.go — villages that ask to join, and what the owner of the coordinator decides
// (LLM-1638). Anybody can ask, so everybody here is a stranger.
//
//   - A request is in memory only. A stranger writes nothing into the database, and nothing in
//     his own words into the log. After a restart of the service the engines ask again by
//     themselves, within half a minute.
//   - It reserves no name and is in no list of villages.
//   - The owner sees it when all that can be checked is good: the village is sane, and it is
//     at its address (reach.go).
//   - The code is what the two owners compare. It is made with a secret of this coordinator,
//     so nobody can look for a second key with the same code at home. It is for the key, the
//     id, the name and the address together: when one of them changes, it is another code, and
//     an approval of the old one finds nothing.
//   - All is decided here, in the running service. A command asks it over a socket file
//     (local.go). Only here is known who asks and who is connected.

const joinSchema = `
ALTER TABLE village ADD COLUMN IF NOT EXISTS key_before bytea; -- the hash of the last key that ended
ALTER TABLE village ADD COLUMN IF NOT EXISTS revoked_at timestamptz;
ALTER TABLE village ADD COLUMN IF NOT EXISTS own boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX IF NOT EXISTS village_own ON village (own) WHERE own;
ALTER TABLE state ADD COLUMN IF NOT EXISTS code_secret text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS declined ( -- requests that the owner refused
	key_hash bytea PRIMARY KEY,
	at       timestamptz NOT NULL DEFAULT now()
);`

const (
	declinedKept = 30 * 24 * time.Hour // the refused engine reads it once and stops by itself
	decidedKept  = time.Hour
)

func (t *Tables) loadDeclined(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `SELECT key_hash FROM declined WHERE at > now() - make_interval(secs => $1)`, declinedKept.Seconds())
	if err != nil {
		return err
	}
	t.Declined, err = pgx.CollectRows(rows, pgx.RowTo[[]byte])
	return err
}

// What the coordinator knows of a village that asks.
const (
	knownNew     = wire.KnownNew
	knownMember  = wire.KnownMember
	knownBack    = wire.KnownBack
	knownSameKey = wire.KnownSameKey
	knownRevoked = wire.KnownRevoked
)

// request is a village that asks to join.
type request struct {
	keyHash           []byte
	id, name, address string
	code              string
	from              netip.Prefix
	since, seen       time.Time
	known             string
	insane            *wire.Refusal // why the owner does not see it yet, or nil
	reach             reach
	deciding          bool // an approval or a refusal is being stored
	// member and memberKey are the row that the village has already, as it was when the owner
	// decided. Only for the database.
	member    bool
	memberKey []byte
}

// failed: something is wrong with it, and not only that nobody has looked yet.
func (r *request) failed() bool { return r.insane != nil || r.reach.problem != "" }

// ready: the owner may see it and decide.
func (r *request) ready() bool { return r.insane == nil && !r.reach.good.IsZero() }

// requesting is what the hub has of the requests.
type requesting struct {
	requests map[string]*request // by the hash of the key
	// declined is the keys that the owner refused. The keys and not the villages: every member
	// knows the id of the others, and somebody who is refused with it may not keep the real one
	// out.
	declined   [][]byte
	codeSecret string
	// decided is what became of the last codes, for somebody who decides a second time.
	decided map[string]decision
	// looks is when the last look at an address began for a request from there.
	looks map[netip.Prefix]time.Time
	// reachWake has room for one value: "there may be an address to look at".
	reachWake chan struct{}
	// decisions is what the admins of our own village have decided (own.go).
	decisions chan ownDecision
}

type decision struct {
	approved bool
	keyHash  []byte
	at       time.Time
}

func newRequesting() requesting {
	return requesting{requests: map[string]*request{}, decided: map[string]decision{}, looks: map[netip.Prefix]time.Time{}, reachWake: make(chan struct{}, 1), decisions: make(chan ownDecision, 8)}
}

// installRequests is a part of install.
func (h *hub) installRequests(t Tables) {
	h.declined, h.codeSecret = t.Declined, t.CodeSecret
	for key, r := range h.requests {
		// It may be approved, or the owner has ended its connection, or the name is taken now.
		if known, no := h.standing(r.keyHash, r.id, r.name, r.address); no == nil && !h.isKey(r.keyHash) {
			r.known = known
		} else if !r.deciding {
			delete(h.requests, key)
		}
	}
	h.wakeReach()
	h.tellOwn()
}

func (h *hub) isKey(hash []byte) bool {
	for _, v := range h.villages {
		if v.KeyHash != nil && bytes.Equal(v.KeyHash, hash) {
			return true
		}
	}
	return false
}

// hasRefused also looks at the last decisions. A refusal makes no new stamp, so the service can
// take the notice of an older change for it, and have the tables from before for a moment.
func (h *hub) hasRefused(keyHash []byte) bool {
	for _, d := range h.decided {
		if !d.approved && bytes.Equal(d.keyHash, keyHash) {
			return true
		}
	}
	return slices.ContainsFunc(h.declined, func(hash []byte) bool { return bytes.Equal(hash, keyHash) })
}

// standing is what is known of a village that comes with a key that is not valid, or why it
// cannot even ask.
func (h *hub) standing(keyHash []byte, id, name, address string) (known string, no *wire.Refusal) {
	refuse := func(reason, format string, args ...any) (string, *wire.Refusal) {
		return "", &wire.Refusal{Refused: reason, Message: fmt.Sprintf(format, args...)}
	}
	var its, namesake *village
	for _, v := range h.villages {
		if v.VillageID == id {
			its = v
		} else if villagename.Key(v.Name) == villagename.Key(name) {
			namesake = v
		}
		// One that was invited and never came has no id. After a restored database it needs a new
		// invitation.
		if v.VillageID == "" || !bytes.Equal(v.KeyBefore, keyHash) {
			continue
		}
		switch {
		case v.RevokedAt != nil:
			return refuse(wire.Revoked, "the owner of the coordinator has ended the connection of this village")
		case v.KeyHash != nil:
			return refuse(wire.Revoked, "this village has a newer key")
		case v.VillageID != id:
			return refuse(wire.AnotherID, "this key belongs to a village with another id")
		}
		// A key that was replaced since the backup looks the same. Whoever has got hold of it is
		// not at the address of the village.
		if v.Address == address {
			known = knownSameKey
		}
	}
	switch {
	case its != nil && its.link != nil:
		return refuse(wire.InUse, "this village is connected already. Does a copy of it run somewhere?")
	case its != nil && its.Name != name:
		return refuse(wire.AnotherName, "this village is known here as %s", its.Name)
	case namesake != nil:
		return refuse(wire.NameTaken, "this village is called %s, and another village has that name. Its owner must choose another one", name)
	case h.hasRefused(keyHash):
		return refuse(wire.Declined, "the owner of the coordinator has refused this village")
	case its == nil || known == knownSameKey:
	case its.KeyHash != nil:
		known = knownMember
	case its.RevokedAt != nil:
		known = knownRevoked
	default:
		known = knownBack
	}
	return known, nil
}

// codeLetters has no I, L, O and U, which are easily read as something else.
var codeLetters = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// codeOf is the code of a request, like K7QM-2XRD.
func (h *hub) codeOf(r *request) string {
	mac := hmac.New(sha256.New, []byte(h.codeSecret))
	for _, part := range []string{string(r.keyHash), r.id, r.name, r.address} {
		fmt.Fprintf(mac, "%d:%s", len(part), part) // with the length, so that no part can run into the next
	}
	code := codeLetters.EncodeToString(mac.Sum(nil)[:5])
	return code[:4] + "-" + code[4:]
}

// tidyCode takes a code as people write it.
func tidyCode(raw string) string {
	code := strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(raw))
	if len(code) != 8 {
		return ""
	}
	return code[:4] + "-" + code[4:]
}

// source is what counts as one address for the limit: whoever has an IPv6 address has
// very many of them. Without nginx in front it is the zero value for everybody.
func source(realIP string) netip.Prefix {
	address, err := netip.ParseAddr(realIP)
	if err != nil {
		return netip.Prefix{}
	}
	address = address.Unmap()
	bits := 48
	if address.Is4() {
		bits = 32
	}
	prefix, _ := address.Prefix(bits)
	return prefix
}

// asksToJoin takes a login with a key that is not valid and an address: a request. It returns why
// there is no connection, which is always something. It needs the hub's lock.
func (h *hub) asksToJoin(in login, from netip.Prefix, now time.Time) *wire.Refusal {
	defer h.tellOwn() // whatever it changes
	key := string(in.keyHash)
	// Whatever is not a good request is forgotten, also if it was one before.
	no := func(reason, format string, args ...any) *wire.Refusal {
		if r := h.requests[key]; r != nil && !r.deciding {
			delete(h.requests, key)
		}
		return &wire.Refusal{Refused: reason, Message: fmt.Sprintf(format, args...)}
	}
	name, err := villagename.Parse(in.report.Name)
	if err != nil || name != in.report.Name {
		return no(wire.BadRequest, "the village has no good name")
	}
	address, err := parseAddress(in.address)
	if err != nil || address != in.address || strings.Count(address, ":") > 1 { // the one of https:
		return no(wire.BadRequest, "the address of the village must be like https://village.example.com, without a port")
	}

	known, refusal := h.standing(in.keyHash, in.id, name, address)
	if refusal != nil {
		return no(refusal.Refused, "%s", refusal.Message)
	}

	r := &request{keyHash: in.keyHash, id: in.id, name: name, address: address, from: from, since: now, known: known}
	r.code = h.codeOf(r)
	if old := h.requests[key]; old != nil && old.code == r.code {
		old.known, r = r.known, old
	} else {
		if old != nil {
			if old.deciding {
				return &wire.Refusal{Refused: wire.Unavailable, Message: "the coordinator is just deciding about this village"}
			}
			// Other details of the same village. The old code is gone with it.
			delete(h.requests, key)
			r.from = old.from
		}
		if !h.roomFor(r, now) {
			return no(wire.Full, "too many villages wait here already")
		}
		for _, other := range h.requests {
			if other.code == r.code {
				return no(wire.Full, "make another key, this one looks like that of somebody else")
			}
		}
		h.requests[key] = r
		h.diary.happened(eventAsked, "", "", "", "a village asks to join")
	}
	// from stays the first one, or somebody with two addresses could make room again and again.
	r.seen, r.insane = now, h.insaneAsker(in.report)
	switch {
	case r.insane != nil:
		return r.insane
	case r.reach.problem != "":
		return &wire.Refusal{Refused: r.reach.problem, Message: reachMessages[r.reach.problem]}
	case r.reach.good.IsZero():
		h.wakeReach()
		return &wire.Refusal{Refused: wire.Checking, Message: "the coordinator is looking whether the village is at " + r.address}
	}
	return &wire.Refusal{Refused: wire.Waiting, Message: "the owner of the coordinator has not answered yet", Code: r.code}
}

// roomFor reports whether one more request can wait. A village that comes back after a
// restored database does not count: there are only so many of them, and no stranger may keep
// them out.
func (h *hub) roomFor(r *request, now time.Time) bool {
	h.forgetRequests(now)
	if r.known == knownSameKey {
		return true
	}
	all, from := 0, 0
	var idle *request // the one that gives way: who cannot be shown to the owner before who is idle
	for _, other := range h.requests {
		if other.known == knownSameKey {
			continue
		}
		all++
		if other.from == r.from {
			from++
		}
		if other.deciding || !other.failed() && now.Sub(other.seen) < h.limits.requestIdle {
			continue
		}
		if idle == nil || other.failed() && !idle.failed() || other.failed() == idle.failed() && other.seen.Before(idle.seen) {
			idle = other
		}
	}
	if from >= h.limits.requestsFrom {
		return false
	}
	if all >= h.limits.requests {
		if idle == nil {
			return false
		}
		delete(h.requests, string(idle.keyHash))
	}
	return true
}

func (h *hub) forgetRequests(now time.Time) {
	for key, r := range h.requests {
		if !r.deciding && now.Sub(r.seen) >= h.limits.requestKept {
			delete(h.requests, key)
			h.tellOwn()
		}
	}
	for from, at := range h.looks {
		if now.Sub(at) >= h.limits.reachSource {
			delete(h.looks, from)
		}
	}
	for code, d := range h.decided {
		if now.Sub(d.at) >= decidedKept {
			delete(h.decided, code)
		}
	}
}

// RequestView is a request as the owner of the coordinator sees it. All texts have the shape
// of a village name or of an address.
type RequestView struct {
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Address  string    `json:"address"`
	Since    time.Time `json:"since"`
	LastSeen time.Time `json:"last_seen"`
	Known    string    `json:"known"` // one of the known... words
	Warning  string    `json:"warning,omitempty"`
}

// readyRequests is all requests that can be decided, the oldest first. It needs the hub's lock.
func (h *hub) readyRequests() []*request {
	ready := []*request{}
	for _, r := range h.requests {
		if r.ready() {
			ready = append(ready, r)
		}
	}
	slices.SortFunc(ready, func(a, b *request) int {
		if c := a.since.Compare(b.since); c != 0 {
			return c
		}
		return strings.Compare(a.code, b.code)
	})
	return ready
}

// requestViews is all requests that can be decided, the oldest first, and how many others
// there are.
func (h *hub) requestViews() (ready []RequestView, others int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.forgetRequests(h.diary.now())
	out := []RequestView{}
	for _, r := range h.readyRequests() {
		view := RequestView{Code: r.code, Name: r.name, Address: r.address, Since: r.since.UTC(), LastSeen: r.seen.UTC(), Known: r.known}
		switch r.known {
		case knownMember:
			view.Warning = r.name + " is a member already. This ends the key that it has."
		case knownBack:
			view.Warning = r.name + " was here before, and comes with another key."
		case knownRevoked:
			view.Warning = "You have ended the connection of " + r.name + " before."
		case knownSameKey:
			view.Warning = r.name + " has the key from before the database was restored, so no code must be compared. Have you ended its connection or given it a new key since that backup?"
		}
		out = append(out, view)
	}
	return out, len(h.requests) - len(out)
}

// errNotStored: the database did not say that the decision is stored.
var errNotStored = errors.New("the database did not answer")

// onlyNew is decide's onlyKnown for a village that nobody knows, because knownNew is "".
const onlyNew = "new"

// decide approves or refuses the request with a code. With onlyKnown it does so only while the
// request is of that kind, "" is for any. live is false when it is stored, and
// the service does not work with it yet. A RefusedError is for the person who decided.
func (s *Server) decide(ctx context.Context, rawCode string, approve bool, onlyKnown string, by Actor) (live bool, err error) {
	h, code := s.hub, tidyCode(rawCode)
	h.mu.Lock()
	r, member, err := h.beginDecision(code, approve, onlyKnown)
	if err != nil || r == nil {
		h.mu.Unlock()
		return err == nil, err // r is nil: it is done already
	}
	asked := *r // for the database, which works without the lock
	if member != nil {
		asked.member, asked.memberKey = true, member.KeyHash
	}
	h.mu.Unlock()
	stored := false
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		r.deciding = false
		if member != nil {
			member.deciding = false
		}
		if stored {
			delete(h.requests, string(r.keyHash))
			h.decided[code] = decision{approve, r.keyHash, h.diary.now()}
			h.tellOwn()
		}
	}()
	store := s.store.As(by)
	live, err = store.Confirm(ctx, confirmWait, func() (string, error) {
		if approve {
			return store.approve(ctx, &asked)
		}
		return store.decline(ctx, &asked)
	})
	var no *RefusedError
	switch {
	case err == nil:
		stored = true
	case !errors.As(err, &no):
		log.Printf("coordinator: a decision by %s: %v", by.Name, err)
		err = errNotStored
	}
	return live, err
}

// beginDecision finds the request and holds it, and the village that it is about, until the
// decision is stored. Nobody can log in as this village meanwhile. It returns nil for a
// decision that was made already. It needs the hub's lock.
func (h *hub) beginDecision(code string, approve bool, onlyKnown string) (*request, *village, error) {
	if !h.ready {
		return nil, nil, refused("the coordinator is not ready")
	}
	h.forgetRequests(h.diary.now())
	var r *request
	for _, other := range h.requests {
		if other.code == code && other.ready() {
			r = other
		}
	}
	d, was := h.decided[code]
	switch {
	case r == nil && was && d.approved == approve:
		return nil, nil, nil
	case r == nil && was && d.approved:
		return nil, nil, refused("this village was approved already. To end its connection, revoke it")
	case r == nil && was:
		return nil, nil, refused("this village was refused already. It can ask again with another key")
	case r == nil:
		return nil, nil, refused("no village asks with this code now. Its owner can read the code in his panel")
	case onlyKnown != "" && r.known != onlyKnown && (onlyKnown != onlyNew || r.known != knownNew):
		return nil, nil, refused("something about %s has just changed. Look at the list again", r.name)
	}
	for _, other := range h.requests { // r itself, or another one with the same id
		if other.deciding && other.id == r.id {
			return nil, nil, refused("somebody else is just deciding about %s", r.name)
		}
	}
	var member *village
	for _, v := range h.villages {
		if v.VillageID == r.id {
			member = v
		}
	}
	if member != nil {
		if approve && member.link != nil {
			return nil, nil, refused("%s is connected now, with another key. Revoke that one first", r.name)
		}
		if member.deciding {
			return nil, nil, refused("%s is just connecting. Look at the list again in a moment", r.name)
		}
		member.deciding = true
	}
	r.deciding = true
	return r, member, nil
}

// approveKnown approves all villages that came back with the key from before the database was
// restored. It returns the names of those that it let in.
func (s *Server) approveKnown(ctx context.Context, by Actor) (names []string, err error) {
	views, _ := s.hub.requestViews()
	for _, view := range views {
		if view.Known != knownSameKey {
			continue
		}
		if _, err := s.decide(ctx, view.Code, true, knownSameKey, by); err != nil {
			return names, fmt.Errorf("%s: %w", view.Name, err)
		}
		names = append(names, view.Name)
	}
	return names, nil
}

// approve gives the village of a request a row with its key, or its old row this key.
func (s *Store) approve(ctx context.Context, r *request) (string, error) {
	return s.change(ctx, "approve", func(tx pgx.Tx) (string, error) {
		if err := s.by.stillOwn(ctx, tx); err != nil {
			return "", err
		}
		about := r.name + ", " + r.address + ", " + r.code
		var other string
		err := tx.QueryRow(ctx, `SELECT name FROM village WHERE village_id IS DISTINCT FROM $1 AND (name_key = $2 OR address = $3 AND key_hash IS NOT NULL) LIMIT 1`,
			r.id, villagename.Key(r.name), r.address).Scan(&other)
		if err == nil {
			return "", refused("%s has this name or this address already", other)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		// The list that the owner looked at may be older than the last command on the server.
		var changed bool
		if err := tx.QueryRow(ctx, `SELECT $2 <> EXISTS (SELECT FROM village WHERE village_id = $1 AND key_hash IS NOT DISTINCT FROM $3 AND (revoked_at IS NOT NULL) = $4
				AND ($5 = false OR key_before = $6 AND address = $7))
			OR NOT $2 AND EXISTS (SELECT FROM village WHERE village_id = $1)`,
			r.id, r.member, r.memberKey, r.known == knownRevoked, r.known == knownSameKey, r.keyHash, r.address).Scan(&changed); err != nil {
			return "", err
		}
		if changed {
			return "", refused("something about %s has just changed. Look at the list again", r.name)
		}
		// Whoever is our own village decides about all others. Every member knows its id and its name,
		// so somebody else could ask as this village, from another address.
		moved, err := tx.Exec(ctx, `UPDATE village SET own = false WHERE village_id = $1 AND own AND address <> $2`, r.id, r.address)
		if err != nil {
			return "", err
		}
		if moved.RowsAffected() > 0 {
			about += ". It has another address, so it is not the coordinator's own village any more"
		}
		var name string
		err = tx.QueryRow(ctx, `UPDATE village SET key_before = coalesce(key_hash, key_before), key_hash = $2, address = $3, revoked_at = NULL WHERE village_id = $1 RETURNING name`,
			r.id, r.keyHash, r.address).Scan(&name)
		switch {
		case err == nil && name != r.name: // the change is taken back
			return "", refused("this village is known here as %s", name)
		case err == nil || !errors.Is(err, pgx.ErrNoRows):
			return about, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO village (name, name_key, address, key_hash, village_id) VALUES ($1, $2, $3, $4, $5)`,
			r.name, villagename.Key(r.name), r.address, r.keyHash, r.id)
		return about, err
	})
}

// decline writes down that a request was refused. It changes no key, so it makes no new
// stamp: see wishes.go.
func (s *Store) decline(ctx context.Context, r *request) (string, error) {
	var stamp string
	err := s.locked(ctx, func(tx pgx.Tx, now string) error {
		if err := s.by.stillOwn(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM declined WHERE at < now() - make_interval(secs => $1)`, declinedKept.Seconds()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO declined (key_hash) VALUES ($1) ON CONFLICT (key_hash) DO UPDATE SET at = now()`, r.keyHash); err != nil {
			return err
		}
		// One that comes back after a restored database was a member. The owner refuses it because
		// he had ended its connection, and the backup does not know that.
		if r.known == knownSameKey {
			if _, err := tx.Exec(ctx, `UPDATE village SET revoked_at = now() WHERE village_id = $1 AND key_hash IS NULL AND key_before = $2`, r.id, r.keyHash); err != nil {
				return err
			}
		}
		if err := s.by.record(ctx, tx, "refuse", r.name+", "+r.address+", "+r.code); err != nil {
			return err
		}
		stamp = now
		_, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, changedChannel, now)
		return err
	})
	return stamp, err
}

// SetOwn says which village is the one on the coordinator's own server. There is one at most.
// Only a command on the server does this.
func (s *Store) SetOwn(ctx context.Context, name string) (string, error) {
	return s.change(ctx, "own village", func(tx pgx.Tx) (about string, err error) {
		if _, err := tx.Exec(ctx, `UPDATE village SET own = false WHERE own`); err != nil {
			return "", err
		}
		err = tx.QueryRow(ctx, `UPDATE village SET own = true WHERE name_key = $1 RETURNING name`, villagename.Key(name)).Scan(&about)
		return about, noVillage(err, name)
	})
}
