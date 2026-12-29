package coordinator

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

func ran(name, run string, loaded, save int64) wire.Report {
	return wire.Report{Name: name, Run: run, LoadedSave: &loaded, Save: &save}
}

// Salem was at save 100 when it was last there, at noon. Each row is an engine that comes
// some time after that.
func TestAVillageThatWentBack(t *testing.T) {
	for _, tc := range []struct {
		what   string
		report wire.Report
		after  time.Duration
		back   bool
	}{
		{"the same engine", ran("Salem", "first", 40, 101), 0, false},
		{"an ordinary restart", ran("Salem", "second", 100, 100), 0, false},
		{"a restart after a save that nobody heard of", ran("Salem", "second", 101, 101), 0, false},
		{"from a backup", ran("Salem", "second", 99, 99), 0, true},
		{"from a backup, and it has passed the old number since", ran("Salem", "second", 99, 500), 0, true},
		{"a new and empty village with the old id", ran("Salem", "second", 0, 1), 0, true},
		{"just before the wait is over", ran("Salem", "second", 99, 99), wire.RestoreWait - time.Second, true},
		{"after the wait", ran("Salem", "second", 99, 99), wire.RestoreWait, false},
		{"an older engine, which says nothing", wire.Report{Name: "Salem"}, 0, false},
		{"half of it", wire.Report{Name: "Salem", Run: "second"}, 0, false},
		{"a run that is no id", ran("Salem", "a run\x00", 1, 1), 0, false},
	} {
		h, a, _, _ := testHub(defaultLimits)
		c := noon().use(h)
		h.newReport(a, ran("Salem", "first", 40, 100))
		c.pass(tc.after)
		refused := h.insane(a.village, tc.report)
		if back := refused != nil && refused.Refused == wire.Restored; back != tc.back {
			t.Errorf("%s: %+v", tc.what, refused)
		}
	}
}

// The wait counts from the end of the last connection, and not from its last report. A
// refused login does not make it longer, and what the refused engine says is not kept.
func TestTheWaitOfARestoredVillage(t *testing.T) {
	h, a, _, _ := testHub(defaultLimits)
	c := noon().use(h)
	h.newReport(a, ran("Salem", "first", 40, 100))
	c.pass(time.Hour)
	h.mu.Lock()
	h.seen(a) // as the end of the connection does
	h.mu.Unlock()
	back := &link{village: a.village, report: ran("Salem", "second", 99, 99)}
	for range 15 {
		if h.wentBack(a.village, back.report) == "" {
			t.Fatal("it is taken too soon")
		}
		h.seen(back)
		c.pass(time.Minute)
	}
	if why := h.wentBack(a.village, back.report); why != "" {
		t.Error("after 15 minutes:", why)
	}
	h.seen(back)
	if a.village.Run != "second" || a.village.Save != 99 {
		t.Errorf("it goes on with %+v", a.village.LastRun)
	}
}

// Over real connections, with the service stopped and started in between: it has the last
// run from its database. An owner reads why, and when the roads open.
func TestARestoredVillageIsRefused(t *testing.T) {
	t.Parallel()
	s := newService(t)
	c := noon()
	s.hub.diary.now = c.now
	s.serve("127.0.0.1:0")
	login := func(s *service, run string, loaded, save int64) (*websocket.Conn, string) {
		t.Helper()
		h := s.header("Salem", salemID)
		h.Set(wire.HeaderReport, fmt.Sprintf(`{"name":"Salem","saved":true,"run":%q,"loaded_save":%d,"save":%d}`, run, loaded, save))
		return s.dial(h)
	}
	conn, refused := login(s, "first", 0, 7)
	if refused != "" {
		t.Fatal(refused)
	}
	if err := conn.Write(t.Context(), websocket.MessageText, []byte(`{"type":"report","report":{"name":"Salem","saved":true,"run":"first","loaded_save":0,"save":8}}`)); err != nil {
		t.Fatal(err)
	}
	s.eventually("the report", func() bool {
		s.hub.mu.Lock()
		defer s.hub.mu.Unlock()
		for _, v := range s.hub.villages {
			if v.Name == "Salem" {
				return v.Save == 8
			}
		}
		return false
	})
	conn.CloseNow()
	s.stop()

	again := &service{t: t, Server: NewServer(s.store), keys: s.keys}
	again.hub.diary.now = c.now
	again.serve("127.0.0.1:0")
	if _, refused := login(again, "second", 7, 7); refused != wire.Restored {
		t.Errorf("from an older save: %q", refused)
	}
	for _, v := range again.hub.villages {
		if v.Name == "Salem" && (v.refusal == nil || !strings.Contains(v.refusal.Message, "before its save 8") ||
			!strings.Contains(v.refusal.Message, c.now().Add(wire.RestoreWait).Format("15:04:05"))) {
			t.Errorf("the owner reads %+v", v.refusal)
		}
	}
	// It has saved past the old number in the meantime, and starts once more. So does the
	// service.
	again.stop()
	third := &service{t: t, Server: NewServer(s.store), keys: s.keys}
	third.hub.diary.now = c.now
	third.serve("127.0.0.1:0")
	c.pass(wire.RestoreWait - time.Second)
	if _, refused := login(third, "third", 20, 20); refused != wire.Restored {
		t.Errorf("a second start before the wait is over: %q", refused)
	}
	c.pass(time.Second)
	if _, refused := login(third, "third", 20, 20); refused != "" {
		t.Errorf("after the wait: %q", refused)
	}
}

// A slow write of an older minute does not win over a newer one.
func TestTheLastRunIsNotReplacedByAnOlderOne(t *testing.T) {
	t.Parallel()
	s := newService(t)
	c := noon()
	s.hub.diary.now = c.now
	if _, err := s.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	var salem *village
	for _, v := range s.hub.villages {
		if v.Name == "Salem" {
			salem = v
		}
	}
	write := func(save int64, seen time.Time) {
		t.Helper()
		salem.LastRun = LastRun{Run: "first", Save: save, Seen: seen}
		if err := s.hub.writeDiary(t.Context(), s.store.pool); err != nil {
			t.Fatal(err)
		}
	}
	write(5, c.now())
	write(6, c.now().Add(time.Minute))
	write(5, c.now())
	stored, err := s.store.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := stored.Village("Salem"); v.Save != 6 || !v.Seen.Equal(c.now().Add(time.Minute)) {
		t.Errorf("%+v", v.LastRun)
	}
	if v, _ := stored.Village("Lynn"); v.Run != "" {
		t.Errorf("Lynn never said anything, and has %+v", v.LastRun)
	}
}
