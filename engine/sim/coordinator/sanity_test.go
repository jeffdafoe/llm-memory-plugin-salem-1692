package coordinator

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/coordinator/wire"
)

// Each check has a row for what it refuses, and one just before that.
func TestSanityChecks(t *testing.T) {
	h, a, _, _ := testHub(limits{})
	h.villages[9] = &village{VillageRow: VillageRow{Row: 9, Name: "St Johns"}} // never connected
	a.village.LastRun = LastRun{Run: "first", Save: 8, Seen: time.Now()}       // more of this in restored_test.go
	tested := map[string]bool{}
	for _, tc := range []struct{ report, want string }{
		{`{"name":"Salem"}`, ""}, // an engine that says nothing else
		{`{"name":"Salem","a_later_field":[1]}`, ""},
		{`{"name":"Beverly"}`, wire.NameTaken},
		{`{"name":"BEVERLY"}`, wire.NameTaken},
		{`{"name":"St Johns"}`, wire.NameTaken},
		{`{"name":"St-John's"}`, wire.NameTaken},
		{`{"name":"Salem Village"}`, wire.AnotherName},
		{`{"name":"salem"}`, wire.AnotherName},
		{`{}`, wire.AnotherName},
		{`{"name":"Salem","saved":true,"failed_saves":2,"world_timeouts":1,"stopped_tickers":0}`, ""},
		{`{"name":"Salem","saved":false,"failed_saves":0}`, wire.CannotSave},
		{`{"name":"Salem","saved":true,"failed_saves":3}`, wire.CannotSave},
		{`{"name":"Salem","saved":true,"world_timeouts":2}`, wire.WorldStopped},
		{`{"name":"Salem","saved":true,"stopped_tickers":1}`, wire.WorldStopped},
		{`{"name":"Salem","saved":true,"run":"second","loaded_save":8,"save":8}`, ""},
		{`{"name":"Salem","saved":false,"run":"second","loaded_save":7,"save":7}`, wire.Restored},
	} {
		var r wire.Report
		if err := json.Unmarshal([]byte(tc.report), &r); err != nil {
			t.Fatal(err)
		}
		got := h.insane(a.village, r)
		if got == nil {
			got = &wire.Refusal{Message: "sane"}
		}
		if got.Refused != tc.want || got.Message == "" {
			t.Errorf("%s: %+v, want %q", tc.report, got, tc.want)
		}
		tested[tc.want] = true
	}
	tested[wire.Unreachable] = true // TestAMemberIsLookedFor
	tested[wire.MakesCoins] = true  // TestAnHonestWeek
	for _, check := range sanityChecks {
		if !tested[check.name] {
			t.Errorf("the check %s has no row here", check.name)
		}
	}
}

func (v *fakeVillage) reports(report string) {
	v.t.Helper()
	if err := v.write(`{"type":"report","report":` + report + `}`); err != nil {
		v.t.Fatal(err)
	}
}

// A village that is not sane gets no connection, and one as soon as it is.
func TestAVillageThatHasNotSavedIsRefused(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	h := s.header("Salem", salemID)
	h.Set(wire.HeaderReport, `{"name":"Salem","saved":false}`)
	if _, got := s.dial(h); got != wire.CannotSave {
		t.Errorf("%q", got)
	}
	h.Set(wire.HeaderReport, `{"name":"Salem","saved":true}`)
	if _, got := s.dial(h); got != "" {
		t.Errorf("%q", got)
	}
}

// Two villages with one name, while the first is not connected.
func TestTheNameOfAVillageThatIsAwayIsTaken(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	h := s.header("Beverly", beverlyID)
	h.Set(wire.HeaderReport, `{"name":"Salem"}`) // what a new install is called
	if _, got := s.dial(h); got != wire.NameTaken {
		t.Errorf("%q", got)
	}
}

// A connected village stops being sane: its roads are impassable at once, for both ends,
// and it stays connected. Then it is sane again.
func TestAConnectedVillageThatTurnsBad(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	salem, beverly, lynn := s.connect("Salem"), s.connect("Beverly"), s.connect("Lynn")
	salem.untilOpen("Beverly")
	salem.untilOpen("Lynn")
	first, toLynn := salem.roads["Beverly"], salem.roads["Lynn"]

	beverly.reports(`{"name":"Beverly","saved":true,"failed_saves":3}`)
	salem.untilShut("Beverly")
	beverly.until("the reason", func() bool { return beverly.insane != nil })
	if beverly.insane.Refused != wire.CannotSave || beverly.roads["Salem"].Open {
		t.Errorf("Beverly reads %+v, %+v", beverly.insane, beverly.roads)
	}
	if salem.insane != nil || salem.roads["Lynn"] != toLynn {
		t.Errorf("Salem reads %+v, %+v", salem.insane, salem.roads)
	}
	salem.getsRefusal(salem.send(first, `1`), wire.Impassable)
	beverly.getsRefusal(beverly.send(wire.Road{VillageID: salemID, Session: first.Session}, `1`), wire.Impassable)

	beverly.reports(`{"name":"Beverly","saved":true,"failed_saves":0}`)
	salem.untilOpen("Beverly")
	beverly.untilOpen("Salem")
	if beverly.insane != nil || salem.roads["Beverly"].Session == first.Session {
		t.Errorf("%+v, %+v", beverly.insane, salem.roads["Beverly"])
	}
	salem.send(salem.roads["Beverly"], `"new"`)
	if got := beverly.getsMessage(); string(got.Body) != `"new"` {
		t.Errorf("Beverly got %s", got.Body)
	}
	lynn.CloseNow()
}

// What waits from and for a village that turns bad is dropped, and nothing else.
func TestAVillageThatTurnsBadDropsWhatWaits(t *testing.T) {
	h, a, b, c := testHub(limits{roadFrames: 10, roadBytes: 1000, senderBytes: 1000, allBytes: 1000, refusals: 9})
	h.sendTest(a, b, "a1")
	h.sendTest(b, a, "b1")
	h.sendTest(c, a, "c1")
	bad := 3
	h.newReport(b, wire.Report{Name: "Beverly", FailedSaves: &bad})
	if h.waiting != 2 || len(b.queues) != 0 || len(a.queues) != 1 || a.queues[0].from != c.village {
		t.Errorf("%d bytes wait, %d queues for Salem, %d for Beverly", h.waiting, len(a.queues), len(b.queues))
	}
}

// With the real numbers: eight reports at once, then one each second.
func TestHowManyReports(t *testing.T) {
	var a wire.Allowance
	now := time.Unix(1000, 0)
	l := defaultLimits
	for i := range 8 {
		if wait := a.Spend(l.reportCost, l.rate, l.burst, now); wait != 0 {
			t.Errorf("report %d waits %s", i+1, wait)
		}
	}
	for i := range 3 {
		wait := a.Spend(l.reportCost, l.rate, l.burst, now)
		if wait != time.Second {
			t.Errorf("report %d waits %s", i+9, wait)
		}
		now = now.Add(wait)
	}
}

// Each report can shut a road, so a village cannot send them without end.
func TestReportsCostMuch(t *testing.T) {
	t.Parallel()
	s := startService(t, func(l *limits) { l.rate, l.burst, l.reportCost = 1000, 1000, 1_000_000 })
	salem, beverly := s.connect("Salem"), s.connect("Beverly")
	salem.untilOpen("Beverly")
	beverly.reports(`{"name":"Beverly","saved":false}`)
	beverly.reports(`{"name":"Beverly","saved":true}`)
	salem.untilShut("Beverly")
	// The second one waits for a quarter of an hour.
	s.eventually("Beverly must wait", func() bool {
		s.hub.mu.Lock()
		defer s.hub.mu.Unlock()
		for _, v := range s.hub.villages {
			if v.Name == "Beverly" {
				return v.link != nil && v.link.insane != nil && v.allowance.Spend(0, 1000, 1000, time.Now()) > 10*time.Minute
			}
		}
		return false
	})
}
