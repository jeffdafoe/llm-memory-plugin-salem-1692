package sim

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// What another village sends is cut before anything of it is kept (LLM-1638).
func TestReadJourney(t *testing.T) {
	read := func(kind string, body any) JourneyBody {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		b, err := ReadJourney(kind, data)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	many := make([]JourneyGoods, 50_000)
	kinds := make([]ItemKind, 50_000)
	needs := map[NeedKey]int{Needs[0].Key: 7}
	for i := range 10_000 {
		needs[NeedKey(fmt.Sprint("x", i))] = i
	}
	many[0] = JourneyGoods{Kind: "hammer", Qty: 3, Worn: []int{5, 4, 3, 2, 1}, Seller: strings.Repeat("s", 500)}
	many[1] = JourneyGoods{Kind: ItemKind(strings.Repeat("k", 5000)), Qty: -1, Worn: []int{1}}
	kinds[0], kinds[1] = "hammer", ItemKind(strings.Repeat("k", 5000))
	big := JourneyBody{Trip: "t", Name: "John Ellis", Pack: many, Kinds: kinds, Needs: needs, Coins: 12, MaxCoins: 300, MaxGoods: 40, Players: true,
		Layers: json.RawMessage(`"` + strings.Repeat("l", 100_000) + `"`)}

	guest := read(journeyGuest, big)
	if guest.Name != "John Ellis" || guest.Coins != 12 || len(guest.Pack) != maxPackRead || cap(guest.Pack) > 2*maxPackRead || guest.Kinds != nil || guest.Layers != nil {
		t.Errorf("a guest: %d in his pack, %d kinds, %d bytes of layers", len(guest.Pack), len(guest.Kinds), len(guest.Layers))
	}
	if len(guest.Needs) != 1 || guest.Needs[Needs[0].Key] != 7 {
		t.Errorf("his needs: %d", len(guest.Needs))
	}
	if g := guest.Pack[0]; g.Kind != "hammer" || g.Qty != 3 || fmt.Sprint(g.Worn) != "[5 4 3]" || g.Seller != "" {
		t.Errorf("his hammer: %+v", g)
	}
	if g := guest.Pack[1]; len(g.Kind) != maxWordRead || len(g.Worn) != 0 {
		t.Errorf("a kind that nobody has: %d letters, %d worn", len(g.Kind), len(g.Worn))
	}
	terms := read(journeyTerms, big)
	if len(terms.Kinds) != maxKindsRead-1 || terms.MaxCoins != 300 || terms.MaxGoods != 40 || !terms.Players || terms.Pack != nil || terms.Needs != nil || terms.Layers != nil || terms.Trip != "" {
		t.Errorf("terms: %d kinds, %d in a pack", len(terms.Kinds), len(terms.Pack))
	}
	// What an honest village sends stays as it is.
	honest := JourneyBody{Trip: "t", Person: "p", Name: "John Ellis", Nights: 2, Shop: "Smithy", Coins: 3, Needs: map[NeedKey]int{Needs[0].Key: 3},
		Pack: []JourneyGoods{{Kind: "nail", Qty: 60, Seller: "Josiah Thorne of Salem", BoughtAt: time.Date(1692, 5, 1, 0, 0, 0, 0, time.UTC)}, {Kind: "axe", Qty: 2, Worn: []int{7}}}}
	want, _ := json.Marshal(honest)
	if got, _ := json.Marshal(read(journeyGuest, honest)); string(got) != string(want) {
		t.Errorf("an honest guest: %s, want %s", got, want)
	}
	for what, body := range map[string]string{"no JSON": `{`, "a list": `[]`, "a long word": `{"trip":"` + strings.Repeat("t", 5000) + `"}`} {
		if _, err := ReadJourney(journeyLease, []byte(body)); err == nil || len(err.Error()) > 100 {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// The error about a guest goes into the log, and has only the beginning of what he brings.
func TestAGuestWithALongNameMakesAShortLine(t *testing.T) {
	long := strings.Repeat("\xff", 500_000)
	mark := GuestMark{VillageID: "11111111-1111-4111-8111-111111111111", VillageName: "Beverly", HomeActorID: "33333333-3333-4333-8333-333333333333", Trip: "44444444-4444-4444-8444-444444444444"}
	for what, in := range map[string]GuestArrival{
		"name":    {Name: long, Mark: mark},
		"login":   {Name: "John Ellis", Login: long, Mark: mark},
		"good":    {Name: "John Ellis", Pack: []AwayGoods{{Kind: ItemKind(long), Qty: 1}}, Mark: mark},
		"village": {Name: "John Ellis", Mark: GuestMark{VillageName: long}},
	} {
		if _, err := in.check(NewWorld(Repository{})); !errors.Is(err, ErrBadGuest) || len(err.Error()) > 500 {
			t.Errorf("%s: %d letters", what, len(fmt.Sprint(err)))
		}
	}
}

// A coordinator that names other villages in each list does not fill the memory, and nothing is
// kept of a village that is not there any more.
func TestVillagesWithoutAnEnd(t *testing.T) {
	w := NewWorld(Repository{})
	list := func(round int) (out []VillageRoad) {
		for i := range 256 {
			out = append(out, VillageRoad{VillageID: fmt.Sprintf("44444444-4444-4444-8444-%06d%06d", round, i), Name: "Beverly", Open: true, Session: "s"})
		}
		return out
	}
	for round := range 20 {
		w.SetVillageRoads(list(round), true)
		var step JourneyStep
		w.journeysNow(time.Now())
		w.sayWhatIsDue(time.Now(), &step)
		for id := range w.RoadsOpenNow() {
			w.journeys.terms[id], w.journeys.answers[id] = JourneyBody{}, answers{since: time.Now()}
		}
	}
	if n := len(w.neighbors.now.Load().roads); n > maxRoadsKept {
		t.Errorf("%d roads are remembered", n)
	}
	if open := w.RoadsOpenNow(); len(open) != 256 || !open["44444444-4444-4444-8444-000019000000"] {
		t.Errorf("%d roads are open", len(open))
	}
	for what, n := range map[string]int{"sessions": len(w.journeys.sessions), "terms": len(w.journeys.terms), "answers": len(w.journeys.answers)} {
		if n > maxRoadsKept+256 {
			t.Errorf("%d %s are kept", n, what)
		}
	}
	for address, good := range map[string]bool{
		"https://village.example.com": true, "https://village.example.com:8443": true, "http://village.example.com": false,
		`https://a"><script>alert(1)</script>`: false, "https://a.example.com/x": false, "https://me@a.example.com": false,
	} {
		if got := villageAddress(address); (got == address) != good || !good && got != "" {
			t.Errorf("%s becomes %q", address, got)
		}
	}
}
