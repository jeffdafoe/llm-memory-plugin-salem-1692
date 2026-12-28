package sim

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

// guest_internal_test.go — LLM-1544: who a guest is, whom the tools take for a name, and
// where the village counts him. The tables are those on the ticket.

const (
	testBeverlyID = "22222222-2222-4222-8222-222222222222"
	testSalemID   = "11111111-1111-4111-8111-111111111111"
	testIpswichID = "33333333-3333-4333-8333-333333333333"

	// The ids that they have at home. Every install has the same ones.
	homeJohn   = ActorID("aaaaaaaa-0000-4000-8000-000000000001")
	homeJosiah = ActorID("aaaaaaaa-0000-4000-8000-000000000002")
	homeCane   = ActorID("aaaaaaaa-0000-4000-8000-000000000003")
)

func arrival(village, name string, home ActorID, trip int) GuestArrival {
	id := map[string]string{"Salem": testSalemID, "Ipswich": testIpswichID}[village]
	return GuestArrival{
		Mark: GuestMark{VillageID: id, VillageName: village, HomeActorID: home, Trip: fmt.Sprintf("99999999-0000-4000-8000-%012d", trip)},
		Name: name, Coins: 40, Pack: []AwayGoods{{Kind: "salt", Qty: 3}},
	}
}

func guestID(village string, home ActorID) ActorID {
	id, err := GuestActorID(arrival(village, "", home, 0).Mark.VillageID, home)
	if err != nil {
		panic(err)
	}
	return id
}

// guestTown is Beverly, with the Inn of awayTown: John Ellis, who keeps it, Josiah Thorne,
// Elizabeth Ellis, Hannah Boggs, the player Wendy, and the traveler Daniel Holcomb the
// carter. Nobody is in a conversation; talk puts people into one.
func guestTown(t *testing.T) *World {
	t.Helper()
	w, _, _, _ := awayTown(t)
	w.Settings.VillageName, w.Settings.VillageID = "Beverly", testBeverlyID
	for id, name := range map[ActorID]string{"josiah": "Josiah Thorne", "elizabeth": "Elizabeth Ellis"} {
		w.Actors[id] = &Actor{ID: id, DisplayName: name, Kind: KindNPCShared, LLMAgent: VendorAgentName, State: StateIdle, Coins: 50, Inventory: map[ItemKind]int{}}
	}
	w.Actors["vstr-00000001"] = &Actor{ID: "vstr-00000001", DisplayName: "Daniel Holcomb the carter", Kind: KindNPCShared, LLMAgent: VisitorAgentName,
		State: StateIdle, Coins: 50, Inventory: map[ItemKind]int{}, VisitorState: &VisitorState{Archetype: "carter"}}
	for _, id := range []ActorID{"josiah", "elizabeth", "vstr-00000001"} {
		w.Actors[id].Pos = w.VillageObjects["inn"].Pos.Tile()
		setActorInsideStructure(w, w.Actors[id], "inn")
	}
	return w
}

// comes brings a guest in and puts him into the Inn.
func comes(t *testing.T, w *World, village, name string, home ActorID) *Actor {
	t.Helper()
	id := awayDo(t, w, GuestArrives(arrival(village, name, home, 1), awayNow)).(ActorID)
	a := w.Actors[id]
	a.Pos = w.VillageObjects["inn"].Pos.Tile()
	setActorInsideStructure(w, a, "inn")
	return a
}

// talk puts these people, and nobody else, into one conversation in the Inn.
func talk(t *testing.T, w *World, ids ...ActorID) {
	t.Helper()
	scene := awayDo(t, w, CreateScene("test", NewStructureBound("inn"), awayNow)).(SceneID)
	for _, id := range ids {
		awayDo(t, w, JoinHuddle(id, "inn", scene, awayNow))
	}
}

func TestGuestActorID(t *testing.T) {
	// The example of the Python library: uuid5(NAMESPACE_DNS, "python.org").
	id, err := GuestActorID("6ba7b810-9dad-11d1-80b4-00c04fd430c8", "python.org")
	if err != nil || id != "886313e1-3b8a-5372-9b90-0c9aee199e5d" {
		t.Errorf("the id is %q, %v", id, err)
	}
	ids := map[ActorID]bool{homeJohn: true, guestID("Salem", homeJohn): true, guestID("Ipswich", homeJohn): true, guestID("Salem", homeJosiah): true}
	if len(ids) != 4 {
		t.Errorf("two people have one id: %v", ids)
	}
	if IsVisitorActorID(guestID("Salem", homeJohn)) || IsMagistrateActorID(guestID("Salem", homeJohn)) {
		t.Error("the id is taken for that of a traveler or of the Magistrate")
	}
	if up, err := GuestActorID(strings.ToUpper(testSalemID), ActorID(strings.ToUpper(string(homeJohn)))); err != nil || up != guestID("Salem", homeJohn) {
		t.Errorf("another spelling of the ids gives %q, %v", up, err)
	}
	if _, err := GuestActorID("Salem", homeJohn); err == nil {
		t.Error("a village without an id gives an id")
	}
}

// TestGuest_ComesLeavesAndComesBack: he is the same person at the second visit, and the
// people here still have what they remember of him.
func TestGuest_ComesLeavesAndComesBack(t *testing.T) {
	w := guestTown(t)
	RegisterAcquaintanceSubscriber(w)
	john := comes(t, w, "Salem", "John Ellis", homeJohn)
	if john.DisplayName != "John Ellis of Salem" || john.BareName() != "John Ellis" || john.Kind != KindNPCShared || john.LLMAgent != "" || !ActorIsDriven(john) || !john.FromElsewhere() {
		t.Fatalf("he came in as %+v", john)
	}
	if john.Coins != 40 || john.Inventory["salt"] != 3 {
		t.Errorf("he has %d coins and %v", john.Coins, john.Inventory)
	}
	if _, err := GuestArrives(arrival("Salem", "John Ellis", homeJohn, 2), awayNow).Fn(w); !errors.Is(err, ErrGuestHere) {
		t.Errorf("a second one of him: %v", err)
	}
	talk(t, w, john.ID, "hannah")
	awayDo(t, w, RecordInteraction("hannah", john.ID, InteractionHeard, "I keep the tavern in Salem.", awayNow))
	awayDo(t, w, RecordInteraction(john.ID, "hannah", InteractionHeard, "Good day.", awayNow))
	knows := func(when string) {
		t.Helper()
		if _, ok := w.Actors["hannah"].Acquaintances["John Ellis of Salem"]; !ok {
			t.Errorf("%s: Hannah knows %v", when, w.Actors["hannah"].Acquaintances)
		}
		if r := w.Actors["hannah"].Relationships[john.ID]; r == nil || len(r.SalientFacts) != 1 {
			t.Errorf("%s: Hannah remembers of him: %+v", when, r)
		}
	}
	knows("while he is here")

	gone := awayDo(t, w, GuestLeaves(john.ID, awayNow.Add(time.Hour))).(AwayPerson)
	if w.Actors[john.ID] != nil || w.AwayActors[john.ID] != john || gone.Status != AwayLeft || gone.Coins != 40 || john.Coins != 0 || len(john.Inventory) != 0 {
		t.Errorf("he left as %+v, and %d coins and %v stayed", gone, john.Coins, john.Inventory)
	}
	knows("after he has gone")
	if _, err := GuestLeaves(john.ID, awayNow).Fn(w); !errors.Is(err, ErrNotAGuest) {
		t.Errorf("he leaves twice: %v", err)
	}
	if _, err := BringBack(john.ID, awayNow).Fn(w); !errors.Is(err, ErrNotAway) {
		t.Errorf("the operator brings back a guest: %v", err)
	}

	again := arrival("Salem", "John Ellis", homeJohn, 2)
	again.Coins = 7
	id := awayDo(t, w, GuestArrives(again, awayNow.Add(48*time.Hour))).(ActorID)
	if id != john.ID || w.Actors[id] != john || w.AwayActors[id] != nil || john.Coins != 7 || john.Guest.Trip != again.Mark.Trip || john.Away != nil {
		t.Errorf("at his second visit he is %q with %+v", id, john)
	}
	knows("at his second visit")
	if john.Relationships["hannah"] == nil {
		t.Error("he has forgotten Hannah")
	}
}

func TestGuestArrives_Refusals(t *testing.T) {
	ok := func() GuestArrival { return arrival("Salem", "John Ellis", homeJohn, 1) }
	for name, change := range map[string]func(*GuestArrival, *World){
		"from this village":              func(in *GuestArrival, w *World) { in.Mark.VillageID = testBeverlyID },
		"from another one with its name": func(in *GuestArrival, w *World) { in.Mark.VillageName = "Beverly" },
		"a village with a bad name":      func(in *GuestArrival, w *World) { in.Mark.VillageName = "Isle of Wight" },
		"a village with no id":           func(in *GuestArrival, w *World) { in.Mark.VillageID = "" },
		"no id at home":                  func(in *GuestArrival, w *World) { in.Mark.HomeActorID = "john" },
		"no trip":                        func(in *GuestArrival, w *World) { in.Mark.Trip = "" },
		"no name":                        func(in *GuestArrival, w *World) { in.Name = " " },
		"a line break in his name":       func(in *GuestArrival, w *World) { in.Name = "John\nEllis" },
		"a village in his name":          func(in *GuestArrival, w *World) { in.Name = "John Ellis of Ipswich" },
		"41 letters":                     func(in *GuestArrival, w *World) { in.Name = strings.Repeat("a", 41) },
		"more coins than a purse holds":  func(in *GuestArrival, w *World) { in.Coins = math.MaxInt32 + 1 },
		"more goods than a pack holds":   func(in *GuestArrival, w *World) { in.Pack[0].Qty = math.MaxInt16 + 1 },
		"a debt":                         func(in *GuestArrival, w *World) { in.Coins = -1 },
		"goods nobody knows here":        func(in *GuestArrival, w *World) { in.Pack[0].Kind = "gold" },
		"no goods":                       func(in *GuestArrival, w *World) { in.Pack[0].Qty = 0 },
		"one kind twice":                 func(in *GuestArrival, w *World) { in.Pack = append(in.Pack, in.Pack[0]) },
		"somebody here has his full name": func(in *GuestArrival, w *World) {
			w.Actors["hannah"].DisplayName = "John Ellis of Salem"
		},
		"somebody on a journey has it": func(in *GuestArrival, w *World) {
			w.AwayActors["x"] = &Actor{ID: "x", DisplayName: "John Ellis of Salem", LLMAgent: "a", Away: &AwayRecord{Status: AwayTraveling}}
		},
	} {
		w := guestTown(t)
		in := ok()
		change(&in, w)
		before := len(w.Actors)
		if _, err := GuestArrives(in, awayNow).Fn(w); err == nil || len(w.Actors) != before {
			t.Errorf("%s: he came in (%v)", name, err)
		}
	}
	w := guestTown(t)
	if _, err := GuestArrives(ok(), awayNow).Fn(w); err != nil {
		t.Errorf("with nothing wrong he is refused: %v", err)
	}
}

// TestGuest_WhomTheToolTakes is table 2 of the ticket.
func TestGuest_WhomTheToolTakes(t *testing.T) {
	const (
		john, josiah, carter = "john", "josiah", "vstr-00000001"
		refused              = "refused" // a namesake is here, and the answer names him
		nobody               = "nobody"
		several              = "several"
	)
	salemJohn, ipswichJohn := string(guestID("Salem", homeJohn)), string(guestID("Ipswich", homeJohn))
	cane, ipswichCane := string(guestID("Salem", homeCane)), string(guestID("Ipswich", homeCane))
	readers := map[string][]ActorID{
		"lives here":   {"hannah", "wendy"},
		"from Salem":   {guestID("Salem", homeJosiah)},
		"from Ipswich": {guestID("Ipswich", homeJosiah)},
	}
	both := []string{john, salemJohn}
	for _, row := range []struct {
		n       string
		reader  string
		says    string
		present []string
		want    string
		names   string // what the refusal names
	}{
		{"1", "lives here", "John Ellis", both, john, ""},
		{"2", "lives here", "John Ellis", []string{salemJohn}, refused, "John Ellis of Salem"},
		{"3", "lives here", "John Ellis", []string{john}, john, ""},
		{"4", "lives here", "John Ellis", nil, nobody, ""},
		{"5a", "lives here", "John Ellis of Salem", both, salemJohn, ""},
		{"5b", "lives here", "John Ellis of Salem", []string{salemJohn}, salemJohn, ""},
		{"6", "lives here", "John Ellis of Salem", []string{john, "he was here"}, refused, "John Ellis"},
		{"7", "lives here", "John Ellis of Ipswich", both, refused, "John Ellis and John Ellis of Salem"},
		{"8", "lives here", "John Ellis of Beverly", both, john, ""},
		{"9", "lives here", "Josiah Cane", []string{cane}, cane, ""},
		{"9b", "lives here", "Josiah Cane of Beverly", []string{cane}, refused, "Josiah Cane of Salem"},
		{"9c", "lives here", "Josiah Cane of Ipswich", []string{cane}, refused, "Josiah Cane of Salem"},
		{"10", "lives here", "Josiah Cane", []string{cane, "resident cane away"}, refused, "Josiah Cane of Salem"},
		{"11", "lives here", "Josiah Cane", []string{cane, ipswichCane}, refused, "Josiah Cane of Ipswich and Josiah Cane of Salem"},
		{"12", "lives here", "Daniel Holcomb", []string{carter}, carter, ""},
		{"13", "from Salem", "John Ellis", both, salemJohn, ""},
		{"14", "from Salem", "John Ellis", []string{john}, refused, "John Ellis"},
		{"15a", "from Salem", "John Ellis of Beverly", both, john, ""},
		{"15b", "from Salem", "John Ellis of Beverly", []string{john}, john, ""},
		{"16", "from Salem", "John Ellis of Salem", both, salemJohn, ""},
		{"17", "from Salem", "Elizabeth Ellis", []string{"elizabeth"}, refused, "Elizabeth Ellis"},
		{"18", "from Salem", "John Ellis of Ipswich", both, refused, "John Ellis and John Ellis of Salem"},
		{"19a", "from Salem", "Daniel Holcomb", []string{carter}, carter, ""},
		{"19b", "from Salem", "Daniel Holcomb the carter", []string{carter}, carter, ""},
		{"20", "from Salem", "Josiah Thorne", []string{josiah}, refused, "Josiah Thorne"},
		{"21", "from Ipswich", "John Ellis", both, refused, "John Ellis and John Ellis of Salem"},
		{"22a", "from Ipswich", "John Ellis of Beverly", both, john, ""},
		{"22b", "from Ipswich", "John Ellis of Salem", both, salemJohn, ""},
		{"none of his own", "from Ipswich", "John Ellis", []string{john, salemJohn, ipswichJohn}, ipswichJohn, ""},
	} {
		for _, says := range []string{row.says, strings.ToUpper(row.says), " " + strings.ToLower(row.says)} {
			for _, reader := range readers[row.reader] {
				w := guestTown(t)
				for village, people := range map[string]map[string]ActorID{
					"Salem": {"John Ellis": homeJohn, "Josiah Thorne": homeJosiah, "Josiah Cane": homeCane}, "Ipswich": {"John Ellis": homeJohn, "Josiah Thorne": homeJosiah, "Josiah Cane": homeCane},
				} {
					for name, home := range people {
						id := string(guestID(village, home))
						if ActorID(id) == reader || slices.Contains(row.present, id) {
							comes(t, w, village, name, home)
						}
					}
				}
				in := []ActorID{reader}
				for _, id := range row.present {
					if id == "resident cane away" {
						w.AwayActors["cane"] = &Actor{ID: "cane", DisplayName: "Josiah Cane", LLMAgent: "a", Away: &AwayRecord{Status: AwayTraveling}}
						continue
					}
					if id == "he was here" {
						awayDo(t, w, GuestLeaves(comes(t, w, "Salem", "John Ellis", homeJohn).ID, awayNow))
						continue
					}
					in = append(in, ActorID(id))
				}
				if len(in) == 1 {
					in = append(in, "elizabeth")
				}
				talk(t, w, in...)
				huddle := w.Actors[reader].CurrentHuddleID

				got, err := "", error(nil)
				id, ok, ambiguous := findHuddlePeerByDisplayName(w, reader, huddle, says)
				switch {
				case ok:
					got = string(id)
				case ambiguous:
					got = several
				default:
					got = nobody
					if err = namesakeInHuddle(w, reader, huddle, says); err != nil {
						got = refused
					}
				}
				if got != row.want {
					t.Errorf("row %s: %q says %q and gets %q, want %q (%v)", row.n, reader, says, got, row.want, err)
				}
				if row.names != "" && (err == nil || !strings.Contains(err.Error(), row.names+" is here") && !strings.Contains(err.Error(), row.names+" are here")) {
					t.Errorf("row %s: the answer is %v, want it to name %s", row.n, err, row.names)
				}
			}
		}
	}
}

// isOther is err, or an error when ids is not the one other person in the talk of me.
func isOther(w *World, me *Actor, ids []ActorID, err error) error {
	if err != nil {
		return err
	}
	if len(ids) != 1 || ids[0] == me.ID || w.Actors[ids[0]].CurrentHuddleID != me.CurrentHuddleID {
		return fmt.Errorf("the name is taken for %q", ids)
	}
	return nil
}

// TestGuest_NothingMovesOnAGuess: each command that takes a person's name, with only the
// namesake there. None may go through, and each says who is there. With the full name each
// gets past the name.
func TestGuest_NothingMovesOnAGuess(t *testing.T) {
	type try func(w *World, me *Actor, name string) error
	run := func(c Command, w *World) error { _, err := c.Fn(w); return err }
	tools := map[string]try{
		"pay": func(w *World, me *Actor, name string) error {
			return run(Pay(me.ID, name, 5, "", awayNow), w)
		},
		"give": func(w *World, me *Actor, name string) error {
			return run(GiveItems(me.ID, name, []PayItemInput{{Item: "salt", Qty: 1}}, "", awayNow), w)
		},
		"consumers of an offer": func(w *World, me *Actor, name string) error {
			ids, err := resolvePayConsumers(w, me, "", []string{name})
			return isOther(w, me, ids, err)
		},
		"consumers of a quote": func(w *World, me *Actor, name string) error {
			ids, err := resolveQuoteConsumers(w, me, []string{name})
			return isOther(w, me, ids, err)
		},
		"buyer of a quote": func(w *World, me *Actor, name string) error {
			id, err := resolveQuoteTargetBuyer(w, me.ID, &Scene{Huddles: map[HuddleID]struct{}{me.CurrentHuddleID: {}}}, name)
			return isOther(w, me, []ActorID{id}, err)
		},
	}
	for tool, do := range tools {
		for _, c := range []struct {
			reader        ActorID
			short, full   string
			there         ActorID
			namesInAnswer string
		}{
			{"hannah", "John Ellis", "John Ellis of Salem", guestID("Salem", homeJohn), "John Ellis of Salem is here"},
			{guestID("Salem", homeJosiah), "John Ellis", "John Ellis of Beverly", "john", "John Ellis is here"},
		} {
			w := guestTown(t)
			comes(t, w, "Salem", "John Ellis", homeJohn)
			comes(t, w, "Salem", "Josiah Thorne", homeJosiah)
			me := w.Actors[c.reader]
			if tool == "pay" { // only players give coins: Wendy, and a visiting player
				if me.Guest == nil {
					me = w.Actors["wendy"]
				} else {
					seen := awayNow
					me.Kind, me.LoginUsername, me.LastPCSeenAt = KindPC, "josiah@salem", &seen
				}
			}
			me.Inventory["salt"] = 3
			talk(t, w, me.ID, c.there)
			// All that everybody has: a refusal may move nothing.
			holdings := func() (all map[ActorID]string) {
				all = map[ActorID]string{}
				for id, a := range w.Actors {
					all[id] = fmt.Sprint(a.Coins, a.Inventory) // Go prints a map in the order of its keys
				}
				return all
			}
			before, coins := holdings(), w.Actors[c.there].Coins
			if err := do(w, me, c.short); err == nil || !strings.Contains(err.Error(), c.namesInAnswer) {
				t.Errorf("%s: %s says %q: %v", tool, me.DisplayName, c.short, err)
			}
			if !maps.Equal(before, holdings()) || len(w.PayLedger) != 0 {
				t.Errorf("%s: something moved on a short name", tool)
			}
			if err := do(w, me, c.full); err != nil {
				t.Errorf("%s: %s says %q: %v", tool, me.DisplayName, c.full, err)
			}
			if tool == "pay" && w.Actors[c.there].Coins != coins+5 {
				t.Errorf("pay: %s has %d coins, had %d", w.Actors[c.there].DisplayName, w.Actors[c.there].Coins, coins)
			}
		}
	}
}

// TestGuest_AbsentNameIsHisOwnWord: when nobody of the name is there, the answer repeats
// the name as the guest used it, once it is translated for him.
func TestGuest_AbsentNameIsHisOwnWord(t *testing.T) {
	w := guestTown(t)
	me := comes(t, w, "Salem", "Josiah Thorne", homeJosiah)
	talk(t, w, me.ID, "hannah")
	w.republish()
	names := NamesSeenBy(w.Published(), me.ID)
	for _, says := range []string{"John Ellis", "John Ellis of Beverly", "Peter Quill"} {
		_, err := GiveItems(me.ID, says, []PayItemInput{{Item: "salt", Qty: 1}}, "", awayNow).Fn(w)
		if err == nil || !strings.Contains(names.SeenText(err.Error()), `"`+says+`"`) {
			t.Errorf("he says %q and reads %v", says, err)
		}
	}
}

func TestGuest_AtTheDoor(t *testing.T) {
	salem := guestID("Salem", homeJohn)
	for name, c := range map[string]struct {
		says   string
		atDoor []ActorID
		want   ActorID
		names  string
	}{
		"the guest by his full name":                 {"John Ellis of Salem", []ActorID{salem}, salem, ""},
		"his namesake asked for":                     {"John Ellis", []ActorID{salem}, "", "John Ellis of Salem is here"},
		"our own, and the guest asked for":           {"John Ellis of Salem", []ActorID{"john"}, "", "John Ellis is here"},
		"both, our own":                              {"John Ellis", []ActorID{"john", salem}, "john", ""},
		"both, the guest":                            {"john ellis of salem", []ActorID{"john", salem}, salem, ""},
		"a stranger, whatever the name":              {"Hannah Boggs", []ActorID{salem}, salem, ""},
		"somebody of a third village asked for":      {"Hannah Boggs of Ipswich", []ActorID{salem}, "", ""},
		"no name for the stranger":                   {"the stranger", []ActorID{"john"}, "john", ""},
		"a guest whose short name nobody has":        {"Josiah Cane", []ActorID{"john", guestID("Salem", homeCane)}, guestID("Salem", homeCane), ""},
		"a guest, and one of this village asked for": {"Josiah Cane of Beverly", []ActorID{guestID("Salem", homeCane)}, "", "Josiah Cane of Salem is here"},
		"two, and a name that is neither's name":     {"Hannah Boggs", []ActorID{"john", salem}, "", ""},
	} {
		w := guestTown(t)
		comes(t, w, "Salem", "John Ellis", homeJohn)
		comes(t, w, "Salem", "Josiah Cane", homeCane)
		host := w.Actors["elizabeth"]
		talk(t, w, append([]ActorID{host.ID}, c.atDoor...)...)
		pin := w.VillageObjects["inn"]
		for _, id := range c.atDoor {
			a := w.Actors[id]
			setActorInsideStructure(w, a, "")
			a.Pos = objectPinForTest(w, pin)
		}
		got, err := doorstepVisitorNamed(w, host, "inn", c.says)
		var id ActorID
		if got != nil {
			id = got.ID
		}
		if id != c.want || (c.names != "") != (err != nil) || err != nil && !strings.Contains(err.Error(), c.names) {
			t.Errorf("%s: %q lets in %q, %v", name, c.says, id, err)
		}
	}
}

// objectPinForTest is a tile that counts as being at the door.
func objectPinForTest(w *World, o *VillageObject) TilePos {
	at := o.Pos.Tile()
	for dx := -4; dx <= 4; dx++ {
		for dy := -4; dy <= 4; dy++ {
			p := TilePos{X: at.X + dx, Y: at.Y + dy}
			if AtDoorOf(w.VillageObjects, w.Assets, "", p, StructureID(o.ID)) {
				return p
			}
		}
	}
	panic("the Inn has no door")
}

func TestGuest_Summoned(t *testing.T) {
	salemJohn, cane := guestID("Salem", homeJohn), guestID("Salem", homeCane)
	for _, c := range []struct {
		reader ActorID
		says   string
		away   bool // our John Ellis is on a journey
		want   ActorID
		answer string
	}{
		{"hannah", "John Ellis.", false, "john", ""},
		{"hannah", "John Ellis of Salem", false, salemJohn, ""},
		{"hannah", "Josiah Cane", false, cane, ""},
		{"hannah", "Josiah Cane of Beverly", false, "", "Josiah Cane of Salem is here"},
		{"hannah", "John Ellis", true, "", "John Ellis is away"},
		{"hannah", "John Ellis of Ipswich", false, "", "John Ellis and John Ellis of Salem are here"},
		{cane, "John Ellis", false, salemJohn, ""},
		{cane, "\"John Ellis of Beverly\"", false, "john", ""},
		{cane, "Elizabeth Ellis", false, "", "Elizabeth Ellis is here"},
	} {
		w := guestTown(t)
		comes(t, w, "Salem", "John Ellis", homeJohn)
		comes(t, w, "Salem", "Josiah Cane", homeCane)
		if c.away {
			w.Actors["john"].InsideStructureID = ""
			awayDo(t, w, SendAway("john", 0, nil, awayNow))
		}
		if id, _, _ := resolveSummonTarget(w, w.Actors[c.reader], c.says); id != c.want {
			t.Errorf("%s sends for %q and gets %q, want %q", c.reader, c.says, id, c.want)
		}
		if c.answer != "" {
			if _, err := DispatchSummon(c.reader, c.says, "", "", awayNow).Fn(w); err == nil || !strings.Contains(err.Error(), c.answer) {
				t.Errorf("%s sends for %q: %v, want %q in it", c.reader, c.says, err, c.answer)
			}
		}
	}
}

func TestGuest_SpokenTo(t *testing.T) {
	w := guestTown(t)
	salemJohn, josiah := comes(t, w, "Salem", "John Ellis", homeJohn), comes(t, w, "Salem", "Josiah Thorne", homeJosiah)
	for _, c := range []struct {
		speaker *Actor
		to      string
		want    ActorID
	}{
		{w.Actors["hannah"], "John Ellis", "john"},
		{w.Actors["hannah"], "John Ellis of Salem", salemJohn.ID},
		{josiah, "John Ellis", salemJohn.ID},
		{josiah, "John Ellis of Beverly", "john"},
		{josiah, "Elizabeth", "elizabeth"}, // a first name alone finds who is here
	} {
		if got := resolveAddressee(c.speaker, c.to, "Good day.", w, []ActorID{"elizabeth", "john", salemJohn.ID}); got != c.want {
			t.Errorf("%s speaks to %q: %q, want %q", c.speaker.DisplayName, c.to, got, c.want)
		}
	}
}

func TestSplitVillage(t *testing.T) {
	for name, want := range map[string][2]string{
		"John Ellis":              {"John Ellis", ""},
		"John Ellis of Salem":     {"John Ellis", "Salem"},
		"JOHN ELLIS OF salem":     {"JOHN ELLIS", "salem"},
		"John Ellis of the Inn":   {"John Ellis of the Inn", ""},
		"John Ellis of ":          {"John Ellis of ", ""},
		"\u0130\u0130 of Salem":   {"\u0130\u0130", "Salem"}, // this letter is longer in small letters
		"Ann of Kent of St Johns": {"Ann of Kent", "St Johns"},
	} {
		if person, village := splitVillage(name); person != want[0] || village != want[1] {
			t.Errorf("%q is %q of %q", name, person, village)
		}
	}
}

func TestGuest_WalksToAKeepersShop(t *testing.T) {
	w := guestTown(t)
	josiah := comes(t, w, "Salem", "Josiah Thorne", homeJosiah)
	for says, want := range map[string]string{
		"John Ellis of Beverly's Inn": "John Ellis's Inn",
		"john ellis of beverly's Inn": "John Ellis's Inn",
		"the Inn":                     "the Inn",
		"Church of Beverly":           "Church of Beverly",
	} {
		if got := keeperNamesSaidBy(w, josiah, says); got != want {
			t.Errorf("a guest walks to %q: %q, want %q", says, got, want)
		}
		if got := keeperNamesSaidBy(w, w.Actors["hannah"], says); got != says {
			t.Errorf("Hannah walks to %q: %q", says, got)
		}
	}
	if at, ok := resolveStructureByKeeperName(w, keeperNamesSaidBy(w, josiah, "John Ellis of Beverly's Inn")); !ok || at != "inn" {
		t.Errorf("the shop of our John Ellis is %q", at)
	}
}

// TestGuest_WhereTheVillageCountsHim has each row of table 1 that says "visitor". Each
// check runs for a resident too, or it would show nothing.
func TestGuest_WhereTheVillageCountsHim(t *testing.T) {
	w := guestTown(t)
	guest := comes(t, w, "Salem", "Peter Quill", homeCane)
	lives := w.Actors["hannah"]
	for row, asks := range map[string]func(*Actor) bool{
		"a head of the coin band": func(a *Actor) bool { return countsForCoinBand(a.Kind, a.FromElsewhere()) },
		"coins of the village": func(a *Actor) bool {
			before := residentCoinOnMap(w)
			a.Coins += 7
			defer func() { a.Coins -= 7 }()
			return residentCoinOnMap(w) == before+7
		},
		"coins of the village, on the snapshot": func(a *Actor) bool {
			before := ComputeCoinSupply(&Snapshot{Actors: map[ActorID]*ActorSnapshot{}})
			after := ComputeCoinSupply(&Snapshot{Actors: map[ActorID]*ActorSnapshot{a.ID: snapshotActor(a, 1, false)}})
			return after.Resident > before.Resident && after.Visitor == 0
		},
		"the estate rate":             estateRateAssessable,
		"a party of a court case":     courtCanHear,
		"called by the court":         courtMayCall,
		"supply for the market price": marketResident,
		"supply against a shortage": func(a *Actor) bool {
			a.Inventory["flour"], a.RestockPolicy = 5, &RestockPolicy{Restock: []RestockEntry{{Item: "flour", Source: RestockSourceProduce, Max: 5}}}
			defer func() { delete(a.Inventory, "flour"); a.RestockPolicy = nil }()
			w.Actors["john"].Inventory["flour"] = 0
			return villageSupplierHolds(w, "flour")
		},
		"an omen of the village roll": omenResident,
		"called to the Tavern party": func(a *Actor) bool {
			return !strings.Contains(keptFromParty(w, a, awayNow), "only those who live here")
		},
		"a surname for the news":      func(a *Actor) bool { return slices.Contains(villagerSurnames(w), extractSurname(a.DisplayName)) },
		"a surname for new travelers": func(a *Actor) bool { return loadActorSurnames(w)[extractSurname(a.DisplayName)] },
		"in the life story of a neighbor": func(a *Actor) bool {
			return len(snapshotPeerSummaries(w, &Actor{Relationships: map[ActorID]*Relationship{a.ID: {SummaryText: "Kind."}}})) == 1
		},
	} {
		if asks(guest) {
			t.Errorf("%s: the guest is one", row)
		}
		if !asks(lives) {
			t.Errorf("%s: Hannah, who lives here, is none, so this shows nothing", row)
		}
	}
	was := *guest
	for change, c := range map[string]func(ActorID) Command{
		"agent": func(id ActorID) Command { return SetActorAgentLink(id, "zbbs-other") },
		"name":  func(id ActorID) Command { return SetActorDisplayName(id, "Other Name") },
		"home":  func(id ActorID) Command { return SetActorHomeStructure(id, "inn") },
		"work":  func(id ActorID) Command { return SetActorWorkStructure(id, "inn") },
	} {
		if _, err := c(guest.ID).Fn(w); !errors.Is(err, ErrGuestNotEditable) || !errors.Is(err, ErrActorNotFound) {
			t.Errorf("the operator changes the %s of a guest: %v", change, err)
		}
		if _, err := c(lives.ID).Fn(w); err != nil {
			t.Errorf("the operator cannot change the %s of Hannah either, so this shows nothing: %v", change, err)
		}
	}
	if guest.LLMAgent != was.LLMAgent || guest.DisplayName != was.DisplayName || guest.HomeStructureID != was.HomeStructureID || guest.WorkStructureID != was.WorkStructureID {
		t.Errorf("the guest is changed: %+v", guest)
	}
	if _, err := SendAway(guest.ID, 0, nil, awayNow).Fn(w); !errors.Is(err, ErrNotAVillager) {
		t.Errorf("the operator sends a guest away: %v", err)
	}
	if _, err := SendAway(lives.ID, 0, nil, awayNow).Fn(w); err != nil {
		t.Errorf("the operator cannot send Hannah away: %v", err)
	}
	three := func(name string, g *GuestMark) string { return withoutTitle(&Actor{DisplayName: name, Guest: g}) }
	if got := three("Constable Gideon Marsh", nil); got != "Gideon Marsh" {
		t.Errorf("without his title he is %q", got)
	}
	if got := three("Josiah Thorne of Salem", guest.Guest); got != "Josiah Thorne of Salem" {
		t.Errorf("a guest without a title is %q", got)
	}
	if _, err := DeleteActor(guest.ID).Fn(w); err != nil || w.Actors[guest.ID] != nil {
		t.Errorf("the operator cannot get rid of a guest: %v", err)
	}
}

// TestGuest_IsAPersonHere: the rows that say "resident" and that ask what drives him.
func TestGuest_IsAPersonHere(t *testing.T) {
	w := guestTown(t)
	guest := comes(t, w, "Salem", "Peter Quill", homeCane)
	if !coldEligible(guest) || !isAgentNPC(guest) {
		t.Error("he does not feel the cold, or is scenery")
	}
	w.Settings.NeedsTickAmount = 1
	before := guest.Needs["hunger"]
	awayDo(t, w, IncrementNeedsTick(1))
	if guest.Needs["hunger"] != before+1 {
		t.Errorf("he is not getting hungry: %d, was %d", guest.Needs["hunger"], before)
	}
	if prefix, has := snapshotActor(guest, 1, false).MemoryPartition(); has || prefix != "" {
		t.Errorf("he has a memory here, %q", prefix)
	}
	if !displayNameInUse(w, "Peter Quill of Salem") {
		t.Error("his name is free for somebody else, and the save would fail")
	}
}

func TestPlayerName_NoVillageInIt(t *testing.T) {
	w := guestTown(t)
	for _, name := range []string{"Peter Quill of Salem", "Peter OF Salem", "Peter 0f Salem", "Peter óf Salem", "Peter-of-Salem", "Of Salem"} {
		if err := checkNewPlayerName(w, "", name); !errors.Is(err, ErrInvalidDisplayName) {
			t.Errorf("a player may be called %q: %v", name, err)
		}
	}
	for _, name := range []string{"Peter Hofman", "Olaf Offord", "Peter Quill"} {
		if err := checkNewPlayerName(w, "", name); err != nil {
			t.Errorf("a player may not be called %q: %v", name, err)
		}
	}
	comes(t, w, "Salem", "Peter Quill", homeCane)
	if err := checkNewPlayerName(w, "", "Peter QuillofSalem"); !errors.Is(err, ErrDisplayNameTaken) {
		t.Errorf("a player takes the name of a guest without the spaces: %v", err)
	}
	if got := namesLikeGuests(w); len(got) != 0 {
		t.Errorf("names like those of guests: %v", got)
	}
	w.Actors["wendy"].DisplayName = "Wendy of the Hill"
	w.Actors["cow"] = &Actor{ID: "cow", DisplayName: "Cow of Beverly"}
	w.logNamesLikeGuests()
	if got := namesLikeGuests(w); !slices.Equal(got, []string{"Wendy of the Hill"}) || w.Actors["wendy"].DisplayName != "Wendy of the Hill" {
		t.Errorf("names like those of guests: %v", got)
	}
}

// TestGuest_NoneAndNothingChanges: in a village without a guest every answer is the one
// from before, also for a name that has "of" in it.
func TestGuest_NoneAndNothingChanges(t *testing.T) {
	w := guestTown(t)
	w.Actors["hannah"].Inventory["salt"] = 3
	talk(t, w, "hannah", "john", "vstr-00000001")
	for _, name := range []string{"John Ellis of the Inn", "John Ellis of Beverly", "John Ellis of Salem", "Peter Quill"} {
		if err := namesakeInHuddle(w, "hannah", w.Actors["hannah"].CurrentHuddleID, name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
		_, err := GiveItems("hannah", name, []PayItemInput{{Item: "salt", Qty: 1}}, "", awayNow).Fn(w)
		if want := fmt.Sprintf("no one named %q in this conversation — re-check who is here before giving.", name); err == nil || err.Error() != want {
			t.Errorf("%q: %v", name, err)
		}
		if got := nameSaidBy(w, w.Actors["hannah"], name); got != name {
			t.Errorf("%q is taken for %q", name, got)
		}
	}
	// With one, a place behind the name is still no village.
	comes(t, w, "Salem", "Peter Quill", homeCane)
	if err := namesakeInHuddle(w, "hannah", w.Actors["hannah"].CurrentHuddleID, "John Ellis of the Inn"); err != nil {
		t.Errorf("a place is taken for a village: %v", err)
	}
	w.Actors["wendy"].DisplayName = "Wendy of Beverly" // from before the rule
	if got := nameSaidBy(w, w.Actors["hannah"], "Wendy of Beverly"); got != "Wendy of Beverly" {
		t.Errorf("Wendy of Beverly is taken for %q", got)
	}
}
