package main

import (
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// TestAGuestSpeaksBeforeTheFirstSave is LLM-1697 with two real engines. The disk of Beverly is
// so slow that no save ends until the guest has spoken, so the database has no row for him while
// he speaks. His words wait for it, and his home gets them with his day.
func TestAGuestSpeaksBeforeTheFirstSave(t *testing.T) {
	t.Parallel()
	two := newTwoVillages(t)
	home := &travelersHome{promptReader: promptReader{kinds: map[string]int{}, spoken: map[string]int{}}, travels: map[string]bool{}}
	salem := startVillageWith(t, two.salemDSN, two.url, two.keys["Salem"], home)
	beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)
	salem.putSign(beverly.id)
	beverly.putSign(salem.id)
	pool, err := pgxpool.New(t.Context(), two.beverlyDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	count := func(sql string, args ...any) (n int) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	beverly.disk.Lock()
	diskWorks := sync.OnceFunc(beverly.disk.Unlock)
	defer diskWorks()
	who, guest, name, agent := goes(t, salem, beverly, home, func(a *sim.Actor) bool {
		return a.Kind == sim.KindNPCShared && a.VisitorState == nil && a.Coins >= 3
	})
	beverly.meets(guest)
	beverly.eventually(name+" speaks", func(w *sim.World) bool { return saidBy(w, guest, noteSaid) })
	if n := count(`SELECT count(*) FROM actor WHERE id = $1`, guest); n != 0 {
		t.Fatal("he is saved already, so this proves nothing")
	}

	// He may speak again after the save, so only the rows up to this number prove something.
	upTo := ask(beverly, func(w *sim.World) (int64, error) { return w.Environment.DurableLogSeq, nil })
	diskWorks()
	const hisWords = `SELECT count(*) FROM agent_action_log WHERE actor_id = $1 AND action_type = 'spoke' AND payload->>'text' LIKE '%' || $2 || '%' AND durable_seq <= $3`
	for late := time.Now().Add(linkPatience); count(hisWords, guest, noteSaid, upTo) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(late) {
			t.Fatal("what he said before the save is not in the log")
		}
	}
	// Each deed got its number when it was done, and no other row has it.
	if n := count(`SELECT count(*) - count(DISTINCT durable_seq) FROM agent_action_log`); n != 0 {
		t.Errorf("%d rows without a number of their own", n)
	}
	prefix, _ := sim.MemoryPartition(sim.KindNPCShared, name)
	comesHomeAgain(t, salem, beverly, who, guest, name, agent+"|"+prefix)
	salem.days.mu.Lock()
	defer salem.days.mu.Unlock()
	day := salem.days.got[len(salem.days.got)-1]
	if has, want := strings.Count(day, name+" spoke At home they call it the "+noteSaid), count(hisWords, guest, noteSaid, int64(math.MaxInt64)); has != want {
		t.Errorf("he said it %d times, and his home has %d: %q", want, has, day)
	}
}
