package pg

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// actors_away_integration_test.go — LLM-1542, real pg: a person who is away is in every
// save and comes back from it as he was, and nothing that others do meanwhile can make
// the save of the village fail. Only a real database has the foreign keys that delete the
// memories of an actor who is not saved, and the unique rules that count somebody who is
// not in the village.

const (
	awayStore  = sim.StructureID("cccccccc-0000-0000-0000-000000001542") // John's shop, with two bedrooms
	awayHouse  = sim.StructureID("dddddddd-0000-0000-0000-000000001542") // John's home
	awayBench  = sim.VillageObjectID("eeeeeeee-0000-0000-0000-000000001542")
	awayTent   = sim.VillageObjectID("ffffffff-0000-0000-0000-000000001542")
	awayJohn   = sim.ActorID("aaaaaaaa-0000-0000-0000-000000001542")
	awayHannah = sim.ActorID("bbbbbbbb-0000-0000-0000-000000001542")
	awayWendy  = sim.ActorID("99999999-0000-0000-0000-000000001542") // a player
)

// awayVillage is a saved and loaded village. Its world does not run: a command is called
// directly, as in bookingInn.
type awayVillage struct {
	t    *testing.T
	f    *integrationFixture
	repo sim.Repository
	w    *sim.World
	now  time.Time
}

func newAwayVillage(t *testing.T) *awayVillage {
	t.Helper()
	f := newFixture(t)
	v := &awayVillage{t: t, f: f, repo: NewRepository(f.Pool), now: time.Now().UTC().Truncate(time.Microsecond)}
	v.exec(`INSERT INTO item_kind (name, display_label, category) VALUES
		('flour', 'Flour', 'material'), ('hammer', 'Hammer', 'tool'), ('coat', 'Coat', 'garment'), ('salt', 'Salt', 'material')
		ON CONFLICT DO NOTHING`)
	v.exec(`INSERT INTO attribute_definition (slug, display_name, description, scope) VALUES
		('businessowner', 'Businessowner', '', 'actor') ON CONFLICT DO NOTHING`)

	w := checkpointableWorld(v.repo)
	object := func(id sim.VillageObjectID, owner sim.ActorID) {
		w.VillageObjects[id] = &sim.VillageObject{ID: id, AssetID: sim.AssetID(uuidAssetWell), EntryPolicy: sim.EntryPolicyOpen, OwnerActorID: owner}
	}
	object(sim.VillageObjectID(awayStore), awayJohn)
	object(sim.VillageObjectID(awayHouse), "")
	object(awayBench, "")
	w.Structures = map[sim.StructureID]*sim.Structure{
		awayStore: {ID: awayStore, DisplayName: "General Store", Rooms: []*sim.Room{
			{ID: 2, StructureID: awayStore, Kind: sim.RoomKindPrivate, Name: "bedroom_1"},
			{ID: 3, StructureID: awayStore, Kind: sim.RoomKindPrivate, Name: "bedroom_2"},
		}},
		awayHouse: {ID: awayHouse, DisplayName: "Ellis House"},
	}
	last := v.now.Add(-time.Hour)
	w.Actors = map[sim.ActorID]*sim.Actor{
		awayJohn: {ID: awayJohn, DisplayName: "John Ellis", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle,
			HomeStructureID: awayHouse, WorkStructureID: awayStore, Coins: 60,
			Needs:         map[sim.NeedKey]int{"hunger": 5, "thirst": 3, "tiredness": 7, "cold": 0},
			Goods:         sim.GoodsOf(map[sim.ItemKind]int{"flour": 20, "hammer": 1}).WithBought(map[sim.ItemKind]sim.Purchase{"flour": {Seller: "Joseph Scott", At: last}}),
			Attributes:    map[string][]byte{"businessowner": []byte(`{"flavor": "shop", "restock": [{"item": "flour", "source": "buy", "max": 30}]}`)},
			Narrative:     &sim.NarrativeState{SeedText: "a careful man", AboutMe: "I keep the store.", CreatedAt: last, UpdatedAt: last},
			Acquaintances: map[string]sim.Acquaintance{"Hannah Boggs": {FirstInteractedAt: last}},
			Relationships: map[sim.ActorID]*sim.Relationship{awayHannah: {SummaryText: "She pays on time.", InteractionCount: 4, CreatedAt: last, UpdatedAt: last,
				SalientFacts: []sim.SalientFact{{At: last, Kind: "paid", Text: "Hannah paid 4 coins"}}}},
		},
		awayHannah: {ID: awayHannah, DisplayName: "Hannah Boggs", Kind: sim.KindNPCShared, LLMAgent: sim.VendorAgentName, State: sim.StateIdle, Coins: 50,
			HomeStructureID: awayHouse,
			Relationships:   map[sim.ActorID]*sim.Relationship{awayJohn: {SummaryText: "An honest shopkeeper.", CreatedAt: last, UpdatedAt: last}}},
		awayWendy: {ID: awayWendy, DisplayName: "Wendy", Kind: sim.KindPC, LoginUsername: "wendy", State: sim.StateIdle, Coins: 9},
	}
	v.w = w
	v.save("the seed")
	// What he did is in the action log, whose rows go with his actor row.
	v.exec(`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name)
		VALUES ($1, now(), 'agent', 'spoke', '{"text": "Good day."}', 'ok', 'John Ellis')`, string(awayJohn))
	v.start()
	return v
}

func (v *awayVillage) exec(sql string, args ...any) {
	v.t.Helper()
	if _, err := v.f.Pool.Exec(v.t.Context(), sql, args...); err != nil {
		v.t.Fatalf("%s: %v", sql, err)
	}
}

// start loads the village from its last save. What was not saved is lost, as in a crash.
func (v *awayVillage) start() {
	v.t.Helper()
	w, err := LoadWorld(v.t.Context(), v.repo, true /*requireAllImpl*/)
	if err != nil {
		v.t.Fatalf("the engine does not start: %v", err)
	}
	v.w = w
}

func (v *awayVillage) save(when string) {
	v.t.Helper()
	cp := v.w.BuildCheckpointSnapshot()
	cp.ClampToPersistable()
	if err := SaveWorld(v.t.Context(), v.repo, cp); err != nil {
		v.t.Fatalf("the save %s: %v", when, err)
	}
}

func (v *awayVillage) restart(when string) { v.t.Helper(); v.save(when); v.start() }

func (v *awayVillage) count(sql string, args ...any) (n int) {
	v.t.Helper()
	if err := v.f.Pool.QueryRow(v.t.Context(), sql, args...).Scan(&n); err != nil {
		v.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// putAway moves somebody to the other map by hand. These tests are about the save; how a
// person really goes is in away_travel_integration_test.go.
func (v *awayVillage) putAway(id sim.ActorID, status sim.AwayStatus) *sim.Actor {
	a := v.w.Actors[id]
	a.Away = &sim.AwayRecord{Status: status, Since: v.now.Add(-26 * time.Hour)}
	delete(v.w.Actors, id)
	v.w.AwayActors[id] = a
	return a
}

// TestIntegration_Away_IsInEverySave: three restarts, and he is the man who left. Without
// his row in the save, the first one deletes him, and all of these with him.
func TestIntegration_Away_IsInEverySave(t *testing.T) {
	v := newAwayVillage(t)
	john := v.putAway(awayJohn, sim.AwayTraveling)
	john.Away.Coins = 15
	john.Away.Pack = sim.PackOf(
		sim.Lot{Kind: "coat", Qty: 2, Worn: []int{90, 30}},
		sim.Lot{Kind: "salt", Qty: 3, Bought: sim.Purchase{Seller: "Silas Thorne", At: v.now.Add(-48 * time.Hour)}},
	)
	if !sim.RecordChangeNotice(v.w, john, sim.OperatorNewsChange{Text: "The well is mended."}, v.now) {
		t.Fatal("the notice was refused")
	}
	want := sim.CloneActor(john)

	for _, when := range []string{"first", "second", "third"} {
		v.restart(when)
		if v.w.Actors[awayJohn] != nil {
			t.Fatalf("%s restart: he is in the village", when)
		}
		got := v.w.AwayActors[awayJohn]
		if got == nil || got.Away == nil {
			t.Fatalf("%s restart: he is gone", when)
		}
		record := func(r *sim.AwayRecord) *sim.AwayRecord { // without the pack, whose fields are its own
			r = r.Clone()
			r.Pack = sim.Goods{}
			return r
		}
		for what, pair := range map[string][2]any{
			"away record":   {record(got.Away), record(want.Away)},
			"away pack":     {got.Away.Pack.Rows(), want.Away.Pack.Rows()},
			"coins":         {got.Coins, want.Coins},
			"goods":         {got.Goods.Rows(), want.Goods.Rows()},
			"needs":         {got.Needs, want.Needs},
			"relationships": {got.Relationships, want.Relationships},
			"acquaintances": {got.Acquaintances, want.Acquaintances},
			"narrative":     {got.Narrative, want.Narrative},
			"home":          {got.HomeStructureID, want.HomeStructureID},
			"work":          {got.WorkStructureID, want.WorkStructureID},
		} {
			if !reflect.DeepEqual(inUTC(pair[0]), inUTC(pair[1])) {
				t.Errorf("%s restart, %s: %+v, want %+v", when, what, pair[0], pair[1])
			}
		}
		if got.BusinessownerState == nil || got.RestockPolicy == nil {
			t.Errorf("%s restart: keeper %v, stock rules %v: he would come home with no trade", when, got.BusinessownerState, got.RestockPolicy)
		}
		if len(got.Notices) != 1 {
			t.Errorf("%s restart: %d notices wait for him, want 1", when, len(got.Notices))
		}
		if rel := v.w.Actors[awayHannah].Relationships[awayJohn]; rel == nil || rel.SummaryText != "An honest shopkeeper." {
			t.Errorf("%s restart: what Hannah thinks of him is %+v", when, rel)
		}
		if n := v.count(`SELECT count(*) FROM agent_action_log WHERE actor_id = $1`, string(awayJohn)); n != 1 {
			t.Errorf("%s restart: %d of his log lines are left, want 1", when, n)
		}
	}
}

// inUTC makes the times of the two sides comparable: the database gives them back in the
// zone of this machine. DeepEqual looks at the zone too.
func inUTC(x any) any {
	var fix func(reflect.Value)
	fix = func(rv reflect.Value) {
		switch rv.Kind() {
		case reflect.Pointer:
			if !rv.IsNil() {
				fix(rv.Elem())
			}
		case reflect.Struct:
			if rv.Type() == reflect.TypeFor[sim.Goods]() {
				return
			}
			if tm, ok := rv.Interface().(time.Time); ok {
				rv.Set(reflect.ValueOf(tm.UTC()))
				return
			}
			for i := range rv.NumField() {
				fix(rv.Field(i))
			}
		case reflect.Slice:
			for i := range rv.Len() {
				fix(rv.Index(i))
			}
		case reflect.Map:
			for _, k := range rv.MapKeys() {
				e := reflect.New(rv.Type().Elem()).Elem()
				e.Set(rv.MapIndex(k))
				fix(e)
				rv.SetMapIndex(k, e)
			}
		}
	}
	p := reflect.New(reflect.TypeOf(x))
	p.Elem().Set(reflect.ValueOf(x))
	fix(p.Elem())
	return p.Elem().Interface()
}

// TestIntegration_Away_UniqueRules: four unique rules of the database count a person who
// is away. Each time the engine must refuse, and the village must still be saved: with a
// second one saved, every save after it would fail.
func TestIntegration_Away_UniqueRules(t *testing.T) {
	t.Run("name", func(t *testing.T) {
		v := newAwayVillage(t)
		v.putAway(awayJohn, sim.AwayTraveling)
		v.restart("with him away")
		if _, err := sim.CreatePC("newcomer", "John Ellis", "", v.now).Fn(v.w); !errors.Is(err, sim.ErrDisplayNameTaken) {
			t.Errorf("a new player took his name: %v", err)
		}
		if _, err := sim.SetActorDisplayName(awayHannah, "John Ellis").Fn(v.w); !errors.Is(err, sim.ErrDisplayNameTaken) {
			t.Errorf("a villager took his name: %v", err)
		}
		v.restart("after the refusals")
	})
	t.Run("name of a guest who left", func(t *testing.T) {
		v := newAwayVillage(t)
		v.putAway(awayJohn, sim.AwayLeft)
		v.restart("with him gone home")
		if _, err := sim.CreatePC("newcomer", "John Ellis", "", v.now).Fn(v.w); !errors.Is(err, sim.ErrDisplayNameTaken) {
			t.Errorf("a new player took his name: %v", err)
		}
		v.restart("after the refusal")
	})
	t.Run("login", func(t *testing.T) {
		v := newAwayVillage(t)
		v.putAway(awayWendy, sim.AwayTraveling)
		v.restart("with her away")
		if _, err := sim.CreatePC("wendy", "Mercy", "", v.now).Fn(v.w); !errors.Is(err, sim.ErrPlayerAway) {
			t.Errorf("she got a second character: %v", err)
		}
		v.restart("after the refusal")
	})
	t.Run("room", func(t *testing.T) {
		v := newAwayVillage(t)
		v.exec(`INSERT INTO item_kind (name, display_label, category, capabilities) VALUES ('nights_stay', 'a night''s stay', 'service', '{service,lodging}') ON CONFLICT DO NOTHING`)
		until, longer := v.now.Add(3*time.Hour), v.now.Add(30*time.Hour)
		rent := func(who sim.ActorID, ledger int64, until time.Time) sim.RoomID {
			t.Helper()
			res, err := sim.AssignBedroomForLodger(awayStore, who, ledger, until).Fn(v.w)
			if err != nil {
				t.Fatal(err)
			}
			v.w.Orders[sim.OrderID(ledger)] = &sim.Order{ID: sim.OrderID(ledger), LedgerID: sim.LedgerID(ledger), State: sim.OrderStateDelivered, Item: "nights_stay", Qty: 1, Amount: 4,
				BuyerID: who, SellerID: awayJohn, ConsumerIDs: []sim.ActorID{who}, CreatedAt: v.now, DeliveredAt: &v.now, ReadyBy: night(v.now), ExpiresAt: until}
			return res.(sim.AssignBedroomResult).RoomID
		}
		his := rent(awayHannah, 101, until)
		v.save("with the room")
		v.putAway(awayHannah, sim.AwayTraveling)
		v.restart("with the lodger away")
		if other := rent(awayWendy, 102, longer); other == his || other == 0 {
			t.Errorf("Wendy got room %d, want the free one, not %d", other, his)
		}
		v.restart("with both rooms let")
		if other := v.w.AwayActors[awayHannah].RoomAccess[sim.RoomAccessKey{RoomID: his, Source: sim.AccessSourceLedger}]; other == nil || !other.Active {
			t.Fatalf("the room of the lodger who is away: %+v, want it still hers", other)
		}
		// It ends for her as for anybody, and can then be let.
		if _, err := sim.ExpireRoomAccess(until.Add(time.Minute)).Fn(v.w); err != nil {
			t.Fatal(err)
		}
		if grant := v.w.AwayActors[awayHannah].RoomAccess[sim.RoomAccessKey{RoomID: his, Source: sim.AccessSourceLedger}]; grant.Active {
			t.Error("her nights are over and the room is still hers")
		}
		if got := rent(awayJohn, 103, longer); got != his {
			t.Errorf("got room %d, want %d, which is free now that her nights are over", got, his)
		}
		v.restart("after her nights")
	})
	t.Run("id", func(t *testing.T) {
		v := newAwayVillage(t)
		john := v.putAway(awayJohn, sim.AwayTraveling)
		v.save("with him away")
		v.w.Actors[awayJohn] = sim.CloneActor(john)
		err := SaveWorld(t.Context(), v.repo, v.w.BuildCheckpointSnapshot())
		if err == nil || !strings.Contains(err.Error(), string(awayJohn)) {
			t.Errorf("a man in both maps was saved: %v", err)
		}
		delete(v.w.Actors, awayJohn)
		v.restart("with one of him")
	})
}

// TestIntegration_Away_ThingsChangeWhileHeIsAway: his row is as he left it, and the
// village is not. Neither the start nor a save may stop at that.
func TestIntegration_Away_ThingsChangeWhileHeIsAway(t *testing.T) {
	v := newAwayVillage(t)
	v.putAway(awayJohn, sim.AwayTraveling)
	v.save("with him away")

	// A need that is newer than his rows, and his home taken down.
	v.exec(`DELETE FROM actor_need WHERE actor_id = $1 AND key = 'cold'`, string(awayJohn))
	v.exec(`UPDATE actor SET home_structure_id = NULL WHERE id = $1`, string(awayHannah))
	v.exec(`DELETE FROM structure WHERE id = $1`, string(awayHouse))
	v.start()
	john := v.w.AwayActors[awayJohn]
	if cold, ok := john.Needs["cold"]; !ok || cold != 0 {
		t.Errorf("needs %v: the new one is not there", john.Needs)
	}
	if john.HomeStructureID != "" || john.WorkStructureID != awayStore {
		t.Errorf("home %q and work %q, want none and the store", john.HomeStructureID, john.WorkStructureID)
	}
	v.restart("afterwards")

	// His shop goes while the engine runs, and it is saved and started before he is back.
	delete(v.w.Structures, awayStore)
	delete(v.w.VillageObjects, sim.VillageObjectID(awayStore))
	v.restart("without his shop")
	if john := v.w.AwayActors[awayJohn]; john == nil || john.WorkStructureID != "" {
		t.Errorf("after the start without his shop: %+v", john)
	}
}

// TestIntegration_Away_AfterARollback: an engine from before the column was started again,
// did not know that he is away, and saved him in the middle of the village: in a
// conversation, in a building, asleep. It left the new columns as they were. The next
// start must work, and he is away again with what he took.
func TestIntegration_Away_AfterARollback(t *testing.T) {
	v := newAwayVillage(t)
	john := v.putAway(awayJohn, sim.AwayTraveling)
	john.Away.Coins, john.Away.Pack = 15, sim.PackOf(sim.Lot{Kind: "salt", Qty: 3})
	scene, err := sim.CreateScene("test", sim.NewStructureBound(awayStore), v.now).Fn(v.w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sim.JoinHuddle(awayHannah, awayStore, scene.(sim.SceneID), v.now).Fn(v.w); err != nil {
		t.Fatal(err)
	}
	v.save("with him away")
	v.exec(`INSERT INTO huddle_member (huddle_id, actor_id) SELECT huddle_id, $1 FROM huddle_member LIMIT 1`, string(awayJohn))
	v.exec(`UPDATE actor SET inside_structure_id = $2, inside_room_id = 2, sim_state = 'sleeping', sleeping_until = now() + interval '5 hours',
		current_huddle_id = (SELECT huddle_id FROM huddle_member LIMIT 1) WHERE id = $1`, string(awayJohn), string(awayStore))
	v.exec(`INSERT INTO refresh_attribute (name, display_label) VALUES ('tiredness', 'Tiredness') ON CONFLICT DO NOTHING`)
	v.exec(`INSERT INTO actor_dwell_credit (actor_id, object_id, attribute, source, last_credited_at, dwell_delta, dwell_period_minutes)
		VALUES ($1, $2, 'tiredness', 'object', now(), -1, 5)`, string(awayJohn), string(awayBench))

	v.start()
	got := v.w.AwayActors[awayJohn]
	if got == nil || v.w.Actors[awayJohn] != nil || got.Away.Coins != 15 || got.Away.Pack.Len() != 1 {
		t.Fatalf("after the start: %+v, want him away with 15 coins and his salt", got)
	}
	if got.InsideStructureID != "" || got.InsideRoomID != 0 || got.CurrentHuddleID != "" || got.State != sim.StateIdle || got.SleepingUntil != nil {
		t.Errorf("he is away and in %q room %d, huddle %q, %s", got.InsideStructureID, got.InsideRoomID, got.CurrentHuddleID, got.State)
	}
	for _, h := range v.w.Huddles {
		if _, in := h.Members[awayJohn]; in {
			t.Errorf("he is away and in the conversation %s", h.ID)
		}
	}
	v.save("with him cleared")
	if n := v.count(`SELECT (SELECT count(*) FROM actor_dwell_credit WHERE actor_id = $1) + (SELECT count(*) FROM huddle_member WHERE actor_id = $1::text)`, string(awayJohn)); n != 0 {
		t.Errorf("%d rows of him are left in the village", n)
	}
	// The object that he sat at goes. A saved seat at it would make each save fail.
	delete(v.w.VillageObjects, awayBench)
	v.restart("without the bench")
}

// TestIntegration_Away_PlayerKeepsStoryAndTent: a row that the start does not load is
// deleted by the next save, and a tent without an owner is taken down.
func TestIntegration_Away_PlayerKeepsStoryAndTent(t *testing.T) {
	v := newAwayVillage(t)
	v.exec(`INSERT INTO asset (id, name, category, default_state) VALUES ($1, 'Tent', 'structure', 'closed') ON CONFLICT DO NOTHING`, string(sim.TentAssetID))
	v.w.VillageObjects[awayTent] = &sim.VillageObject{ID: awayTent, AssetID: sim.TentAssetID, OwnerActorID: awayWendy, CurrentState: sim.TentStateClosed, EntryPolicy: sim.EntryPolicyOwner}
	v.w.Structures[sim.StructureID(awayTent)] = &sim.Structure{ID: sim.StructureID(awayTent), DisplayName: "Wendy's tent"}
	v.w.Actors[awayWendy].HomeStructureID = sim.StructureID(awayTent)
	beats := len(v.w.StoryProgress[awayWendy])
	if beats == 0 {
		t.Fatal("the story of the player has not begun: this test would show nothing")
	}
	// Not as it is at the start of a story, which a start would make anew.
	done := v.now.Add(-time.Hour)
	var beat sim.StoryMissionID
	for id, p := range v.w.StoryProgress[awayWendy] {
		beat, p.FinishedAt, p.FinishSeenAt = id, done, done
		break
	}
	v.putAway(awayWendy, sim.AwayTraveling)
	for _, when := range []string{"first", "second"} {
		v.restart(when)
		if got := len(v.w.StoryProgress[awayWendy]); got != beats {
			t.Errorf("%s restart: %d story beats, want %d", when, got, beats)
		}
		if n := v.count(`SELECT count(*) FROM pc_story_mission WHERE actor_id = $1`, string(awayWendy)); n != beats {
			t.Errorf("%s restart: %d saved story beats, want %d", when, n, beats)
		}
		if p := v.w.StoryProgress[awayWendy][beat]; p == nil || !p.FinishedAt.Equal(done) {
			t.Errorf("%s restart: beat %s is %+v, want it finished at %v", when, beat, p, done)
		}
		if v.w.VillageObjects[awayTent] == nil || v.w.VillageObjects[awayTent].OwnerActorID != awayWendy || v.w.AwayActors[awayWendy].HomeStructureID != sim.StructureID(awayTent) {
			t.Fatalf("%s restart: the tent was taken down", when)
		}
	}
}

// TestIntegration_Away_CoinsAreRemembered: what passed between two people is read from the
// action log at each start. With one of them away, both still know it when he is back.
func TestIntegration_Away_CoinsAreRemembered(t *testing.T) {
	v := newAwayVillage(t)
	v.exec(`INSERT INTO agent_action_log (actor_id, occurred_at, source, action_type, payload, result, speaker_name)
		VALUES ($1, now() - interval '1 hour', 'agent', 'paid', '{"recipient": "John Ellis", "amount": 4, "for": "flour"}', 'ok', 'Hannah Boggs')`, string(awayHannah))
	v.putAway(awayJohn, sim.AwayTraveling)
	v.restart("with him away")
	if v.w.CoinRecord[awayHannah][awayJohn] == nil || v.w.CoinRecord[awayJohn][awayHannah] == nil {
		t.Errorf("coin record %+v: nothing between Hannah and John", v.w.CoinRecord)
	}
}

// TestIntegration_Away_NightlyPush: the day he left has lines, so he is pushed. The mind
// of a guest who has gone home belongs to his own village.
func TestIntegration_Away_NightlyPush(t *testing.T) {
	v := newAwayVillage(t)
	v.putAway(awayJohn, sim.AwayTraveling)
	v.putAway(awayHannah, sim.AwayLeft)
	v.save("with both gone")
	actors, err := NewSimPushStore(v.f.Pool).AgentizedActors(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(actors) != 1 || actors[0].ID != awayJohn {
		t.Errorf("the push has %+v, want John alone", actors)
	}
}

// TestIntegration_Away_DownMigration: with the purse and the pack back in his row, an
// engine from before the column finds everything he owns. The up runs twice without harm.
func TestIntegration_Away_DownMigration(t *testing.T) {
	v := newAwayVillage(t)
	john := v.putAway(awayJohn, sim.AwayTraveling)
	john.Away.Coins, john.Away.Pack = 15, sim.PackOf(sim.Lot{Kind: "salt", Qty: 3}, sim.Lot{Kind: "flour", Qty: 5}, sim.Lot{Kind: "coat", Qty: 2, Worn: []int{9}})
	v.putAway(awayWendy, sim.AwayLeft)
	v.save("with both gone")
	dir, err := findMigrationsDir()
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		v.exec(string(sql))
	}
	beforeThings(t, v.f)
	run("LLM-1542-away_up.sql")
	afterThings(t, v.f)
	if v.start(); v.w.AwayActors[awayJohn] == nil {
		t.Fatal("the up, run again, brought him home")
	}
	beforeThings(t, v.f)
	// More than a pack at home can hold: the down says so and changes nothing.
	v.exec(`UPDATE actor_away_item SET quantity = 32760 WHERE item_kind = 'flour'`)
	down, err := os.ReadFile(filepath.Join(dir, "LLM-1542-away_down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.f.Pool.Exec(t.Context(), string(down)); err == nil || !strings.Contains(err.Error(), string(awayJohn)+" flour") {
		t.Fatalf("the down with too much flour: %v", err)
	}
	if n := v.count(`SELECT coins FROM actor WHERE id = $1 AND presence = 'away'`, string(awayJohn)); n != 60 {
		t.Errorf("the down that failed left him %d coins at home, want 60", n)
	}
	v.exec(`UPDATE actor_away_item SET quantity = 5 WHERE item_kind = 'flour'`)

	run("LLM-1542-away_down.sql")
	if n := v.count(`SELECT count(*) FROM actor WHERE id = $1`, string(awayWendy)); n != 0 {
		t.Error("the guest who had left is still in the table")
	}
	for kind, want := range map[string]int{"salt": 3, "flour": 25, "coat": 2, "hammer": 1} {
		if n := v.count(`SELECT quantity FROM actor_inventory WHERE actor_id = $1 AND item_kind = $2`, string(awayJohn), kind); n != want {
			t.Errorf("after the down he has %d %s, want %d", n, kind, want)
		}
	}
	if n := v.count(`SELECT coins FROM actor WHERE id = $1`, string(awayJohn)); n != 75 {
		t.Errorf("after the down he has %d coins, want 75", n)
	}
	run("LLM-1542-away_up.sql")
	afterThings(t, v.f)
	v.start()
	john = v.w.Actors[awayJohn]
	if john == nil || john.Coins != 75 || john.Goods.Len() != 4 {
		t.Errorf("after the down: %+v, want him here with 75 coins and four kinds of goods", john)
	}
	if v.w.Actors[awayWendy] != nil {
		t.Error("the down put a guest who had left into the village")
	}
}
