package coordinator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/villagename"
)

// wishes.go — the owners make the roads themselves (LLM-1626). A village has a wish for each
// village to which one of its signs leads. When two villages have a wish for each other
// there is a road, and it ends when one of the two wishes ends.
//
//   - The wishes are in the database. A village that is away, and a restart of the service,
//     change nothing: only the village itself takes a wish back, by a list without it.
//   - A road that `road join` made has no signs and needs none. When both villages have a
//     sign to each other it becomes a road of the signs, and from then on ends with them.
//   - `road part` is stronger: the pair is written down in the table parted, and signs do
//     not bring that road back. `road join` ends that.
//
// A connection only puts the last list of its village into memory. Server.keepWishes brings
// the database in line with it, so no message waits for the database, and of many changes in
// a short time only the last one is stored.
//
// None of this writes a stamp (stamp.go): a crash at the wrong moment would make the keys of
// all villages invalid, because somebody moved a sign. The stamp is there for the keys. After
// a restored backup each village sends its list again.

const wishSchema = `
CREATE TABLE IF NOT EXISTS wish ( -- a sign of a village leads to another one
	village  bigint NOT NULL REFERENCES village (id),
	leads_to bigint NOT NULL REFERENCES village (id),
	PRIMARY KEY (village, leads_to),
	CHECK (village <> leads_to)
);
CREATE TABLE IF NOT EXISTS parted ( -- no road here, whatever the signs say
	a bigint NOT NULL REFERENCES village (id),
	b bigint NOT NULL REFERENCES village (id),
	PRIMARY KEY (a, b),
	CHECK (a < b)
);
ALTER TABLE road ADD COLUMN IF NOT EXISTS by_signs boolean NOT NULL DEFAULT false;`

// WishRow says that a sign of Village leads to LeadsTo.
type WishRow struct{ Village, LeadsTo int64 }

// PairRow is two villages, the one with the smaller number first.
type PairRow struct{ A, B int64 }

func pairOf(a, b int64) PairRow { return PairRow{min(a, b), max(a, b)} }

func (t *Tables) loadWishes(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `SELECT village, leads_to FROM wish ORDER BY village, leads_to`)
	if err != nil {
		return err
	}
	if t.Wishes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[WishRow]); err != nil {
		return err
	}
	if rows, err = tx.Query(ctx, `SELECT a, b FROM parted ORDER BY a, b`); err != nil {
		return err
	}
	t.Parted, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PairRow])
	return err
}

// setWishes stores all wishes of a village (rows of the table village), and makes and ends
// the roads that follow from them. The key must still be the one that the village came with.
// changed is false if the database had them already.
func (s *Store) setWishes(ctx context.Context, v VillageRow, to []int64) (changed bool, err error) {
	if to == nil {
		to = []int64{} // nil would be NULL, and "not in NULL" is true for no row
	}
	err = s.locked(ctx, func(tx pgx.Tx, stamp string) error {
		var name string
		err := tx.QueryRow(ctx, `SELECT name FROM village WHERE id = $1 AND key_hash = $2`, v.Row, v.KeyHash).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return errKeyGone
		}
		if err != nil {
			return err
		}
		gone, err := tx.Exec(ctx, `DELETE FROM wish WHERE village = $1 AND NOT leads_to = ANY ($2)`, v.Row, to)
		if err != nil {
			return err
		}
		come, err := tx.Exec(ctx, `INSERT INTO wish (village, leads_to) SELECT $1, id FROM village WHERE id = ANY ($2) AND id <> $1 ON CONFLICT DO NOTHING`, v.Row, to)
		if err != nil {
			return err
		}
		if changed = gone.RowsAffected()+come.RowsAffected() > 0; !changed {
			return nil
		}
		if err := settleSigns(ctx, tx, Actor{Name: "the village " + name}); err != nil {
			return err
		}
		// The service reads the tables again, as after each change. The stamp is the old one.
		_, err = tx.Exec(ctx, `SELECT pg_notify($1, $2)`, changedChannel, stamp)
		return err
	})
	return changed && err == nil, err
}

// settleSigns brings the roads in line with the wishes: all roads, because that is as cheap
// as to find out which ones could be concerned. It is the last step of each change of the
// roads and wishes. by is who made that change.
func settleSigns(ctx context.Context, tx pgx.Tx, by Actor) error {
	for _, step := range []struct{ action, sql string }{
		{"a road ends, a sign is gone", `
			WITH changed AS (
				DELETE FROM road r WHERE by_signs AND NOT (
					EXISTS (SELECT FROM wish WHERE village = r.a AND leads_to = r.b) AND
					EXISTS (SELECT FROM wish WHERE village = r.b AND leads_to = r.a))
				RETURNING a, b)`},
		{"a road by two signs", `
			WITH changed AS (
				INSERT INTO road (a, b, by_signs)
				SELECT w.village, w.leads_to, true FROM wish w
				JOIN wish back ON back.village = w.leads_to AND back.leads_to = w.village
				WHERE w.village < w.leads_to
				AND NOT EXISTS (SELECT FROM parted p WHERE p.a = w.village AND p.b = w.leads_to)
				ON CONFLICT (a, b) DO UPDATE SET by_signs = true WHERE NOT road.by_signs
				RETURNING a, b)`},
	} {
		rows, err := tx.Query(ctx, step.sql+`
			SELECT x.name || ' - ' || y.name FROM changed JOIN village x ON x.id = changed.a JOIN village y ON y.id = changed.b ORDER BY 1`)
		if err != nil {
			return err
		}
		roads, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, road := range roads {
			if err := by.record(ctx, tx, step.action, road); err != nil {
				return err
			}
		}
	}
	return nil
}

// wishing is what the hub has of the wishes of one village.
type wishing struct {
	wishes map[int64]bool // as in the database, by VillageRow.Row
	// It is here and not in the link, so that a new connection does not start with a full
	// allowance. again is when the next change may be stored.
	wishAllowance wire.Allowance
	again         time.Time
	// wants is the last list that the village sent, and wantsKey the key that it came with.
	// They are here and not in the link too: a list that waits for the database is stored
	// also when the village has gone meanwhile. Without a wantsKey the village has said
	// nothing since the service started, and so has taken nothing back.
	wants    []string
	wantsKey []byte
}

// told is what one connection has of the list of the villages.
type told struct {
	newVillages bool           // the list must be looked at again
	villages    *wire.Villages // the one that was written last
	villagesAt  time.Time
	later       bool // a timer wakes the writer
}

// installWishes is a part of install.
func (h *hub) installWishes(t Tables) {
	for _, v := range h.villages {
		v.wishes = map[int64]bool{}
	}
	for _, w := range t.Wishes {
		if v := h.villages[w.Village]; v != nil {
			v.wishes[w.LeadsTo] = true
		}
	}
	h.parted = map[PairRow]bool{}
	for _, p := range t.Parted {
		h.parted[p] = true
	}
	h.wakeWishes() // a village that somebody wants may have its id only now
}

// tellVillages has the list written to all who have another one.
func (h *hub) tellVillages() {
	for _, v := range h.villages {
		if v.link != nil {
			v.link.newVillages = true
			v.link.poke()
		}
	}
}

// villagesFor is the list for a village if it must be written now, or nil. After a list the
// next one waits for a while, so that a village that comes and goes all the time does not
// keep the others busy.
func (h *hub) villagesFor(l *link) *wire.Villages {
	if !l.newVillages {
		return nil
	}
	if wait := h.limits.villages - time.Since(l.villagesAt); l.villages != nil && wait > 0 {
		if !l.later {
			l.later = true
			time.AfterFunc(wait, func() {
				h.mu.Lock()
				defer h.mu.Unlock()
				l.later = false
				l.poke()
			})
		}
		return nil
	}
	l.newVillages = false
	list := &wire.Villages{Type: wire.TypeVillages, Villages: []wire.Village{}}
	for _, v := range h.villages {
		if v == l.village || v.VillageID == "" || v.KeyHash == nil {
			continue
		}
		list.Villages = append(list.Villages, wire.Village{
			ID: v.VillageID, Name: v.Name, Online: v.link != nil,
			Wants: v.wishes[l.village.Row], Parted: h.parted[pairOf(v.Row, l.village.Row)],
		})
	}
	slices.SortFunc(list.Villages, func(a, b wire.Village) int { return strings.Compare(a.Name, b.Name) })
	if reflect.DeepEqual(l.villages, list) {
		return nil
	}
	l.villages, l.villagesAt = list, time.Now()
	return list
}

// parseWishes checks the list of a village. It does not say which villages there are.
func parseWishes(frame []byte) (wire.Wishes, error) {
	var w wire.Wishes // unknown fields are fine: a newer engine has them
	if json.Unmarshal(frame, &w) != nil || w.Villages == nil || len(w.Villages) > wire.MaxWishes {
		return w, errors.New("a list of wishes is not what it should be")
	}
	for _, raw := range w.Villages {
		if id, err := villagename.ParseID(raw); err != nil || id != raw {
			return w, errors.New("a list of wishes has something that is no village id")
		}
	}
	return w, nil
}

// wished takes the list of a connected village.
func (h *hub) wished(l *link, w wire.Wishes) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !l.ended {
		l.village.wants, l.village.wantsKey = w.Villages, l.keyHash
		h.wakeWishes()
	}
}

func (h *hub) wakeWishes() {
	select {
	case h.wishWake <- struct{}{}:
	default: // it is awake already
	}
}

// wishJob is the wishes of one village that the database does not have yet.
type wishJob struct {
	village *village
	row     VillageRow
	to      map[int64]bool
}

// nextWishes finds a village whose last list is another one than that of the database, or
// says how long there is nothing to do.
func (h *hub) nextWishes(now time.Time) (*wishJob, time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	wait := time.Hour
	if !h.ready {
		return nil, wait // the next install wakes
	}
	for _, v := range h.villages {
		if v.wantsKey == nil || !bytes.Equal(v.wantsKey, v.KeyHash) {
			continue
		}
		to := map[int64]bool{}
		for _, other := range h.villages {
			if other != v && other.VillageID != "" && slices.Contains(v.wants, other.VillageID) {
				to[other.Row] = true
			}
		}
		if maps.Equal(to, v.wishes) {
			continue
		}
		if early := v.again.Sub(now); early > 0 {
			wait = min(wait, early)
			continue
		}
		return &wishJob{v, v.VillageRow, to}, 0
	}
	return nil, wait
}

// triedWishes takes the end of a job. Only a change that was stored counts for the limit:
// not a failure, and not a list that the database had already. That happens when a refresh
// brought the wishes from just before the last change.
func (h *hub) triedWishes(job *wishJob, changed bool, err error, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	v := job.village
	if err != nil {
		v.again = now.Add(h.limits.wishRetry)
		return
	}
	v.again = now
	if changed {
		v.again = now.Add(v.wishAllowance.Spend(h.limits.wishCost, 1, h.limits.wishBurst, now))
	}
	v.wishes = job.to // the refresh that follows has the same
	h.tellVillages()
}

// keepWishes stores the wishes until ctx ends.
func (s *Server) keepWishes(ctx context.Context) {
	h := s.hub
	for ctx.Err() == nil {
		job, wait := h.nextWishes(time.Now())
		if job == nil {
			select {
			case <-ctx.Done():
			case <-h.wishWake:
			case <-time.After(wait):
			}
			continue
		}
		writing, cancel := context.WithTimeout(ctx, h.limits.wishWrite)
		changed, err := s.store.setWishes(writing, job.row, slices.Collect(maps.Keys(job.to)))
		cancel()
		h.triedWishes(job, changed, err, time.Now())
		if err != nil && ctx.Err() == nil {
			log.Printf("coordinator: store where the signs of %s lead: %v. Trying again", job.row.Name, err)
		}
	}
}

type wishView struct {
	Village string `json:"village"`
	LeadsTo string `json:"leads_to"`
}

type pairView struct {
	A string `json:"a"`
	B string `json:"b"`
}

// wishViews is, for the overview, the wishes that have no road, and the pairs that `road
// part` keeps apart.
func (h *hub) wishViews() (wishes []wishView, parted []pairView) {
	wishes, parted = []wishView{}, []pairView{}
	roads := map[PairRow]bool{}
	for _, r := range h.roads {
		roads[pairOf(r.a.Row, r.b.Row)] = true
	}
	for _, v := range h.villages {
		for row := range v.wishes {
			if to := h.villages[row]; to != nil && !roads[pairOf(v.Row, row)] {
				wishes = append(wishes, wishView{v.Name, to.Name})
			}
		}
	}
	for p := range h.parted {
		if a, b := h.villages[p.A], h.villages[p.B]; a != nil && b != nil {
			parted = append(parted, pairView{a.Name, b.Name})
		}
	}
	slices.SortFunc(wishes, func(a, b wishView) int { return strings.Compare(a.Village+"\n"+a.LeadsTo, b.Village+"\n"+b.LeadsTo) })
	slices.SortFunc(parted, func(a, b pairView) int { return strings.Compare(a.A+"\n"+a.B, b.A+"\n"+b.B) })
	return wishes, parted
}
