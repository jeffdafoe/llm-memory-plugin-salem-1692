package coordinator

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// reach.go — is a village really at its address (LLM-1638)? The browsers of players are sent
// there. The service asks for wire.AddressCheckPath at that address, with a nonce, and only the
// engine that has the key of the village knows the answer. So the address of somebody else
// fails, and so does one that nobody has.
//
// It is asked before the owner sees a request, at each connection, and once an hour.
//
// A stranger chooses where this call goes, so it can go to nothing but a public web server:
// see dialPublic. He reads one word about it, and nothing of the answer. One call is made at a
// time.

// reach is what is known of a village at its address.
type reach struct {
	tried, good time.Time // the last try ended, and the last one that was good; zero: never
	// notBefore is for a member: one that connects again and again, and whose address hangs,
	// may not keep the service busy.
	notBefore time.Time
	failing   time.Time // since when all tries failed, or zero
	problem   string    // of the last try: wire.Unreachable, wire.AnotherVillage or ""
	again     bool      // look at it now
	shut      string    // why the roads of a connected village are shut, or ""
}

var reachMessages = map[string]string{
	wire.Unreachable:    "nobody answers at the address of this village, or not over https with a good certificate",
	wire.AnotherVillage: "what answers at the address of this village is not this village",
}

func (r *reach) took(problem string, now time.Time) {
	r.tried, r.problem, r.again = now, problem, false
	switch {
	case problem == "":
		r.good, r.failing = now, time.Time{}
	case r.failing.IsZero():
		r.failing = now
	}
}

// due is when to look next. since is when there was first something to look at.
func (r *reach) due(since time.Time, every, again time.Duration) time.Time {
	at := since
	switch {
	case r.again || r.tried.IsZero():
	case r.problem != "":
		at = r.tried.Add(again)
	default:
		at = r.tried.Add(every)
	}
	if r.notBefore.After(at) {
		return r.notBefore
	}
	return at
}

// looked reports whether this village is looked for at its address: not an older engine, which
// does not know the question, and not our own one. That is on this server, and on some
// networks a server cannot call itself by its public name. One that was invited with a port in
// its address is not looked for either, because dialPublic goes to 443 only.
func (v *village) looked() bool {
	return v.link != nil && v.says != "" && !v.Own && strings.Count(v.Address, ":") == 1
}

func (h *hub) wakeReach() {
	select {
	case h.reachWake <- struct{}{}:
	default: // it is awake already
	}
}

// reachJob is one address to look at.
type reachJob struct {
	address string
	keyHash []byte
	took    func(problem string, now time.Time) // with the hub's lock
}

// nextReach is the next address to look at, or how long there is none. Members go before
// strangers.
func (h *hub) nextReach(now time.Time) (*reachJob, time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	wait := time.Hour
	due := func(at time.Time) bool {
		if early := at.Sub(now); early > 0 {
			wait = min(wait, early)
			return false
		}
		return true
	}
	if !h.ready {
		return nil, wait // the next install wakes
	}
	for _, v := range h.villages {
		if v.looked() && due(v.reach.due(time.Time{}, h.limits.reachEvery, h.limits.reachAgain)) {
			v.reach.notBefore = now.Add(h.limits.reachPause)
			l, address := v.link, v.Address
			return &reachJob{address, v.KeyHash, func(problem string, now time.Time) {
				if v.link == l && v.Address == address && v.looked() {
					h.reached(v, problem, now)
				}
			}}, 0
		}
	}
	// The one that has waited longest comes first, a new one or one that is tried again. So who
	// sends many new ones does not get before the others.
	var next *request
	var first time.Time
	for _, r := range h.requests {
		// Once it was good, it is not asked again: at the connection it will be.
		if !r.reach.good.IsZero() || r.insane != nil || r.deciding {
			continue
		}
		at := r.reach.due(r.since, 0, h.limits.reachAsker)
		if last, ok := h.looks[r.from]; ok && at.Before(last.Add(h.limits.reachSource)) {
			at = last.Add(h.limits.reachSource)
		}
		if due(at) && (next == nil || at.Before(first)) {
			next, first = r, at
		}
	}
	if next != nil {
		h.looks[next.from] = now
		return &reachJob{next.address, next.keyHash, next.reach.took}, 0
	}
	return nil, wait
}

// reached takes what was found of a connected village. It needs the hub's lock.
func (h *hub) reached(v *village, problem string, now time.Time) {
	if problem != "" && v.reach.failing.IsZero() {
		log.Printf("coordinator: %s is not at its address: %s", v.Name, reachMessages[problem])
	}
	v.reach.took(problem, now)
	before := v.reach.shut
	if problem == "" {
		v.reach.shut = ""
	} else if v.reach.shut == "" && now.Sub(v.reach.failing) >= h.limits.reachShut {
		// The others were looked for after the last failure.
		if problem == wire.AnotherVillage || h.reachesSince(now.Add(-2*h.limits.reachAgain)) {
			v.reach.shut = reachMessages[problem]
		} else {
			log.Printf("coordinator: no village can be reached at its address since %s. The fault may be here, so no road is shut", v.reach.failing.UTC().Format(time.DateTime))
		}
	}
	if problem == wire.Unreachable && v.reach.shut == "" {
		for _, other := range h.villages { // is it perhaps our own line?
			if other != v && other.reach.failing.IsZero() {
				other.reach.again = true
			}
		}
	}
	if v.reach.shut != before {
		h.judge(v.link)
	}
}

// reachesSince reports whether any village was found at its address since then.
func (h *hub) reachesSince(then time.Time) bool {
	for _, v := range h.villages {
		if !v.reach.good.Before(then) {
			return true
		}
	}
	return false
}

// keepReaching looks at the addresses until ctx ends.
func (s *Server) keepReaching(ctx context.Context) {
	h := s.hub
	for ctx.Err() == nil {
		job, wait := h.nextReach(h.diary.now())
		if job == nil {
			select {
			case <-ctx.Done():
			case <-h.reachWake:
			case <-time.After(wait):
			}
			continue
		}
		problem := s.lookAt(ctx, job.address, job.keyHash)
		if ctx.Err() != nil {
			return
		}
		h.mu.Lock()
		job.took(problem, h.diary.now())
		h.tellOwn() // the owner may see one more request now
		h.mu.Unlock()
	}
}

const reachWait = 5 * time.Second // for one look, with all that belongs to it

// lookAt asks at an address whether the engine with this key is there. It returns "" for yes.
func (s *Server) lookAt(ctx context.Context, address string, keyHash []byte) (problem string) {
	ctx, cancel := context.WithTimeout(ctx, reachWait)
	defer cancel()
	nonce := wire.Random(16)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+wire.AddressCheckPath+"?nonce="+url.QueryEscape(nonce), nil)
	if err != nil {
		return wire.Unreachable
	}
	req.Header.Set("User-Agent", "salem-coordinator")
	resp, err := s.outside.Do(req)
	if err != nil {
		return wire.Unreachable
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
	switch {
	case err != nil:
		return wire.Unreachable
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		return wire.Unreachable // the web server of a village whose engine is just starting
	}
	var answer wire.AddressCheck
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &answer) != nil || !hmac.Equal([]byte(answer.Proof), []byte(wire.Proof(keyHash, s.host, nonce))) {
		return wire.AnotherVillage
	}
	return ""
}

// newOutside is the client for lookAt. A connection is used once, because the next one is to
// another village.
func newOutside(dial func(context.Context, string, string) (net.Conn, error)) *http.Client {
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			Proxy: nil, DialContext: dial, DisableKeepAlives: true, DisableCompression: true,
			TLSHandshakeTimeout: reachWait, MaxResponseHeaderBytes: 16 << 10,
		},
	}
}

var errNotPublic = errors.New("this is no public address")

// dialPublic connects to public addresses on port 443 only. Control runs after the name was
// looked up and before the connection is made, for each address that is tried. So a name that
// leads into our own network, or that changes in between, gets nowhere.
func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	d := net.Dialer{Timeout: reachWait, Control: func(_, address string, _ syscall.RawConn) error {
		to, err := netip.ParseAddrPort(address)
		if err != nil || to.Port() != 443 || !isPublic(to.Addr()) {
			return errNotPublic
		}
		return nil
	}}
	return d.DialContext(ctx, network, address)
}

// globalIPv6 is all that is given out today.
var globalIPv6 = netip.MustParsePrefix("2000::/3")

// notPublic is what net/netip does not know as special. The IPv6 ones have an IPv4 address in
// them, or lead to one.
var notPublic = func() (list []netip.Prefix) {
	for _, p := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		list = append(list, netip.MustParsePrefix(p))
	}
	return list
}()

func isPublic(a netip.Addr) bool {
	a = a.Unmap()
	if a.Is6() && !globalIPv6.Contains(a) {
		return false
	}
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.Zone() != "" {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
