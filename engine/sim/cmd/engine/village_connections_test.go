package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// untilState waits until the connection to another village stands so. "" is for none.
func (e *connected) untilState(other, want string) sim.VillageConnection {
	e.t.Helper()
	got := ""
	for late := time.Now().Add(linkPatience); time.Now().Before(late); time.Sleep(5 * time.Millisecond) {
		status, _ := e.link.Status()
		all := e.world.VillageConnections(e.world.Published(), e.world.VillageList(), status.Linked)
		i := slices.IndexFunc(all, func(c sim.VillageConnection) bool { return c.VillageID == other })
		if i < 0 {
			if got = ""; want == "" {
				return sim.VillageConnection{}
			}
			continue
		}
		if got = all[i].State; got == want {
			return all[i]
		}
	}
	e.t.Fatalf("%s: the connection is %q, want %q", e.name, got, want)
	return sim.VillageConnection{}
}

// untilListed waits until the list is this: "Beverly true" is online.
func (e *connected) untilListed(want ...string) {
	e.t.Helper()
	var got []string
	for late := time.Now().Add(linkPatience); time.Now().Before(late); time.Sleep(5 * time.Millisecond) {
		list := e.world.VillageList()
		got = nil
		for _, v := range list.Sorted() {
			got = append(got, fmt.Sprintf("%s %v", v.Name, v.Online))
		}
		if list != nil && slices.Equal(got, want) {
			return
		}
	}
	e.t.Fatalf("%s: the list is %q, want %q", e.name, got, want)
}

// Two owners connect their villages with a sign each, without a command on the server
// (LLM-1626). One takes the sign away, and the road ends.
func TestTwoOwnersConnectTheirVillages(t *testing.T) {
	t.Parallel()
	two := newTwoVillagesApart(t)
	salem := startVillage(t, two.salemDSN, two.url, two.keys["Salem"])
	salem.untilListed() // Beverly has never connected
	beverly := startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	salem.untilListed("Beverly true")
	beverly.untilListed("Salem true")

	sign, _ := salem.putSign(beverly.id)
	if name := ask(salem, func(w *sim.World) (string, error) { return w.VillageObjects[sign].DisplayName, nil }); name != "Beverly road" {
		t.Errorf("without a road the sign is called %q", name)
	}
	salem.untilState(beverly.id, sim.ConnectionWaiting)
	if c := beverly.untilState(salem.id, sim.ConnectionWanted); c.Name != "Salem" || c.Sign != nil || !c.TheirSign {
		t.Errorf("Beverly sees %+v", c)
	}
	signOfBeverly, _ := beverly.putSign(salem.id)
	salem.untilWorldKnows(beverly.id, true)
	beverly.untilWorldKnows(salem.id, true)
	salem.untilState(beverly.id, sim.ConnectionConnected)
	salem.says(beverly, "we can travel")
	if err := ask(salem, func(w *sim.World) (string, error) { return fmt.Sprint(w.JourneyTo(beverly.id)), nil }); err != "<nil>" {
		t.Errorf("a journey: %s", err)
	}

	// Beverly stops. It is still in the list, and the road is there when it comes back.
	beverly.stop()
	salem.untilListed("Beverly false")
	salem.untilState(beverly.id, sim.ConnectionOffline)
	beverly = startVillage(t, two.beverlyDSN, two.url, two.keys["Beverly"])
	salem.untilWorldKnows(beverly.id, true)

	// The owner of Beverly deletes the sign.
	ask(beverly, func(w *sim.World) (bool, error) {
		_, err := sim.DeleteVillageObject(signOfBeverly).Fn(w)
		return true, err
	})
	salem.untilState(beverly.id, sim.ConnectionWaiting)
	beverly.untilState(salem.id, sim.ConnectionWanted)
	if salem.world.RoadsOpenNow()[beverly.id] || beverly.world.RoadsOpenNow()[salem.id] {
		t.Error("the road is still open")
	}
	ask(salem, func(w *sim.World) (bool, error) {
		_, err := sim.SetRoadSign(sign, nil, false, time.Now()).Fn(w)
		return true, err
	})
	beverly.untilState(salem.id, "")
}
