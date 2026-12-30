package coordinator

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// requests_test.go — the rows of the walk tables of LLM-1638: villages that ask to join. The
// service, the database and the sockets are real. What answers at the addresses of the
// villages is a stand-in, but for the tests of reach.go at the end.

const (
	ipswichID = "44444444-4444-4444-8444-444444444444"
	rowleyID  = "55555555-5555-4555-8555-555555555555"
)

// town is a village that asks to join.
type town struct {
	name, id, address, key, from string
	report                       string // more fields of its report
}

func newTown(name, id string) *town {
	return &town{name: name, id: id, address: "https://" + strings.ToLower(name) + ".example.com", key: wire.NewKey(), from: "198.51.100.7"}
}

func (v *town) header() http.Header {
	return http.Header{
		"Authorization": {"Bearer " + v.key}, wire.HeaderVillageID: {v.id}, wire.HeaderProtocol: {wire.Protocol},
		wire.HeaderReport:  {fmt.Sprintf(`{"name":%q%s}`, v.name, v.report)},
		wire.HeaderAddress: {v.address}, "X-Real-Ip": {v.from},
	}
}

// web is what answers at the addresses.
type web struct {
	mu    sync.Mutex
	at    map[string]string // address → the key of the engine there. "down" does not answer
	calls map[string]int
}

func (w *web) RoundTrip(r *http.Request) (*http.Response, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	address := "https://" + r.URL.Host
	w.calls[address]++
	key, there := w.at[address]
	if key == "down" || r.URL.Path != wire.AddressCheckPath {
		return nil, io.ErrUnexpectedEOF
	}
	status, body := http.StatusNotFound, "no such page"
	if there {
		hash, _ := wire.HashKey(key)
		data, _ := json.Marshal(wire.AddressCheck{Proof: wire.Proof(hash, "", r.URL.Query().Get("nonce"))})
		status, body = http.StatusOK, string(data)
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func (w *web) put(address, key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.at[address] = key
}

func (w *web) called(address string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls[address]
}

type gate struct {
	*service
	web *web
}

func (g *gate) use(s *service) *gate {
	s.outside = &http.Client{Transport: g.web}
	s.hub.limits.reachSource, s.hub.limits.reachPause = 0, 0
	return &gate{s, g.web}
}

// newGate looks at the addresses without a pause, but for the tests that are about it.
func newGate(t *testing.T) *gate {
	g := &gate{web: &web{at: map[string]string{}, calls: map[string]int{}}}
	return g.use(newService(t))
}

func (h *hub) views() []RequestView {
	ready, _ := h.requestViews()
	return ready
}

func startGate(t *testing.T) *gate {
	t.Helper()
	g := newGate(t)
	g.serve("127.0.0.1:0")
	return g
}

// again is the same coordinator after a restart.
func (g *gate) again() *gate {
	g.t.Helper()
	g.stop()
	next := g.use(&service{t: g.t, Server: NewServer(g.store), keys: g.keys})
	next.serve("127.0.0.1:0")
	return next
}

// login is one try of a village: "" for a connection, or the reason.
func (g *gate) login(v *town) string {
	g.t.Helper()
	_, refused := g.dial(v.header())
	return refused
}

// waits has a village ask until the owner can see it, and returns its code.
func (g *gate) waits(v *town) string {
	g.t.Helper()
	g.web.put(v.address, v.key)
	g.eventually(v.name+" waits", func() bool { return g.login(v) == wire.Waiting })
	for _, r := range g.hub.views() {
		if r.Name == v.name && r.Address == v.address {
			return r.Code
		}
	}
	g.t.Fatalf("%s waits, and the owner does not see it", v.name)
	return ""
}

func (g *gate) decides(code string, approve bool) error {
	g.t.Helper()
	live, err := g.decide(g.t.Context(), code, approve, "", Actor{Name: "goody"})
	if err == nil && !live {
		g.t.Error("the service does not work with it")
	}
	return err
}

func (g *gate) seen() string {
	var names []string
	for _, r := range g.hub.views() {
		names = append(names, strings.TrimSuffix(r.Name+" "+r.Known, " "))
	}
	return strings.Join(names, ", ")
}

func TestAVillageJoins(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	before := load(t, g.store).Stamp
	ipswich := newTown("Ipswich", ipswichID)
	if got := g.login(ipswich); got != wire.Checking {
		t.Errorf("the first login: %q", got)
	}
	g.eventually("nobody is there", func() bool { return g.login(ipswich) == wire.AnotherVillage })
	if g.seen() != "" {
		t.Errorf("the owner sees %s", g.seen())
	}
	rowley := newTown("Rowley", rowleyID)
	code := g.waits(rowley)
	if code != g.waits(rowley) || tidyCode(strings.ToLower(strings.ReplaceAll(code, "-", " "))) != code {
		t.Errorf("the code %s", code)
	}
	if after := load(t, g.store); after.Stamp != before || len(after.Villages) != 3 {
		t.Error("a stranger has changed the database")
	}

	// It is in no list and has no road.
	salem := g.connect("Salem")
	g.eventually("the list of the villages", func() bool { return salem.list.Load() != nil })
	if list, _ := json.Marshal(salem.list.Load()); strings.Contains(string(list), "Rowley") {
		t.Errorf("Salem sees %s", list)
	}

	// R3: the same code after a restart.
	g = g.again()
	if again := g.waits(rowley); again != code {
		t.Errorf("after a restart the code is %s and not %s", again, code)
	}
	if err := g.decides("0000-0000", true); err == nil {
		t.Error("a code that nobody has")
	}
	if err := g.decides(code, true); err != nil {
		t.Fatal(err)
	}
	if err := g.decides(code, true); err != nil { // R7
		t.Errorf("a second approval: %v", err)
	}
	if err := g.decides(code, false); err == nil { // R8
		t.Error("it was refused after the approval")
	}
	if got := g.login(rowley); got != "" {
		t.Errorf("after the approval: %q", got)
	}
	v, _ := load(t, g.store).Village("Rowley")
	if v.VillageID != rowleyID || v.Address != rowley.address {
		t.Errorf("%+v", v)
	}
	history, err := g.store.History(t.Context(), 1<<60)
	if err != nil || history[0].Action != "approve" || history[0].Who != "goody" || history[0].About != "Rowley, https://rowley.example.com, "+code {
		t.Errorf("%v, %+v", err, history[0])
	}
}

func TestAVillageIsRefused(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	rowley := newTown("Rowley", rowleyID)
	code, before := g.waits(rowley), load(t, g.store).Stamp
	if err := g.decides(code, false); err != nil {
		t.Fatal(err)
	}
	if got := g.login(rowley); got != wire.Declined || g.seen() != "" {
		t.Errorf("%q, %s", got, g.seen())
	}
	if load(t, g.store).Stamp != before {
		t.Error("a refusal makes a new stamp")
	}
	// R17: with another key it is another request. The refused one stays refused.
	g = g.again()
	refusedKey := rowley.key
	rowley.key = wire.NewKey()
	next := g.waits(rowley)
	if next == code {
		t.Error("another key has the same code")
	}
	if err := g.decides(next, true); err != nil {
		t.Fatal(err)
	}
	if got := g.login(rowley); got != "" {
		t.Error(got)
	}
	rowley.key = refusedKey
	if got := g.login(rowley); got != wire.InUse && got != wire.Declined {
		t.Errorf("the refused key: %q", got)
	}
}

// A refusal has no stamp of its own, so the service can take an older change for it, and still
// have the tables from before. The refused village may not ask again in that moment.
func TestARefusalCountsAtOnce(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	rowley := newTown("Rowley", rowleyID)
	code, before := g.waits(rowley), load(t, g.store)
	if err := g.decides(code, false); err != nil {
		t.Fatal(err)
	}
	g.hub.install(before)
	if got := g.login(rowley); got != wire.Declined || g.seen() != "" {
		t.Errorf("%q, %s", got, g.seen())
	}
}

// Rows R11 to R14, and what a member can be.
func TestWhoAsks(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	g.connect("Salem")
	g.connect("Beverly").CloseNow()
	g.eventually("Beverly is away", func() bool {
		g.hub.mu.Lock()
		defer g.hub.mu.Unlock()
		for _, v := range g.hub.villages {
			if v.Name == "Beverly" {
				return v.link == nil && v.VillageID != ""
			}
		}
		return false
	})
	asks := func(change func(v *town)) string {
		v := newTown("Rowley", rowleyID)
		change(v)
		return g.login(v)
	}
	for what, tc := range map[string]struct {
		change func(v *town)
		want   string
	}{
		"R11 the name of a member":             {func(v *town) { v.name = "Beverly" }, wire.NameTaken},
		"a name that looks the same":           {func(v *town) { v.name = "Bev-Erly" }, wire.NameTaken},
		"the name of one that was invited":     {func(v *town) { v.name, v.id = "Lynn", lynnID }, wire.NameTaken},
		"R13 the id of a connected member":     {func(v *town) { v.name, v.id = "Salem", salemID }, wire.InUse},
		"the id of a member with another name": {func(v *town) { v.id = beverlyID }, wire.AnotherName},
		"no id":                                {func(v *town) { v.id = "x" }, wire.BadRequest},
		"no name":                              {func(v *town) { v.name = "" }, wire.BadRequest},
		"a name that is none":                  {func(v *town) { v.name = "Isle of Wight" }, wire.BadRequest},
		"no https":                             {func(v *town) { v.address = "http://a.example" }, wire.BadRequest},
		"a path":                               {func(v *town) { v.address = "https://a.example/x" }, wire.BadRequest},
		"a login":                              {func(v *town) { v.address = "https://me@a.example" }, wire.BadRequest},
		"a port":                               {func(v *town) { v.address = "https://a.example:5432" }, wire.BadRequest},
		"no JSON":                              {func(v *town) { v.report = "," }, wire.BadRequest},
		"no key":                               {func(v *town) { v.key = "" }, wire.WrongKey},
		"it cannot save":                       {func(v *town) { v.report = `,"saved":false` }, wire.CannotSave},
	} {
		if got := asks(tc.change); got != tc.want {
			t.Errorf("%s: %q, want %q", what, got, tc.want)
		}
	}
	old := newTown("Rowley", rowleyID).header()
	old.Del(wire.HeaderAddress)
	if _, got := g.dial(old); got != wire.WrongKey {
		t.Errorf("an older engine: %q", got)
	}
	if g.seen() != "" {
		t.Errorf("the owner sees %s", g.seen())
	}

	// R12: a member who is away. The code of the real one is another.
	beverly := newTown("Beverly", beverlyID)
	thief := newTown("Beverly", beverlyID)
	thief.address = "https://thief.example.com"
	code, other := g.waits(beverly), g.waits(thief)
	if code == other || g.seen() != "Beverly member, Beverly member" {
		t.Errorf("%s and %s: %s", code, other, g.seen())
	}
	// To refuse the thief does not keep the real one out.
	if err := g.decides(other, false); err != nil {
		t.Fatal(err)
	}
	if got := g.login(thief); got != wire.Declined {
		t.Errorf("the thief: %q", got)
	}
	if got := g.login(beverly); got != wire.Waiting {
		t.Errorf("after the thief was refused: %q", got)
	}
	// It comes back with its old key meanwhile. Then it cannot be replaced.
	member := g.connect("Beverly")
	if err := g.decides(code, true); err == nil {
		t.Error("a connected village was replaced")
	}
	member.CloseNow()
	g.eventually("it is replaced", func() bool { return g.decides(code, true) == nil })
	if got := g.login(beverly); got != "" {
		t.Errorf("the new key: %q", got)
	}
	replaced := newTown("Beverly", beverlyID)
	replaced.key = g.keys["Beverly"]
	if got := g.login(replaced); got != wire.Revoked {
		t.Errorf("the key before it: %q", got)
	}

	// R14: other details, another code, and the old one finds nothing.
	rowley := newTown("Rowley", rowleyID)
	code = g.waits(rowley)
	rowley.address = "https://new.example.com"
	if got := g.login(rowley); got != wire.Checking {
		t.Errorf("with another address: %q", got)
	}
	if err := g.decides(code, true); err == nil {
		t.Error("the old code still counts")
	}
}

// Rows R9 and R10.
func TestTwoRequestsWithOneName(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	a, b := newTown("Rowley", rowleyID), newTown("Rowley", ipswichID)
	b.address = "https://ipswich.example.com"
	code := g.waits(a)
	g.waits(b)
	if err := g.decides(code, true); err != nil {
		t.Fatal(err)
	}
	if got := g.login(b); got != wire.NameTaken || g.seen() != "" {
		t.Errorf("%q, %s", got, g.seen())
	}
	// An address belongs to one village too.
	c := newTown("Ipswich", ipswichID)
	c.address = a.address
	g.web.put(a.address, c.key)
	g.eventually("it waits", func() bool { return g.login(c) == wire.Waiting })
	if err := g.decides(g.hub.views()[0].Code, true); err == nil || !strings.Contains(err.Error(), "Rowley") {
		t.Errorf("two villages at one address: %v", err)
	}
}

func TestARevokedVillageAsksAgain(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	rowley := newTown("Rowley", rowleyID)
	if err := g.decides(g.waits(rowley), true); err != nil {
		t.Fatal(err)
	}
	g.change(func() (string, error) { return g.store.Revoke(t.Context(), "Rowley") })
	if got := g.login(rowley); got != wire.Revoked || g.seen() != "" {
		t.Errorf("%q, %s", got, g.seen())
	}
	rowley.key = wire.NewKey()
	code := g.waits(rowley)
	if g.seen() != "Rowley revoked" {
		t.Error(g.seen())
	}
	if err := g.decides(code, true); err != nil {
		t.Fatal(err)
	}
	if v, _ := load(t, g.store).Village("Rowley"); v.RevokedAt != nil || g.login(rowley) != "" {
		t.Errorf("%+v", v)
	}
}

// Row B1: the database is from a backup, or a change died before its commit. The villages come
// back with their old keys, all at once, and strangers do not keep them out.
func TestAfterARestoredDatabase(t *testing.T) {
	t.Parallel()
	g := newGate(t)
	c := &clock{t: time.Now().UTC()} // not noon: the hold is by the clock of the database, and before noon it would be over at once
	g.hub.diary.now = c.now
	g.serve("127.0.0.1:0")
	rowley, ipswich := newTown("Rowley", rowleyID), newTown("Ipswich", ipswichID)
	rowley.report = `,"run":"first","loaded_save":5,"save":5`
	for _, v := range []*town{rowley, ipswich} {
		if err := g.decides(g.waits(v), true); err != nil {
			t.Fatal(err)
		}
	}
	if got := g.login(rowley); got != "" {
		t.Fatal(got)
	}
	g.change(func() (string, error) { return g.store.Revoke(t.Context(), "Ipswich") })
	g.stop()
	if err := writeStamp(g.store.stateDir, wire.Random(16)); err != nil {
		t.Fatal(err)
	}
	next := g.use(&service{t: t, Server: NewServer(g.store), keys: g.keys})
	next.hub.diary.now = c.now
	next.hub.limits.requests = 1
	next.serve("127.0.0.1:0")
	next.waits(newTown("Lancaster", "66666666-6666-4666-8666-666666666666")) // takes the only place

	next.waits(rowley)
	// Revoked while it waits: the list, and an approval that began before, know it.
	g2 := next
	g2.hub.mu.Lock()
	var old request
	for _, r := range g2.hub.requests {
		if r.name == "Rowley" {
			old = *r
		}
	}
	g2.hub.mu.Unlock()
	pgtest.Exec(t, g.store.pool.Config().ConnString(), `UPDATE village SET revoked_at = now() WHERE name = 'Rowley'`)
	old.member = true
	if _, err := next.store.approve(t.Context(), &old); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Errorf("a revoked village was approved: %v", err)
	}
	if _, err := next.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if next.seen() != "Lancaster" {
		t.Errorf("after the revocation: %s", next.seen())
	}
	pgtest.Exec(t, g.store.pool.Config().ConnString(), `UPDATE village SET revoked_at = NULL WHERE name = 'Rowley'`)
	if _, err := next.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	next.waits(rowley)

	// Somebody has the old key, which was replaced after the backup. He is somewhere else.
	stolen := *rowley
	stolen.address = "https://thief.example.com"
	next.hub.limits.requests = 2
	next.waits(&stolen)
	if next.seen() != "Lancaster, Rowley back" && next.seen() != "Rowley back, Lancaster" {
		t.Errorf("the old key from another address: %s", next.seen())
	}
	next.waits(rowley)
	next.hub.limits.requests = 1

	thief := newTown("Rowley", rowleyID)
	if got := next.login(thief); got != wire.Full { // it knows the id and not the key
		t.Errorf("another key: %q", got)
	}
	if got := next.login(ipswich); got != wire.Revoked {
		t.Errorf("revoked before that: %q", got)
	}
	if next.seen() != "Lancaster, Rowley same_key" && next.seen() != "Rowley same_key, Lancaster" {
		t.Error(next.seen())
	}
	if names, err := next.approveKnown(t.Context(), Actor{Name: "goody"}); err != nil || len(names) != 1 || names[0] != "Rowley" {
		t.Fatal(names, err)
	}
	// Its roads would open too early.
	if got := next.login(rowley); got != wire.Restored {
		t.Errorf("at once: %q", got)
	}
	c.pass(time.Since(c.now()).Abs() + wire.RestoreWait + time.Minute) // the hold is by the clock of the database
	if got := next.login(rowley); got != "" {
		t.Errorf("after the wait: %q", got)
	}
}

// A member that comes back after a restored database, and that the owner had revoked since.
func TestToRefuseOneThatComesBack(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	rowley := newTown("Rowley", rowleyID)
	if err := g.decides(g.waits(rowley), true); err != nil {
		t.Fatal(err)
	}
	g.stop()
	if err := writeStamp(g.store.stateDir, wire.Random(16)); err != nil {
		t.Fatal(err)
	}
	g = g.use(&service{t: t, Server: NewServer(g.store), keys: g.keys})
	g.serve("127.0.0.1:0")
	if err := g.decides(g.waits(rowley), false); err != nil {
		t.Fatal(err)
	}
	pgtest.Exec(t, g.store.pool.Config().ConnString(), `DELETE FROM declined`) // as after 30 days
	g = g.again()
	if got := g.login(rowley); got != wire.Revoked {
		t.Errorf("%q", got)
	}
}

// Who sends new requests all the time does not get before the others, and neither does a
// member that connects again and again.
func TestNobodyIsKeptWaiting(t *testing.T) {
	h, c := askHub(defaultLimits)
	next := func() string {
		job, _ := h.nextReach(c.now())
		if job == nil {
			return ""
		}
		h.mu.Lock()
		job.took(wire.Unreachable, c.now())
		h.mu.Unlock()
		return job.address
	}
	honest := numbered(1, "192.0.2.1")
	h.asksAs(honest, c.now())
	if got := next(); got != honest.address {
		t.Fatal(got)
	}
	flood, waited := 0, 0
	for passed := time.Duration(0); passed <= defaultLimits.reachAsker+time.Minute; passed += 5 * time.Second {
		c.pass(5 * time.Second)
		h.asksAs(honest, c.now())
		bad := numbered(2, "192.0.2.2")
		bad.name = "" // forgets the one before
		h.asksAs(bad, c.now())
		stranger := numbered(3, "192.0.2.2")
		stranger.key = bad.key
		h.asksAs(stranger, c.now())
		switch next() {
		case honest.address:
			waited++
		case stranger.address:
			flood++
		}
	}
	if waited != 1 || flood > int((defaultLimits.reachAsker+time.Minute)/defaultLimits.reachSource)+1 {
		t.Errorf("the honest one was looked for %d times, the other %d times", waited, flood)
	}
	h.requests = map[string]*request{}
	member := h.villages[0]
	member.says, member.Address = "https://salem.example.com", "https://salem.example.com"
	looks := 0
	for range 12 { // a minute
		member.reach.again = true
		if next() == member.Address {
			looks++
		}
		c.pass(5 * time.Second)
	}
	if looks != 1 {
		t.Errorf("a member was looked for %d times in a minute", looks)
	}
	member.Address, member.reach.again = "https://salem.example.com:8443", true
	c.pass(time.Hour)
	if got := next(); got != "" {
		t.Errorf("an address with a port: %s", got)
	}
}

// askHub is a hub with the three villages of testHub, and a clock.
func askHub(l limits) (*hub, *clock) {
	h, _, _, _ := testHub(l)
	h.codeSecret = "secret"
	return h, noon().use(h)
}

func (h *hub) asksAs(v *town, now time.Time) string {
	hash, _ := wire.HashKey(v.key)
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.asksToJoin(login{keyHash: hash, id: v.id, address: v.address, report: wire.Report{Name: v.name}}, source(v.from), now).Refused
}

func numbered(n int, from string) *town {
	v := newTown("Town "+strings.Repeat("x", n+1), fmt.Sprintf("77777777-7777-4777-8777-%012d", n))
	v.address, v.from = fmt.Sprintf("https://t%d.example.com", n), from
	return v
}

func TestTheLimitsForStrangers(t *testing.T) {
	h, c := askHub(defaultLimits)
	for i := range 4 {
		want := wire.Checking
		if i == 3 {
			want = wire.Full
		}
		if got := h.asksAs(numbered(i, fmt.Sprintf("2001:db9:1:%d::1", i)), c.now()); got != want {
			t.Errorf("request %d of one network: %q", i, got)
		}
	}
	if got := h.asksAs(numbered(4, "2001:db9:2::1"), c.now()); got != wire.Checking {
		t.Errorf("another network: %q", got)
	}
	all := []*town{}
	for i := 5; len(h.requests) < defaultLimits.requests; i++ {
		v := numbered(i%30, fmt.Sprintf("192.0.2.%d", i))
		v.id, v.address = fmt.Sprintf("88888888-8888-4888-8888-%012d", i), fmt.Sprintf("https://u%d.example.com", i)
		if got := h.asksAs(v, c.now()); got != wire.Checking {
			t.Fatalf("request %d: %q", i, got)
		}
		all = append(all, v)
	}
	late := numbered(29, "203.0.113.1")
	if got := h.asksAs(late, c.now()); got != wire.Full {
		t.Errorf("one too many: %q", got)
	}
	// Who does not ask any more gives way.
	c.pass(defaultLimits.requestIdle)
	for _, v := range all[1:] {
		h.asksAs(v, c.now())
	}
	if got := h.asksAs(late, c.now()); got != wire.Checking {
		t.Errorf("after some were idle: %q", got)
	}
	c.pass(defaultLimits.requestKept)
	h.mu.Lock()
	h.forgetRequests(c.now())
	h.mu.Unlock()
	if len(h.requests) != 0 {
		t.Errorf("%d are kept for ever", len(h.requests))
	}
	events := 0
	for key := range h.diary.last {
		if key.what == eventAsked {
			events++
			if strings.Contains(fmt.Sprint(key), "Town") {
				t.Errorf("a stranger's words: %+v", key)
			}
		}
	}
	if events != 1 {
		t.Errorf("%d kinds of events", events)
	}
}

func TestTheCode(t *testing.T) {
	h := newHub(defaultLimits)
	h.codeSecret = "secret"
	r := request{keyHash: []byte("key"), id: "id", name: "ab", address: "c"}
	code := h.codeOf(&r)
	for what, change := range map[string]func(r *request){
		"key": func(r *request) { r.keyHash = []byte("kex") }, "id": func(r *request) { r.id = "ie" },
		"name": func(r *request) { r.name = "ac" }, "address": func(r *request) { r.address = "d" },
		"the same letters elsewhere": func(r *request) { r.name, r.address = "a", "bc" },
	} {
		other := r
		change(&other)
		if h.codeOf(&other) == code {
			t.Errorf("another %s has the same code", what)
		}
	}
	h.codeSecret = "other"
	if h.codeOf(&r) == code {
		t.Error("another coordinator makes the same code")
	}
	for raw, want := range map[string]string{"k7qm-2xrd": "K7QM-2XRD", " K7QM2XRD ": "K7QM-2XRD", "OI1l-2XRD": "0111-2XRD", "": "", "K7QM": ""} {
		if got := tidyCode(raw); got != want {
			t.Errorf("%q is %q", raw, got)
		}
	}
}

// Rows C7b and C7c: a connected village that is not at its address.
func TestAMemberIsLookedFor(t *testing.T) {
	h, a, b, _ := testHub(defaultLimits)
	c := noon().use(h)
	a.village.says, b.village.says = "https://salem.example.com", "https://beverly.example.com"
	a.village.Address, b.village.Address = a.village.says, b.village.says
	both := func(salem, beverly string) {
		t.Helper()
		for range 2 {
			job, _ := h.nextReach(c.now())
			if job == nil {
				return
			}
			h.mu.Lock()
			job.took(map[string]string{a.village.says: salem, b.village.says: beverly}[job.address], c.now())
			h.mu.Unlock()
		}
	}
	both("", "")
	if job, wait := h.nextReach(c.now()); job != nil || wait != defaultLimits.reachEvery {
		t.Fatalf("%+v, %s", job, wait)
	}
	c.pass(defaultLimits.reachEvery)
	// Our own line: nobody is found, and no road is shut.
	for range 6 {
		both(wire.Unreachable, wire.Unreachable)
		c.pass(defaultLimits.reachAgain)
	}
	if a.insane != nil || b.insane != nil {
		t.Fatalf("%+v %+v", a.insane, b.insane)
	}
	both("", "")
	if !a.village.reach.failing.IsZero() {
		t.Error("it is found again, and fails still")
	}
	c.pass(defaultLimits.reachEvery)
	// Only Salem.
	for passed := time.Duration(0); passed < defaultLimits.reachShut; passed += defaultLimits.reachAgain {
		both(wire.Unreachable, "")
		both(wire.Unreachable, "")
		if a.insane != nil {
			t.Fatalf("shut after %s", passed)
		}
		c.pass(defaultLimits.reachAgain)
	}
	both(wire.Unreachable, "")
	if a.insane == nil || a.insane.Refused != wire.Unreachable || b.insane != nil {
		t.Fatalf("%+v %+v", a.insane, b.insane)
	}
	// A new connection does not open them, and a login is not refused for it.
	a.village.link = nil // as end does, but for the socket that is not there in this test
	if refused := h.insane(a.village, a.report); refused != nil {
		t.Errorf("a login: %+v", refused)
	}
	a = &link{village: a.village, id: a.id, report: a.report, wake: make(chan struct{}, 1), done: make(chan struct{})}
	a.village.link, a.village.reach.again = a, true
	h.judge(a)
	if a.insane == nil {
		t.Error("a new connection opens the roads")
	}
	c.pass(defaultLimits.reachPause)
	both("", "")
	if a.insane != nil {
		t.Errorf("found again: %+v", a.insane)
	}
	// It was found once more, and then our own line broke: that shuts nothing.
	c.pass(defaultLimits.reachEvery)
	both(wire.Unreachable, "")
	both(wire.Unreachable, "")
	c.pass(defaultLimits.reachShut)
	both(wire.Unreachable, wire.Unreachable)
	both(wire.Unreachable, wire.Unreachable)
	if a.insane != nil || b.insane != nil {
		t.Errorf("our own line: %+v %+v", a.insane, b.insane)
	}
	// Our own village and an older engine are not looked for.
	a.village.Own, b.village.says = true, ""
	c.pass(24 * time.Hour)
	if job, _ := h.nextReach(c.now()); job != nil {
		t.Errorf("%+v", job)
	}
}

// Who asks to join is looked for at once, and after a failure not again too soon.
func TestAnAskerIsLookedFor(t *testing.T) {
	t.Parallel()
	g := newGate(t)
	g.hub.limits.reachSource = defaultLimits.reachSource
	c := noon()
	g.hub.diary.now = c.now
	g.serve("127.0.0.1:0")
	rowley := newTown("Rowley", rowleyID)
	g.web.put(rowley.address, "down")
	g.eventually("nobody answers", func() bool { return g.login(rowley) == wire.Unreachable })
	for range 5 {
		g.login(rowley)
	}
	if n := g.web.called(rowley.address); n != 1 {
		t.Errorf("%d calls", n)
	}
	// Another address of the same key is no way round it, and neither is a third one.
	for _, address := range []string{"https://other.example.com", "https://third.example.com"} {
		rowley.address = address
		if got := g.login(rowley); got != wire.Checking || g.web.called(address) != 0 {
			t.Errorf("%s: %q", address, got)
		}
	}
	// One that cannot be shown to the owner is not looked for.
	ipswich := newTown("Ipswich", ipswichID)
	ipswich.from = "192.0.2.44" // or it would wait for the look at Rowley
	ipswich.report = `,"saved":false`
	if got := g.login(ipswich); got != wire.CannotSave || g.web.called(ipswich.address) != 0 {
		t.Errorf("%q", got)
	}
	ipswich.report = ""
	g.waits(ipswich)
	if _, others := g.hub.requestViews(); others != 1 {
		t.Errorf("%d are not ready", others)
	}
}

func TestLookAt(t *testing.T) {
	t.Parallel()
	hash, _ := wire.HashKey(wire.NewKey())
	var reply func(w http.ResponseWriter, r *http.Request)
	there := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			t.Error("it followed a redirect")
		}
		reply(w, r)
	}))
	defer there.Close()
	good := func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(wire.AddressCheck{Proof: wire.Proof(hash, "", r.URL.Query().Get("nonce"))})
	}
	s := &Server{outside: newOutside(func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, there.Listener.Addr().String())
	})}
	reply = good
	if got := s.lookAt(t.Context(), "https://example.com", hash); got != wire.Unreachable {
		t.Errorf("a certificate that nobody knows: %q", got)
	}
	s.outside.Transport.(*http.Transport).TLSClientConfig = there.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	for what, tc := range map[string]struct {
		reply http.HandlerFunc
		want  string
	}{
		"the village":       {good, ""},
		"another page":      {func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") }, wire.AnotherVillage},
		"another village":   {func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"proof":"00"}`) }, wire.AnotherVillage},
		"a village without": {http.NotFound, wire.AnotherVillage},
		"it is starting":    {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }, wire.Unreachable},
		"it sends us on":    {func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/moved", http.StatusFound) }, wire.AnotherVillage},
		"much too long":     {func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, strings.Repeat(" ", 1<<20)) }, wire.AnotherVillage},
	} {
		reply = tc.reply
		if got := s.lookAt(t.Context(), "https://example.com", hash); got != tc.want {
			t.Errorf("%s: %q, want %q", what, got, tc.want)
		}
	}
	// The real dialer does not go to our own machine.
	s.outside = newOutside(dialPublic)
	if got := s.lookAt(t.Context(), there.URL, hash); got != wire.Unreachable {
		t.Errorf("our own machine: %q", got)
	}
	for _, address := range []string{there.Listener.Addr().String(), "127.0.0.1:443", "localhost:443", "[::1]:443", "10.0.0.1:443", "169.254.169.254:443", "8.8.8.8:22"} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		conn, err := dialPublic(ctx, "tcp", address)
		cancel()
		if err == nil {
			conn.Close()
		}
		if err == nil || !strings.Contains(err.Error(), errNotPublic.Error()) {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestIsPublic(t *testing.T) {
	for _, no := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "0.0.0.0", "0.1.2.3", "100.64.0.1", "192.0.0.8", "198.18.0.1", "224.0.0.1", "255.255.255.255", "240.0.0.1",
		"::1", "::", "fe80::1", "fe80::1%eth0", "fc00::1", "fd12::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "::7f00:1", "64:ff9b::7f00:1", "2002:7f00:1::1", "2001:0:1::1", "fec0::1", "::ffff:0:7f00:1", "4000::1",
	} {
		if isPublic(netip.MustParseAddr(no)) {
			t.Errorf("%s is public", no)
		}
	}
	for _, yes := range []string{"8.8.8.8", "165.245.142.212", "::ffff:8.8.8.8", "2606:4700::1111", "2001:4860:4860::8888"} {
		if !isPublic(netip.MustParseAddr(yes)) {
			t.Errorf("%s is not public", yes)
		}
	}
}

// The commands, over the socket file.
func TestTheCommandsAboutRequests(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	rowley := newTown("Rowley", rowleyID)
	code := g.waits(rowley)
	store := g.store.As(Actor{Name: "the server (goody)"})
	g.eventually("the socket", func() bool { _, _, err := store.Requests(t.Context()); return err == nil })
	list, _, err := store.Requests(t.Context())
	if err != nil || len(list) != 1 || list[0].Code != code || list[0].Address != rowley.address {
		t.Fatalf("%v, %+v", err, list)
	}
	if _, err := store.Decide(t.Context(), "nothing", true); err == nil || !strings.Contains(err.Error(), "no village asks") {
		t.Error(err)
	}
	if live, err := store.Decide(t.Context(), code, true); err != nil || !live {
		t.Fatal(live, err)
	}
	if got := g.login(rowley); got != "" {
		t.Error(got)
	}
	history, err := store.History(t.Context(), 1<<60)
	if err != nil || history[0].Who != "the server (goody)" {
		t.Errorf("%v, %+v", err, history[0])
	}
	g.change(func() (string, error) { return store.SetOwn(t.Context(), "salem") })
	g.change(func() (string, error) { return store.SetOwn(t.Context(), "Rowley") })
	if _, err := store.SetOwn(t.Context(), "Nobody"); err == nil {
		t.Error("nobody is our own village")
	}
	for _, v := range load(t, g.store).Villages {
		if v.Own != (v.Name == "Rowley") {
			t.Errorf("%s: %v", v.Name, v.Own)
		}
	}
	g.stop()
	if _, _, err := store.Requests(t.Context()); err == nil {
		t.Error("an answer without a service")
	}
}

func TestTheRoutesForRequests(t *testing.T) {
	t.Parallel()
	p := newPanel(t)
	g := (&gate{web: &web{at: map[string]string{}, calls: map[string]int{}}}).use(p.service)
	p.serve("127.0.0.1:0")
	rowley, ipswich := newTown("Rowley", rowleyID), newTown("Ipswich", ipswichID)
	code, other := g.waits(rowley), g.waits(ipswich)
	r := p.get("/api/requests", keeper)
	var seen struct{ Requests []RequestView }
	if err := json.Unmarshal([]byte(r.text), &seen); err != nil || len(seen.Requests) != 2 || strings.Contains(r.text, rowley.key) {
		t.Fatalf("%v, %s", err, r.text)
	}
	if r := p.post("/api/requests/approve", keeper, "code", code); r.status != 200 || r.body["live"] != true {
		t.Errorf("%d %s", r.status, r.text)
	}
	if r := p.post("/api/requests/refuse", keeper, "code", other); r.status != 200 {
		t.Errorf("%d %s", r.status, r.text)
	}
	if r := p.post("/api/requests/refuse", keeper, "code", code); !r.is(409, "refused") {
		t.Errorf("%d %s", r.status, r.text)
	}
	if g.login(rowley) != "" || g.login(ipswich) != wire.Declined {
		t.Error("the decisions are not what was said")
	}
}

// Two requests with one id, which nobody here knows, are approved at once: one gets in, and
// its key is not replaced by the other.
func TestTwoApprovalsForOneID(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	a, b := newTown("Rowley", rowleyID), newTown("Rowley", rowleyID)
	b.address = "https://other.example.com"
	codes := []string{g.waits(a), g.waits(b)}
	g.store.afterStampFile = func() {
		if _, err := g.decide(context.Background(), codes[1], true, "", Actor{Name: "somebody"}); err == nil {
			t.Error("both were approved")
		}
	}
	err := g.decides(codes[0], true)
	g.store.afterStampFile = nil
	if err != nil {
		t.Fatal(err)
	}
	// An approval that looked before the other one was stored.
	hash, _ := wire.HashKey(b.key)
	if _, err := g.store.approve(t.Context(), &request{keyHash: hash, id: b.id, name: b.name, address: b.address}); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Errorf("the second one: %v", err)
	}
	if got := g.login(a); got != "" {
		t.Errorf("the first one: %q", got)
	}
	// Without a look at the code only those that came back can be approved.
	if _, err := g.decide(t.Context(), codes[1], true, knownSameKey, Actor{Name: "goody"}); err == nil {
		t.Error("a member's key was replaced without a look at the code")
	}
}

// The database is restored while the service runs.
func TestAHoldFromTheDatabase(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	g.connect("Salem")
	if err := writeStamp(g.store.stateDir, wire.Random(16)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	g.hub.mu.Lock()
	defer g.hub.mu.Unlock()
	for _, v := range g.hub.villages {
		if time.Until(v.Hold) < wire.RestoreWait-time.Minute || v.KeyHash != nil || v.link != nil {
			t.Errorf("%+v", v.VillageRow)
		}
	}
}

// Nobody can log in as a village while it is being decided about.
func TestALoginDuringADecision(t *testing.T) {
	t.Parallel()
	g := startGate(t)
	g.connect("Beverly").CloseNow()
	beverly := newTown("Beverly", beverlyID)
	g.web.put(beverly.address, beverly.key)
	g.eventually("it is away", func() bool { return g.login(beverly) != wire.InUse })
	code := g.waits(beverly)
	g.store.afterStampFile = func() {
		if _, refused := g.dial(g.header("Beverly", beverlyID)); refused != wire.InUse {
			t.Errorf("with the old key: %q", refused)
		}
		if _, err := g.decide(context.Background(), code, false, "", Actor{Name: "somebody"}); err == nil {
			t.Error("two decisions at once")
		}
	}
	err := g.decides(code, true)
	g.store.afterStampFile = nil
	if err != nil {
		t.Fatal(err)
	}
	if _, refused := g.dial(g.header("Beverly", beverlyID)); refused != wire.WrongKey {
		t.Errorf("the old key after it: %q", refused)
	}
	if got := g.login(beverly); got != "" {
		t.Error(got)
	}
}
