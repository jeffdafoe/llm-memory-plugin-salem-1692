package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/pg"
)

// players_rows_test.go — LLM-1552: the rows of the walk table for a player, on the two villages
// of journeys_test.go. What concerns a browser is in package httpapi, and the whole of it with
// two real engines in players_engines_test.go. The names of the rows are those on the ticket.

const wendy = "wendy"

// asPlayer makes the traveler a player with a purse, a pack, a tent and a look, who stands at
// the sign.
func (j *journeyTest) asPlayer() {
	j.t.Helper()
	res := j.salem.must(sim.CreatePC(wendy, "Wendy Cole", "", j.now)).(sim.CreatePCResult)
	j.who = res.ActorID
	var err error
	if j.guest, err = sim.GuestActorID(j.salem.id, j.who); err != nil {
		j.t.Fatal(err)
	}
	a := j.salem.w.Actors[j.who]
	a.Coins = 60
	a.Goods = sim.GoodsOf(map[sim.ItemKind]int{journeyWare: 8, "ale": 5, sim.TentItemKind: 1})
	a.Standing = 7
	look, err := sim.NewOutfitSprite(j.who, "Wendy Cole", json.RawMessage(`[`+
		`{"sheet":"res://assets/characters/layers/body.png","ramps":{"skin":4}},`+
		`{"sheet":"res://assets/characters/layers/shirt.png","ramps":{"c4":25}}]`))
	if err != nil {
		j.t.Fatal(err)
	}
	if err := j.salem.sprites().UpsertRigSprite(j.t.Context(), look); err != nil {
		j.t.Fatal(err)
	}
	j.salem.must(sim.SetPCOutfit(wendy, look))
	j.toSign(j.salem, j.who)
	j.coins = a.Coins + j.beverly.person("Hannah Boggs").Coins
	j.salem.save()
	j.settle()
}

func (j *journeyTest) toSign(v *roadside, who sim.ActorID) {
	j.t.Helper()
	at := v.w.SignTo(v.other.id, sim.TilePos{}).Pos.Tile()
	v.must(sim.SetActorPosition(who, sim.TilePos{X: at.X, Y: at.Y + 1}, j.now))
}

// arrives sends her, and has her in Beverly at the end.
func (j *journeyTest) arrives() {
	j.t.Helper()
	j.salem.must(sim.StartPlayerJourney(wendy, j.beverly.id, j.now))
	j.settle()
	j.is("away", "here")
}

// door asks for a code and returns its hash, when Beverly knows it.
func (j *journeyTest) door(code string) string {
	j.t.Helper()
	hash := sim.SecretHash(code)
	way := j.salem.must(sim.AskDoor(wendy, hash, j.now)).(sim.Doorway)
	j.settle()
	select {
	case <-way.Opened:
	default:
		j.t.Fatal("Beverly does not say that it knows the code")
	}
	return hash
}

func (j *journeyTest) enters(v *roadside, code, session string) error {
	_, err := sim.EnterByDoor(code, session, j.now).Fn(v.w)
	return err
}

func (j *journeyTest) shut(v *roadside, code, why string) {
	j.t.Helper()
	if err := j.enters(v, code, "x"); !errors.Is(err, sim.ErrDoorShut) {
		j.t.Errorf("%s: %v", why, err)
	}
}

// sessionIs is what the published world of Beverly says of a session: "", "good" or "held".
func (j *journeyTest) sessionIs(hash string) string {
	switch s := j.beverly.published().GuestSessions[hash]; {
	case s.Login == "":
		return ""
	case s.Held:
		return "held"
	}
	return "good"
}

func (j *journeyTest) refusal(c sim.Command, v *roadside, want error) {
	j.t.Helper()
	if _, err := c.Fn(v.w); !errors.Is(err, want) {
		j.t.Errorf("%v, want %v", err, want)
	}
}

func (j *journeyTest) ended(how string) sim.JourneyEnd {
	j.t.Helper()
	end := j.salem.published().JourneyEnds[j.who]
	if end.How != how || end.VillageName != "Beverly" {
		j.t.Errorf("the journey ended %+v, want %s", end, how)
	}
	return end
}

var playerRows = []struct {
	name string
	do   func(*journeyTest)
}{
	{"there and back", func(j *journeyTest) {
		t, home := j.t, j.salem.w
		start := sim.StartPlayerJourney(wendy, j.beverly.id, j.now)
		at := home.Actors[j.who].Pos
		j.salem.must(sim.SetActorPosition(j.who, sim.TilePos{X: at.X + 12, Y: at.Y}, j.now))
		j.refusal(start, j.salem, sim.ErrNotAtSign)
		j.refusal(sim.StartPlayerJourney("nobody", j.beverly.id, j.now), j.salem, sim.ErrPCNotFound)
		j.refusal(sim.StartPlayerJourney(wendy, j.salem.id, j.now), j.salem, sim.ErrNoRoadSign)
		j.refusal(sim.StartJourney(j.who, j.beverly.id, 1, 0, nil, j.now), j.salem, sim.ErrNotAVillager) // the operator's way
		j.toSign(j.salem, j.who)
		home.Actors[j.who].Coins = 400
		j.coins += 340
		plan := j.salem.must(sim.PlanPlayerJourney(wendy, j.beverly.id, j.now)).(sim.JourneyPlan)
		if plan.Coins != 300 || plan.StayCoins != 100 || len(plan.Goods) != 2 || len(plan.Stay) != 1 || plan.Stay[0].ItemKind != string(sim.TentItemKind) {
			t.Errorf("the plan is %+v", plan)
		}
		if home.Actors[j.who] == nil {
			t.Fatal("the plan has sent her away")
		}
		j.arrives()
		if a := home.AwayActors[j.who]; a.Coins != 100 || a.Goods.Count(sim.TentItemKind) != 1 || a.Away.Coins != 300 || a.Standing != 7 {
			t.Errorf("at home there are %d coins and %v, with her %d, Standing %d", a.Coins, a.Goods.Counts(), a.Away.Coins, a.Standing)
		}
		g := j.beverly.w.Actors[j.guest]
		if !g.GuestIsPlayer() || g.LoginUsername != "wendy@salem" || g.DisplayName != "Wendy Cole of Salem" || g.Coins != 300 || g.Goods.Count(journeyWare) != 8 ||
			g.Goods.Count(sim.TentItemKind) != 0 || g.Standing != 0 || g.IsAdmin || g.SpriteID != sim.OutfitSpriteID(j.guest) || len(j.beverly.w.StoryProgress[j.guest]) != 0 {
			t.Errorf("in Beverly she is %+v", g)
		}
		if look := string(j.beverly.w.Sprites[g.SpriteID].Layers); !strings.Contains(look, "body.png") || !strings.Contains(look, "shirt.png") {
			t.Errorf("she looks like %s", look)
		}
		j.beverly.save() // the row of her look is there, or this fails
		j.refusal(sim.StartPlayerJourney("wendy@salem", j.salem.id, j.now), j.beverly, sim.ErrBeginsAtHome)
		j.refusal(sim.StartPlayerJourney(wendy, j.beverly.id, j.now), j.salem, sim.ErrPlayerAway)
		j.refusal(sim.CreatePC(wendy, "Wendy Cole", "", j.now), j.salem, sim.ErrPlayerAway)

		g.Coins, g.Needs["hunger"] = 290, 9
		j.beverly.person("Hannah Boggs").Coins += 10
		j.beverly.must(sim.SetActorPosition(j.guest, sim.TilePos{X: g.Pos.X + 12, Y: g.Pos.Y}, j.now))
		j.refusal(sim.GoHome("wendy@salem", j.now), j.beverly, sim.ErrNotAtSign)
		j.toSign(j.beverly, j.guest)
		j.refusal(sim.GoHome(wendy, j.now), j.beverly, sim.ErrNotAGuest)
		j.beverly.must(sim.GoHome("wendy@salem", j.now))
		j.settle()
		j.is("home", "left, settled")
		if a := home.Actors[j.who]; a.Coins != 390 || a.Needs["hunger"] != 9 || a.Goods.Count(journeyWare) != 8 || a.Goods.Count(sim.TentItemKind) != 1 || a.Standing != 7 || a.SpriteID != sim.OutfitSpriteID(j.who) {
			t.Errorf("home again she is %+v", a)
		}
		j.ended(sim.EndBack)
	}},
	{"D1 O5 two people with one code", func(j *journeyTest) {
		j.arrives()
		code := j.door("one")
		if err := j.enters(j.beverly, code, "first"); err != nil {
			j.t.Fatal(err)
		}
		j.shut(j.beverly, code, "the second")
		if j.sessionIs("first") != "good" || j.sessionIs("x") != "" {
			j.t.Error("not the first one is in")
		}
	}},
	{"D1b a late copy of the message does not open a used door", func(j *journeyTest) {
		j.arrives()
		code := j.door("one")
		_ = j.enters(j.beverly, code, "first")
		trip := j.salem.w.AwayActors[j.who].Away.Trip.ID
		body, _ := json.Marshal(sim.JourneyBody{Trip: trip, Door: code})
		j.beverly.do(sim.HearJourney(j.salem.id, "journey_door", body, j.now))
		j.shut(j.beverly, code, "after a late copy")
		// And one that never was used, when there is a newer one.
		older := j.door("two")
		newer := j.door("three")
		body, _ = json.Marshal(sim.JourneyBody{Trip: trip, Door: older})
		j.beverly.do(sim.HearJourney(j.salem.id, "journey_door", body, j.now))
		j.shut(j.beverly, older, "the one before the last")
		if err := j.enters(j.beverly, newer, "second"); err != nil {
			j.t.Error("the last one:", err)
		}
		if j.sessionIs("first") != "" || j.sessionIs("second") != "good" { // D4
			j.t.Error("a new entry does not end the session before it")
		}
	}},
	{"D2 a code after five minutes", func(j *journeyTest) {
		j.arrives()
		code := j.door("one")
		j.pass(sim.DoorTime-time.Second, time.Minute)
		early := j.door("two")
		j.now = j.now.Add(sim.DoorTime - time.Second)
		if err := j.enters(j.beverly, early, "in time"); err != nil {
			j.t.Error("a second before the end:", err)
		}
		late := j.door("three")
		j.now = j.now.Add(sim.DoorTime)
		j.shut(j.beverly, late, "after five minutes")
		j.shut(j.beverly, code, "long after")
	}},
	{"D3 a code in another village, or a wrong one", func(j *journeyTest) {
		j.arrives()
		code := j.door("one")
		j.shut(j.salem, code, "in her own village")
		j.shut(j.beverly, sim.SecretHash("another"), "a wrong one")
		j.shut(j.beverly, "", "none")
	}},
	{"T5 the door is for a player of that village only", func(j *journeyTest) {
		j.arrives()
		trip := j.salem.w.AwayActors[j.who].Away.Trip.ID
		says := func(from, trip, hash string) bool {
			body, _ := json.Marshal(sim.JourneyBody{Trip: trip, Door: hash})
			res := j.beverly.must(sim.HearJourney(from, "journey_door", body, j.now)).(sim.JourneyStep)
			return slices.ContainsFunc(res.Say, func(m sim.JourneyMessage) bool { return m.Kind == "journey_door_open" })
		}
		good := sim.SecretHash("a")
		for what, opens := range map[string]bool{
			"another village": says("33333333-3333-4333-8333-333333333333", trip, good),
			"another trip":    says(j.salem.id, "99999999-0000-4000-8000-000000000009", sim.SecretHash("b")),
			"no hash":         says(j.salem.id, trip, "a"),
			"the code itself": says(j.salem.id, trip, sim.NewSecret()),
		} {
			if opens {
				j.t.Errorf("the door opens for %s", what)
			}
		}
		n := 0
		for i := range 200 {
			if says(j.salem.id, trip, sim.SecretHash(strings.Repeat("x", i+1))) {
				n++
			}
		}
		if n != 50 {
			j.t.Errorf("a village can have %d codes for one guest", n)
		}
	}},
	{"C1 her session ends with the journey", func(j *journeyTest) {
		j.arrives()
		_ = j.enters(j.beverly, j.door("one"), "s")
		code := j.door("two")
		j.toSign(j.beverly, j.guest)
		j.beverly.must(sim.GoHome("wendy@salem", j.now))
		if j.sessionIs("s") != "" {
			j.t.Error("she has gone, and her cookie opens the village")
		}
		j.shut(j.beverly, code, "a code after she has gone")
		j.settle()
		j.toSign(j.salem, j.who)
		j.arrives()
		if j.sessionIs("s") != "" {
			j.t.Error("the cookie of the last journey is good again")
		}
	}},
	{"C2 C3 C4 the host restarts, and she is held", func(j *journeyTest) {
		j.arrives()
		if j.enters(j.beverly, j.door("zero"), "older") != nil {
			j.t.Fatal("she cannot come in")
		}
		if login := j.beverly.must(sim.EnterByDoor(j.door("one"), "unsaved", j.now)); login != "wendy@salem" {
			j.t.Errorf("it is %v who has come in", login)
		}
		j.beverly.crash()
		if j.sessionIs("unsaved") != "" {
			j.t.Error("a session that was never saved")
		}
		j.settle()
		_ = j.enters(j.beverly, j.door("two"), "saved")
		code := j.door("three")
		j.beverly.save()
		j.beverly.crash()
		j.is("away", "held")
		if got := j.sessionIs("saved"); got != "held" {
			j.t.Errorf("after the restart the session is %q", got)
		}
		j.shut(j.beverly, code, "a code from before the restart")
		j.settle()
		j.is("away", "here")
		if got := j.sessionIs("saved"); got != "good" {
			j.t.Errorf("when her home has answered it is %q", got)
		}
		// No word from home for ten minutes.
		j.roads(false)
		j.pass(sim.LeaseTime+time.Minute, time.Minute)
		if got := j.sessionIs("saved"); got != "held" {
			j.t.Errorf("without a word from home it is %q", got)
		}
		j.roads(true)
		j.settle()
		if got := j.sessionIs("saved"); got != "good" {
			j.t.Errorf("when the road is open again it is %q", got)
		}
	}},
	{"C5 home restarts", func(j *journeyTest) {
		j.arrives()
		j.salem.crash()
		j.refusal(sim.AskDoor(wendy, sim.SecretHash("a"), j.now), j.salem, sim.ErrNotThereYet)
		j.settle()
		j.door("one")
	}},
	{"C6 T8 the road is shut, and she comes home", func(j *journeyTest) {
		j.arrives()
		j.roads(false)
		j.refusal(sim.AskDoor(wendy, sim.SecretHash("a"), j.now), j.salem, sim.ErrRoadImpassable)
		if p := j.salem.must(sim.CallPlayerHome(wendy, j.now)).(sim.AwayPerson); !p.CalledHome {
			j.t.Error("she is home at once, and may be active in Beverly")
		}
		j.refusal(sim.AskDoor(wendy, sim.SecretHash("a"), j.now), j.salem, sim.ErrCalledHome)
		j.is("away", "here")
		j.pass(quarter, 30*time.Second)
		j.is("home", "held")
		j.ended(sim.EndSilent)
	}},
	{"C7 she is called home and stands far from the sign", func(j *journeyTest) {
		j.arrives()
		g := j.beverly.w.Actors[j.guest]
		j.beverly.must(sim.SetActorPosition(j.guest, sim.TilePos{X: g.Pos.X + 12, Y: g.Pos.Y}, j.now))
		j.refusal(sim.CallPlayerHome("nobody", j.now), j.salem, sim.ErrNotAway)
		j.salem.must(sim.CallPlayerHome(wendy, j.now))
		j.settle()
		j.is("away", "here")
		j.pass(6*time.Minute, 30*time.Second)
		j.is("home", "left, settled")
		j.ended(sim.EndBack)
	}},
	{"she is refused", func(j *journeyTest) {
		j.beverly.w.Settings.GuestsMaxPresent = 0
		j.salem.must(sim.StartPlayerJourney(wendy, j.beverly.id, j.now))
		j.settle()
		j.is("home", "unknown")
		if end := j.ended(sim.EndRefused); end.Reason != sim.RefusedFull {
			j.t.Errorf("she reads %+v", end)
		}
		j.pass(time.Hour+time.Minute, 10*time.Minute)
		if len(j.salem.published().JourneyEnds) != 0 {
			j.t.Error("she reads it for ever")
		}
	}},
	{"T9 more comes home than may", func(j *journeyTest) {
		j.arrives()
		g := j.beverly.w.Actors[j.guest]
		g.Coins = 100_000
		g.Goods.Set("ale", 200)
		g.Goods.Set(sim.HornLanternKind, 1)
		delete(j.salem.w.ItemKinds, sim.HornLanternKind) // Salem has no name for it
		j.toSign(j.beverly, j.guest)
		j.beverly.must(sim.GoHome("wendy@salem", j.now))
		j.settle()
		j.is("home", "left, settled")
		if end := j.ended(sim.EndBack); end.LostCoins != 99_500 || len(end.Lost) != 1 || end.Lost[0].ItemKind != "ale" || end.Lost[0].Quantity != 140 || !end.MoreLost {
			j.t.Errorf("she reads %+v", end)
		}
	}},
	{"T4 a look that is not all known here", func(j *journeyTest) {
		look := j.salem.w.Sprites[sim.OutfitSpriteID(j.who)]
		strange := *look
		strange.Chosen = json.RawMessage(strings.Replace(string(look.Layers), "]", `,{"sheet":"res://assets/characters/layers/crown.png","ramps":{"c9":1},"evil":true}]`, 1))
		j.salem.w.Sprites[look.ID] = &strange
		j.arrives()
		g := j.beverly.w.Actors[j.guest]
		if got := string(j.beverly.w.Sprites[g.SpriteID].Layers); g.SpriteID != sim.OutfitSpriteID(j.guest) || strings.Contains(got, "crown") || strings.Contains(got, "evil") || !strings.Contains(got, "shirt") {
			j.t.Errorf("she wears %s", got)
		}
	}},
	{"T4b no look that is known here", func(j *journeyTest) {
		j.salem.w.Actors[j.who].SpriteID = j.salem.person(johnEllis).SpriteID // and not that of our John
		j.arrives()
		j.beverly.save()
		g := j.beverly.w.Actors[j.guest]
		if g.SpriteID != sim.OutfitSpriteID(j.guest) || !strings.Contains(string(j.beverly.w.Sprites[g.SpriteID].Layers), "breeches") {
			j.t.Errorf("she wears %q", g.SpriteID)
		}
	}},
	{"S1 her look cannot be stored now", func(j *journeyTest) {
		j.noLooks = true
		j.salem.must(sim.StartPlayerJourney(wendy, j.beverly.id, j.now))
		j.settle()
		j.is("away", "unknown")
		j.noLooks = false
		j.pass(30*time.Second, 5*time.Second)
		j.is("away", "here")
		j.beverly.save()
	}},
	{"T6 no address to send a browser to", func(j *journeyTest) {
		j.arrives()
		for _, address := range []string{"http://beverly.example.com", "https://a:b@beverly.example.com", "https://beverly.example.com/x", "https://", "javascript:alert(1)", "https://beverly.example.com?a", "//beverly.example.com"} {
			j.address = address
			j.roads(true)
			j.settle()
			j.refusal(sim.AskDoor(wendy, sim.SecretHash("a"), j.now), j.salem, sim.ErrNoAddress)
		}
	}},
	{"X14 a host that takes no players", func(j *journeyTest) {
		var terms sim.JourneyBody
		terms.Kinds, terms.MaxCoins, terms.MaxGoods = []sim.ItemKind{journeyWare}, 300, 40
		body, _ := json.Marshal(terms)
		j.salem.do(sim.HearJourney(j.beverly.id, "journey_terms", body, j.now))
		j.refusal(sim.StartPlayerJourney(wendy, j.beverly.id, j.now), j.salem, sim.ErrTakesNoPlayers)
	}},
	{"R1 her room at home", func(j *journeyTest) {
		a := j.salem.w.Actors[j.who]
		inn, room := sim.StructureID(""), sim.RoomID(0)
		for id, s := range j.salem.w.Structures {
			for _, r := range s.Rooms {
				if r.Kind == sim.RoomKindPrivate && strings.HasPrefix(r.Name, "bedroom") {
					inn, room = id, r.ID
				}
			}
		}
		if inn == "" {
			j.t.Fatal("there is no inn")
		}
		until := j.now.Add(time.Hour).UTC()
		j.arrives()
		seen := j.now.Add(100 * 24 * time.Hour) // so it is not the hold for a player who is offline
		a.LastPCSeenAt = &seen
		j.salem.diskFull = true // a paid room needs the row of its purchase, which is not there
		a.RoomAccess = map[sim.RoomAccessKey]*sim.RoomAccess{{RoomID: room, Source: sim.AccessSourceLedger}: {RoomID: room, Source: sim.AccessSourceLedger, Active: true, LedgerID: 1, CreatedAt: j.now.UTC(), ExpiresAt: &until}}
		coins := a.Coins
		for range 72 { // the engine looks each minute
			j.salem.must(sim.RebookLodgersDue(j.now))
			j.salem.must(sim.ExpireRoomAccess(j.now))
			j.now = j.now.Add(time.Hour)
		}
		grant := j.salem.w.AwayActors[j.who].RoomAccess[sim.RoomAccessKey{RoomID: room, Source: sim.AccessSourceLedger}]
		if grant == nil || !grant.Active || !grant.ExpiresAt.After(until.Add(24*time.Hour)) || a.Coins != coins {
			j.t.Errorf("after three days her room is %+v, and she has %d coins of %d", grant, a.Coins, coins)
		}
	}},
	{"T10 a village that lies makes no endless coins", func(j *journeyTest) {
		for n := range sim.DefaultPlayerJourneysPerDay {
			if n > 0 {
				j.toSign(j.salem, j.who)
			}
			j.arrives()
			j.toSign(j.beverly, j.guest)
			j.beverly.must(sim.GoHome("wendy@salem", j.now))
			j.settle()
		}
		j.toSign(j.salem, j.who)
		start := func() sim.Command { return sim.StartPlayerJourney(wendy, j.beverly.id, j.now) }
		j.refusal(start(), j.salem, sim.ErrEnoughForToday)
		j.now = j.now.Add(24 * time.Hour)
		j.settle()
		j.toSign(j.salem, j.who)
		// One who was refused has not been away.
		j.beverly.w.Settings.GuestsMaxPresent = 0
		for range sim.DefaultPlayerJourneysPerDay + 2 {
			j.salem.must(start())
			j.settle()
			j.is("home", "left, settled")
			j.toSign(j.salem, j.who)
		}
	}},
	{"T11 nothing is stored for a guest who is refused", func(j *journeyTest) {
		var before int
		count := func() (n int) {
			if err := j.beverly.pool.QueryRow(j.t.Context(), `SELECT count(*) FROM npc_sprite`).Scan(&n); err != nil {
				j.t.Fatal(err)
			}
			return n
		}
		j.arrives()
		before = count()
		look := j.salem.w.Sprites[sim.OutfitSpriteID(j.who)].Layers
		for what, c := range map[string]struct{ name, login, want string }{
			"her name": {"Wendy Cole", "ann", sim.RefusedName}, "her login": {"Ann Pike", wendy, sim.RefusedLogin},
		} {
			body, _ := json.Marshal(sim.JourneyBody{Trip: "99999999-0000-4000-8000-000000000001", Person: "99999999-0000-4000-8000-000000000002", Name: c.name, Login: c.login, Layers: look})
			step := j.beverly.must(sim.HearJourney(j.salem.id, "journey_guest", body, j.now)).(sim.JourneyStep)
			if len(step.Say) != 1 || step.Say[0].Kind != "journey_refused" || step.Say[0].Body.Reason != c.want || step.Dress != nil {
				j.t.Errorf("%s: %+v", what, step)
			}
		}
		if n := count(); n != before {
			j.t.Errorf("%d looks are stored for nobody", n-before)
		}
	}},
	{"T12 a village that floods this one", func(j *journeyTest) {
		body, _ := json.Marshal(sim.JourneyBody{})
		said := func() (n int) {
			for range 1000 {
				n += len(j.beverly.must(sim.HearJourney(j.salem.id, "journey_ask_terms", body, j.now)).(sim.JourneyStep).Say)
			}
			return n
		}
		j.now = j.now.Add(2 * time.Minute)
		if n := said(); n != 300 {
			j.t.Errorf("it gets %d answers in a minute", n)
		}
		j.now = j.now.Add(time.Minute)
		if n := said(); n != 300 {
			j.t.Errorf("and %d in the next", n)
		}
	}},
	{"every message arrives twice", func(j *journeyTest) {
		j.twice = true
		j.arrives()
		_ = j.enters(j.beverly, j.door("one"), "s")
		j.toSign(j.beverly, j.guest)
		j.beverly.must(sim.GoHome("wendy@salem", j.now))
		j.settle()
		j.is("home", "left, settled")
		if a := j.salem.w.Actors[j.who]; a.Coins != 60 || a.Goods.Count(journeyWare) != 8 {
			j.t.Errorf("she has %d coins and %v", a.Coins, a.Goods.Counts())
		}
	}},
}

func (v *roadside) sprites() *pg.SpritesRepo { return pg.NewSpritesRepo(v.pool) }

// published is the snapshot of the world as it is now, as the routes read it. The world of
// these tests does not run, so it runs for one command.
func (v *roadside) published() *sim.Snapshot {
	v.j.t.Helper()
	ctx, stop := context.WithCancel(v.j.t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		v.w.Run(ctx)
	}()
	if _, err := v.w.Send(sim.Command{Fn: func(*sim.World) (any, error) { return nil, nil }}); err != nil {
		v.j.t.Fatal(err)
	}
	stop()
	<-done
	return v.w.Published()
}
