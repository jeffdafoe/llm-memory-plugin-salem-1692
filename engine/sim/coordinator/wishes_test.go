package coordinator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/pgtest"
)

// wishes_test.go — the walk table of LLM-1626: the roads that the signs of two villages make.

// startApart is startService without roads.
func startApart(t *testing.T, change func(*limits)) *service {
	t.Helper()
	s := &service{t: t, Server: NewServer(newStore(t)), keys: map[string]string{}}
	for _, name := range []string{"Salem", "Beverly", "Lynn"} {
		s.keys[name] = invite(t, s.store, name)
	}
	s.hub.limits.villages = 0
	if change != nil {
		change(&s.hub.limits)
	}
	s.serve("127.0.0.1:0")
	return s
}

// restart is the service that comes back with the same database.
func (s *service) restart() *service {
	s.t.Helper()
	s.stop()
	again := &service{t: s.t, Server: NewServer(s.store), keys: s.keys}
	again.hub.limits = s.hub.limits
	again.serve("127.0.0.1:0")
	return again
}

// signsTo says to which villages the signs of v lead.
func (v *fakeVillage) signsTo(names ...string) {
	v.t.Helper()
	list := []string{}
	for _, name := range names {
		list = append(list, ids[name])
	}
	frame, _ := json.Marshal(wire.Wishes{Type: wire.TypeWishes, Villages: list})
	if err := v.write(string(frame)); err != nil {
		v.t.Fatal(err)
	}
}

// sees waits until the list of v is this: each village with its marks (+ online, w wants,
// p parted).
func (v *fakeVillage) sees(want string) {
	v.t.Helper()
	got := ""
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		list := v.list.Load()
		if list == nil {
			continue
		}
		var all []string
		for _, o := range list.Villages {
			text := o.Name
			if o.Online {
				text += "+"
			}
			if o.Wants {
				text += "w"
			}
			if o.Parted {
				text += "p"
			}
			all = append(all, text)
		}
		if got = strings.Join(all, " "); got == want {
			return
		}
	}
	v.t.Fatalf("%s sees %q, want %q", v.name, got, want)
}

// stored waits until the database has these roads and wishes, like "Salem-Beverly/signs" and
// "Salem>Beverly".
func (s *service) stored(want string) {
	s.t.Helper()
	got := ""
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		t := load(s.t, s.store)
		names := map[int64]string{}
		for _, v := range t.Villages {
			names[v.Row] = v.Name
		}
		all := []string{}
		for _, r := range t.Roads {
			by := "command"
			if r.BySigns {
				by = "signs"
			}
			all = append(all, names[r.A]+"-"+names[r.B]+"/"+by)
		}
		for _, w := range t.Wishes {
			all = append(all, names[w.Village]+">"+names[w.LeadsTo])
		}
		for _, p := range t.Parted {
			all = append(all, names[p.A]+"x"+names[p.B])
		}
		slices.Sort(all)
		if got = strings.Join(all, " "); got == want {
			return
		}
	}
	s.t.Fatalf("the database has %q, want %q", got, want)
}

const bothSigns = "Beverly>Salem Salem-Beverly/signs Salem>Beverly"

func (s *service) twoConnected() (salem, beverly *fakeVillage) {
	s.t.Helper()
	return s.connect("Salem"), s.connect("Beverly")
}

func (v *fakeVillage) noRoads() {
	v.t.Helper()
	v.until("there is no road", func() bool { return len(v.roads) == 0 })
}

// One sign asks, two make the road, and it ends with one of them. Coming and going of the
// villages and of the service changes nothing.
func TestTwoSignsMakeARoad(t *testing.T) {
	t.Parallel()
	s := startApart(t, nil)
	stamp, keys := load(t, s.store).Stamp, validKeys(t, s.store)
	salem, beverly := s.twoConnected()
	if len(salem.roads) != 0 {
		t.Errorf("there is a road already: %+v", salem.roads)
	}
	stamp2 := load(t, s.store).Stamp // the first connections stored the ids
	if stamp2 == stamp {
		t.Error("the ids are stored without a new stamp")
	}
	salem.sees("Beverly+") // Lynn never connected, so nobody can choose it
	salem.signsTo("Beverly")
	beverly.sees("Salem+w")
	s.stored("Salem>Beverly")
	if len(beverly.roads) != 0 {
		t.Error("one sign has made a road")
	}
	beverly.signsTo("Salem")
	salem.untilOpen("Beverly")
	beverly.untilOpen("Salem")
	s.stored(bothSigns)
	salem.sees("Beverly+w")
	first := salem.roads["Beverly"].Session

	// The same list again is no change.
	salem.signsTo("Beverly")
	// Beverly goes. Its road and its wish stay, also over a restart of the service, and it
	// need not send its list again.
	beverly.CloseNow()
	salem.untilShut("Beverly")
	salem.sees("Beverlyw")
	s.stored(bothSigns)
	s = s.restart()
	salem, beverly = s.twoConnected()
	salem.untilOpen("Beverly")
	if salem.roads["Beverly"].Session == first {
		t.Error("the session is the old one")
	}
	// It takes its sign away while it is not connected.
	beverly.CloseNow()
	salem.untilShut("Beverly")
	beverly = s.connect("Beverly")
	beverly.signsTo()
	salem.noRoads()
	beverly.noRoads()
	s.stored("Salem>Beverly")
	salem.sees("Beverly+")
	// And puts it up again.
	beverly.signsTo("Salem")
	salem.untilOpen("Beverly")

	if after := load(t, s.store).Stamp; after != stamp2 || validKeys(t, s.store) != keys {
		t.Error("a sign has changed the stamp, or the keys")
	}
	entries, err := s.store.History(t.Context(), 1<<60)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, e := range slices.Backward(entries) {
		if strings.HasPrefix(e.Who, "the village") {
			said = append(said, e.Who+": "+e.Action+": "+e.About)
		}
	}
	want := []string{
		"the village Beverly: a road by two signs: Salem - Beverly",
		"the village Beverly: a road ends, a sign is gone: Salem - Beverly",
		"the village Beverly: a road by two signs: Salem - Beverly",
	}
	if !slices.Equal(said, want) {
		t.Errorf("the history: %q", said)
	}
}

// What is done at the coordinator is stronger than the signs.
func TestTheCoordinatorIsStrongerThanSigns(t *testing.T) {
	t.Parallel()
	s := startApart(t, nil)
	salem, beverly := s.twoConnected()
	salem.signsTo("Beverly")
	beverly.signsTo("Salem")
	salem.untilOpen("Beverly")

	s.part("Salem", "Beverly")
	salem.noRoads()
	salem.sees("Beverly+wp")
	beverly.sees("Salem+wp")
	apart := "Beverly>Salem Salem>Beverly SalemxBeverly"
	s.stored(apart)
	if _, err := s.store.PartRoad(t.Context(), "Salem", "Beverly"); err == nil {
		t.Error("a road was taken away twice")
	}
	// Neither a new list, nor a new sign, nor a restart brings it back.
	beverly.signsTo()
	s.stored("Salem>Beverly SalemxBeverly")
	beverly.signsTo("Salem")
	s.stored(apart)
	s = s.restart()
	salem, beverly = s.twoConnected()
	salem.signsTo("Beverly")
	beverly.signsTo("Salem")
	salem.sees("Beverly+wp")
	s.stored(apart)
	if len(salem.roads)+len(beverly.roads) != 0 {
		t.Error("the road is back")
	}
	// Only join does. Both signs are there, so it is theirs at once.
	s.join("Salem", "Beverly")
	salem.untilOpen("Beverly")
	salem.sees("Beverly+w")
	s.stored(bothSigns)
	salem.signsTo()
	beverly.noRoads()

	// A pair with one sign can be kept apart too, and one without anything cannot.
	s.part("Salem", "Beverly")
	salem.signsTo("Beverly")
	s.stored(apart)
	if _, err := s.store.PartRoad(t.Context(), "Salem", "Lynn"); err == nil {
		t.Error("there was nothing to part")
	}
}

// A revoked village is in no list, and its road is there again with a new key.
func TestARevokedVillageAndItsSigns(t *testing.T) {
	t.Parallel()
	s := startApart(t, nil)
	salem, beverly := s.twoConnected()
	salem.signsTo("Beverly")
	beverly.signsTo("Salem")
	salem.untilOpen("Beverly")
	s.change(func() (string, error) { return s.store.Revoke(t.Context(), "Beverly") })
	beverly.ended()
	salem.untilShut("Beverly")
	salem.sees("")
	salem.signsTo()
	salem.noRoads()
	salem.signsTo("Beverly") // the road is there, and nobody comes over it
	salem.until("the road is back", func() bool { return len(salem.roads) == 1 })
	if salem.roads["Beverly"].Open {
		t.Error("the road to a revoked village is open")
	}
	s.change(func() (stamp string, err error) {
		s.keys["Beverly"], stamp, err = s.store.Rekey(t.Context(), "Beverly")
		return stamp, err
	})
	s.connect("Beverly")
	salem.untilOpen("Beverly")
	salem.sees("Beverly+w")
}

// A road of `road join` needs no signs. It becomes theirs when both are there.
func TestARoadByCommandAndSigns(t *testing.T) {
	t.Parallel()
	s := startApart(t, nil)
	salem, beverly := s.twoConnected()
	s.join("Salem", "Beverly")
	salem.untilOpen("Beverly")
	salem.signsTo("Beverly")
	s.stored("Salem-Beverly/command Salem>Beverly")
	salem.signsTo()
	s.stored("Salem-Beverly/command")
	session := salem.roads["Beverly"].Session
	salem.signsTo("Beverly")
	beverly.signsTo("Salem")
	s.stored(bothSigns)
	beverly.sees("Salem+w")
	if again := s.connect("Lynn"); len(again.roads) != 0 { // and reads all that is new for Salem
		t.Error("Lynn has a road")
	}
	salem.sees("Beverly+w Lynn+")
	s.hub.mu.Lock()
	for _, r := range s.hub.roads {
		if r.session != session {
			t.Error("the road has a new session, so messages were lost for nothing")
		}
	}
	s.hub.mu.Unlock()
	salem.signsTo()
	beverly.noRoads()
	s.stored("Beverly>Salem")
}

// Ids that the coordinator does not know yet, its own id, and doubles.
func TestSignsToNobody(t *testing.T) {
	t.Parallel()
	s := startApart(t, nil)
	salem := s.connect("Salem")
	frame := fmt.Sprintf(`{"type":"wishes","new_field":1,"villages":[%q,%q,%q,%q]}`, lynnID, salemID, lynnID, "99999999-9999-4999-8999-999999999999")
	if err := salem.write(frame); err != nil {
		t.Fatal(err)
	}
	salem.sees("")
	s.stored("")
	lynn := s.connect("Lynn") // for the first time: its id is known now
	lynn.sees("Salem+w")
	lynn.signsTo("Salem")
	salem.untilOpen("Lynn")
	for what, bad := range map[string]string{
		"no list":        `{"type":"wishes"}`,
		"null":           `{"type":"wishes","villages":null}`,
		"names":          `{"type":"wishes","villages":["Beverly"]}`,
		"another shape":  `{"type":"wishes","villages":"` + beverlyID + `"}`,
		"capital digits": `{"type":"wishes","villages":["AAAAAAAA-9999-4999-8999-999999999999"]}`,
		"too many":       `{"type":"wishes","villages":[` + strings.TrimSuffix(strings.Repeat(`"`+beverlyID+`",`, wire.MaxWishes+1), ",") + `]}`,
	} {
		beverly := s.connect("Beverly")
		if err := beverly.write(bad); err != nil {
			t.Fatal(err)
		}
		beverly.ended()
		if t.Failed() {
			t.Fatal(what)
		}
	}
	s.stored("Lynn>Salem Salem-Lynn/signs Salem>Lynn")
}

// A village that changes its signs all the time is stored ten times, and then once a minute.
// The others do not wait for that, and it is the last list that counts.
func TestSignsHaveALimit(t *testing.T) {
	l := defaultLimits
	h, a, b, c := testHub(l)
	for _, l := range []*link{a, b, c} {
		l.keyHash, l.village.KeyHash = []byte(l.id), []byte(l.id)
	}
	now := time.Unix(1000, 0)
	var fails error // of the database
	next := func() string {
		job, wait := h.nextWishes(now)
		if job == nil {
			return wait.String()
		}
		h.triedWishes(job, fails == nil, fails, now)
		return fmt.Sprint(job.row.Name, " ", len(job.to))
	}
	if got := next(); got != "1h0m0s" {
		t.Errorf("nobody has said anything: %s", got)
	}
	signs := func(l *link, n int) {
		h.wished(l, wire.Wishes{Villages: []string{salemID, beverlyID, lynnID}[1 : 1+n]})
	}
	for i := range 11 { // ten and the one that has to wait for the next
		signs(a, 1+i%2)
		if got, want := next(), fmt.Sprint("Salem ", 1+i%2); got != want {
			t.Errorf("change %d: %s, want %s", i, got, want)
		}
	}
	for i := range 50 {
		signs(a, i%2)
	}
	signs(a, 0)
	if got := next(); got != "1m0s" {
		t.Errorf("after eleven changes: %s", got)
	}
	signs(b, 2)
	if got := next(); got != "Beverly 1" { // the second one is itself
		t.Errorf("another village: %s", got)
	}
	now = now.Add(time.Minute)
	if got := next(); got != "Salem 0" {
		t.Errorf("a minute later: %s", got)
	}
	if got := next(); got != "1h0m0s" {
		t.Errorf("all is stored: %s", got)
	}
	// What the database did not take does not count. It is tried again after ten seconds.
	fails = errors.New("the database is gone")
	signs(c, 1)
	for range 30 {
		if got := next(); got != "Lynn 1" {
			t.Fatalf("while the database is gone: %s", got)
		}
		if got := next(); got != "10s" {
			t.Fatalf("after a failure: %s", got)
		}
		now = now.Add(10 * time.Second)
	}
	fails = nil
	if got := next(); got != "Lynn 1" {
		t.Errorf("the database is back: %s", got)
	}
	signs(c, 0)
	if got := next(); got != "Lynn 0" {
		t.Errorf("and the next change: %s", got)
	}
}

// The same on the running service.
func TestTheLastListCounts(t *testing.T) {
	t.Parallel()
	s := startApart(t, func(l *limits) { l.wishCost, l.wishBurst, l.reportCost = 1, 2, 0 })
	salem, _ := s.twoConnected()
	salem.sees("Beverly+")
	for range 20 {
		salem.signsTo("Beverly")
		salem.signsTo()
	}
	salem.signsTo("Beverly")
	s.stored("Salem>Beverly")
	salem.signsTo()
	s.stored("")
}

// blocked holds the lock that each change needs, until the test calls free. failed waits until
// one more write of this village was given up.
func (s *service) blocked(name string) (failed, free func()) {
	s.t.Helper()
	tx, err := s.store.pool.Begin(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}
	free = sync.OnceFunc(func() { _ = tx.Rollback(context.Background()) })
	s.t.Cleanup(free) // or the end of a test that fails would wait for the lock
	if _, err := tx.Exec(s.t.Context(), `SELECT stamp FROM state FOR UPDATE`); err != nil {
		s.t.Fatal(err)
	}
	// Nothing can be stored now, so again changes only with a failure.
	again := func() (at time.Time) {
		s.hub.mu.Lock()
		defer s.hub.mu.Unlock()
		for _, v := range s.hub.villages {
			if v.Name == name {
				at = v.again
			}
		}
		return at
	}
	return func() {
		s.t.Helper()
		before := again()
		s.eventually("a write is given up", func() bool { return !again().Equal(before) })
	}, free
}

// While the database does not take the wishes, the messages go on. The write is given up and
// tried again, without another word of the village.
func TestTheDatabaseIsSlowForSigns(t *testing.T) {
	t.Parallel()
	s := startApart(t, func(l *limits) { l.wishWrite, l.wishRetry = 300*time.Millisecond, 10*time.Millisecond })
	salem, beverly := s.twoConnected()
	s.join("Salem", "Beverly")
	salem.untilOpen("Beverly")
	failed, free := s.blocked("Beverly")
	beverly.signsTo("Salem")
	failed()
	salem.send(salem.roads["Beverly"], `"hello"`)
	if m := beverly.getsMessage(); string(m.Body) != `"hello"` {
		t.Errorf("Beverly got %s", m.Body)
	}
	failed()
	free()
	s.stored("Beverly>Salem Salem-Beverly/command")
}

// A list that waits is stored also when its village has gone.
func TestAVillageGoesBeforeItsSignsAreStored(t *testing.T) {
	t.Parallel()
	s := startApart(t, func(l *limits) { l.wishWrite, l.wishRetry = 300*time.Millisecond, 10*time.Millisecond })
	salem, beverly := s.twoConnected()
	salem.signsTo("Beverly")
	beverly.signsTo("Salem")
	salem.untilOpen("Beverly")
	failed, free := s.blocked("Beverly")
	beverly.signsTo()
	failed()
	beverly.CloseNow()
	salem.untilShut("Beverly")
	failed()
	free()

	s.stored("Salem>Beverly")
	salem.noRoads()
}

// A list that came with an old key is not stored, and the hub does not ask for it.
func TestSignsWithAnOldKey(t *testing.T) {
	h, a, b, _ := testHub(defaultLimits)
	a.keyHash, a.village.KeyHash = []byte("old"), []byte("old")
	h.wished(a, wire.Wishes{Villages: []string{b.id}})
	a.village.KeyHash = []byte("new")
	if job, _ := h.nextWishes(time.Now()); job != nil {
		t.Errorf("the old key: %+v", job)
	}
	a.village.KeyHash = []byte("old")
	if job, _ := h.nextWishes(time.Now()); job == nil {
		t.Error("the right key: nothing is stored")
	}

	s := newStore(t)
	invite(t, s, "Salem")
	invite(t, s, "Beverly")
	rows := load(t, s).Villages                // Beverly, Salem
	for _, want := range []bool{true, false} { // the second time it is there already
		if changed, err := s.setWishes(t.Context(), rows[1], []int64{rows[0].Row}); err != nil || changed != want {
			t.Errorf("changed %v, want %v: %v", changed, want, err)
		}
	}
	if _, _, err := s.Rekey(t.Context(), "Salem"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.setWishes(t.Context(), rows[1], nil); !errors.Is(err, errKeyGone) || len(load(t, s).Wishes) != 1 {
		t.Errorf("with the old key: %v", err)
	}
}

// After a list the next one waits, and then has the last state.
func TestTheListDoesNotFlood(t *testing.T) {
	t.Parallel()
	s := startApart(t, func(l *limits) { l.villages = 500 * time.Millisecond })
	salem := s.connect("Salem")
	salem.sees("")
	began := time.Now()
	for range 5 {
		s.connect("Beverly").CloseNow()
		s.eventually("Beverly is gone", func() bool {
			s.hub.mu.Lock()
			defer s.hub.mu.Unlock()
			for _, v := range s.hub.villages {
				if v.Name == "Beverly" {
					return v.link == nil
				}
			}
			return false
		})
	}
	s.connect("Beverly")
	salem.sees("Beverly+")
	if took := time.Since(began); took < 400*time.Millisecond {
		t.Errorf("a new list after %s", took)
	}
}

// The service starts on a database from before LLM-1626. Its roads need no signs.
func TestOldRoadsStay(t *testing.T) {
	t.Parallel()
	dsn, dir := pgtest.Database(t), t.TempDir()
	s := openStore(t, dsn, dir)
	invite(t, s, "Salem")
	invite(t, s, "Beverly")
	if _, err := s.JoinRoad(t.Context(), "Salem", "Beverly"); err != nil {
		t.Fatal(err)
	}
	pgtest.Exec(t, dsn, `ALTER TABLE road DROP COLUMN by_signs; ALTER TABLE state DROP COLUMN tables`)
	pgtest.Exec(t, dsn, `DROP TABLE wish, parted`)
	for range 2 { // and once more, as at each start
		after := load(t, openStore(t, dsn, dir))
		if len(after.Roads) != 1 || after.Roads[0].BySigns || len(after.Wishes)+len(after.Parted) != 0 || validKeys(t, s) != "Beverly Salem" {
			t.Errorf("%+v", after)
		}
	}
}
