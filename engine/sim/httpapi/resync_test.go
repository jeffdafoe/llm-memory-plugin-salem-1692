package httpapi

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
)

// resync_test.go — LLM-1201. A client that connects late, or again, reads the
// village over REST. Whatever only a live frame carries is lost to it: after a
// deploy the bowls were gone from the Tavern's tables.

// resyncReads are the reads a connecting client makes.
var resyncReads = map[string]any{
	"agents":   AgentDTO{},
	"objects":  ObjectDTO{},
	"world":    WorldStateDTO{},
	"assets":   AssetDTO{},
	"settings": SettingsDTO{},
	"pc_me":    pcMeResponse{},
	"quotes":   pcQuotesResponse{},
	"terrain":  TerrainDTO{},
}

// frameResync says, for every frame the engine sends, which field of which read
// carries the same state ("read.field"), or "-" for a frame that carries none:
// something that happened, over as soon as it is shown.
var frameResync = map[string]string{
	"agent_ticks_paused_changed":        "settings.settings",
	"asset_door_updated":                "assets.door_offset_x",
	"asset_footprint_updated":           "assets.footprint",
	"asset_stand_updated":               "assets.stand_offset_x",
	"asset_state_tags_updated":          "assets.states",
	"asset_visible_when_inside_updated": "assets.visible_when_inside",
	"damage_news_changed":               "world.damaged",
	"door_note_changed":                 "objects.has_note",
	"music_changed":                     "world.music_at",
	"night_color_changed":               "world.night_color",
	"noticeboard_content_changed":       "objects.content_text",
	"npc_agent_changed":                 "agents.llm_memory_agent",
	"npc_appearance_changed":            "agents.work_clothes",
	"npc_arrived":                       "agents.x",
	"npc_attributes_changed":            "agents.attributes",
	"npc_coins_changed":                 "agents.coins",
	"npc_created":                       "agents.id",
	"npc_deleted":                       "agents.id",
	"npc_display_name_changed":          "agents.display_name",
	"npc_dormancy_changed":              "agents.state",
	"npc_drinking_ended":                "agents.drinking_at",
	"npc_drinking_started":              "agents.drinking_at",
	"npc_home_structure_changed":        "agents.home_structure_id",
	"npc_inside_changed":                "agents.inside_structure_id",
	"npc_lantern_changed":               "agents.lantern_lit_until",
	"npc_meal_ended":                    "agents.meal",
	"npc_meal_started":                  "agents.meal",
	"npc_move_stopped":                  "agents.x",
	"npc_needs_changed":                 "agents.hunger",
	"npc_room_square_changed":           "agents.room",
	"npc_schedule_changed":              "agents.schedule_start_minute",
	"npc_source_activity_changed":       "agents.source_activity_kind",
	"npc_spoke":                         "pc_me.recent_speech",
	"npc_sprite_changed":                "agents.sprite",
	"npc_walking":                       "agents.walk",
	"npc_way_changed":                   "agents.walk",
	"npc_work_structure_changed":        "agents.work_structure_id",
	"object_condition_changed":          "objects.condition",
	"object_hearth_changed":             "objects.hearth_lit_until",
	"home_fire_changed":                 "objects.home_fire_out",
	"object_created":                    "objects.id",
	"object_deleted":                    "objects.id",
	"objects_created":                   "objects.id",
	"objects_deleted":                   "objects.id",
	"objects_changed":                   "objects.tags",
	"object_display_name_changed":       "objects.display_name",
	"object_loiter_offset_changed":      "objects.loiter_offset_x",
	"object_sign_changed":               "objects.sign",
	"object_moved":                      "objects.x",
	"object_promoted_to_structure":      "objects.has_interior",
	"object_state_changed":              "objects.current_state",
	"pay_countered":                     "quotes.counters",
	"quote_posted":                      "quotes.quotes",
	"pc_needs_changed":                  "pc_me.needs",
	"pc_sleep_ended":                    "pc_me.sleeping_until",
	"pc_sleep_started":                  "pc_me.sleeping_until",
	"attention_changed":                 "pc_me.attention",
	"guest_called":                      "pc_me.guest",
	"cart_changed":                      "world.carts",
	"snow_tier_changed":                 "world.snow_tier",
	"story_changed":                     "pc_me.story",
	"terrain_updated":                   "terrain.version",
	"village_object_tags_updated":       "objects.tags",
	"weather_changed":                   "world.weather",
	"world_phase_changed":               "world.phase",
	"zoom_settings_changed":             "world.zoom_min_admin",

	"client_trigger": "-",
	// It has no content. An open panel reads GET /api/village/coordinator, and the line about
	// requests is in pc_me.attention.
	"coordinator_changed": "-",
	// Whoever misses it gets 401 guest_over, with the same address (LLM-1638).
	"guest_home":    "-",
	"livestock_fed": "-",
	"outhouse_used": "-",
	"pay_offer":     "-",
	"pay_resolved":  "-",
	"room_event":    "-",
	// Connecting answers the candle, so there is never one to restore; the
	// client lowers its own (main.gd _on_ws_reconnected).
	"pc_idle_prompt":         "-",
	"pc_idle_prompt_cleared": "-",
	"hello":                  "-",
}

// The agents fields world.gd takes from the raw row, not through normalize_agent.
var rawAgentFields = map[string]bool{"lantern_lit_until": true}

func TestEveryFrameIsResynced(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	frame := regexp.MustCompile(`WireFrame\{\s*Type:\s*"([a-z_]+)"`)
	anyFrame := regexp.MustCompile(`WireFrame\{\s*[^}\s]`)
	sent := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		named := frame.FindAllStringSubmatch(string(src), -1)
		if n := len(anyFrame.FindAll(src, -1)); n != len(named) {
			t.Errorf("%s makes %d frames and names the type of %d: write the type as a string there, so this test can read it", f, n, len(named))
		}
		for _, m := range named {
			sent[m[1]] = true
		}
	}
	// normalize_agent is a whitelist: an agents field it does not copy never
	// reaches the villager (LLM-768, LLM-810).
	api, err := os.ReadFile("../../../client/scripts/village_api.gd")
	if err != nil {
		t.Fatal(err)
	}
	_, normalize, _ := strings.Cut(string(api), "\nfunc normalize_agent(")
	normalize, _, _ = strings.Cut(normalize, "\nfunc ")
	for name := range sent {
		where, ok := frameResync[name]
		if !ok {
			t.Errorf("frame %q: a client that connects late misses it. Put its state in one of the resync reads and name the field in frameResync, or mark it \"-\" if it carries none", name)
			continue
		}
		if where == "-" {
			continue
		}
		read, field, _ := strings.Cut(where, ".")
		dto, ok := resyncReads[read]
		if !ok || !hasJSONField(reflect.TypeOf(dto), field) {
			t.Errorf("frame %q: no field %q in the resync reads", name, where)
		}
		if read == "agents" && !rawAgentFields[field] && !strings.Contains(normalize, `dto.get("`+field+`"`) && !strings.Contains(normalize, `dto["`+field+`"]`) {
			t.Errorf("frame %q: village_api.gd normalize_agent drops %q", name, field)
		}
	}
	for name := range frameResync {
		if !sent[name] {
			t.Errorf("frameResync lists %q, which the engine does not send", name)
		}
	}
}

func hasJSONField(t reflect.Type, name string) bool {
	for i := range t.NumField() {
		tag, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if tag == name {
			return true
		}
	}
	return false
}

func TestAgentsCarryWalkAndMeal(t *testing.T) {
	at := time.Date(2026, 12, 5, 0, 6, 0, 0, time.UTC)
	path := []sim.GridPoint{{X: 1, Y: 1}, {X: 2, Y: 1}, {X: 3, Y: 1}, {X: 4, Y: 1}}
	stew := func(need sim.NeedKey, kind sim.ItemKind, when time.Time) (sim.DwellCreditKey, *sim.DwellCredit) {
		return sim.DwellCreditKey{ObjectID: "tavern", Attribute: need, Source: sim.DwellSourceItem},
			&sim.DwellCredit{ObjectID: "tavern", Attribute: need, Source: sim.DwellSourceItem, Kind: kind, LastCreditedAt: when}
	}
	eating := map[sim.DwellCreditKey]*sim.DwellCredit{}
	for _, need := range []sim.NeedKey{"hunger", "cold"} {
		k, c := stew(need, "stew", at)
		eating[k] = c
	}
	k, c := stew("thirst", "ale", at.Add(-time.Minute))
	eating[k] = c
	resting := map[sim.DwellCreditKey]*sim.DwellCredit{
		{ObjectID: "tree", Attribute: "tiredness", Source: sim.DwellSourceObject}: {ObjectID: "tree", Source: sim.DwellSourceObject},
	}
	snap := &sim.Snapshot{PublishedAt: at, Actors: map[sim.ActorID]*sim.ActorSnapshot{
		"on path": {Pos: sim.TilePos{X: 2, Y: 1}, MoveDestKind: "position", WalkPath: path, WalkAttemptID: 7},
		"beside":  {Pos: sim.TilePos{X: 3, Y: 2}, MoveDestKind: "position", WalkPath: path},
		"arrived": {Pos: sim.TilePos{X: 4, Y: 1}, MoveDestKind: "position", WalkPath: path},
		"eating":  {DwellCredits: eating},
		"resting": {DwellCredits: resting},
	}}
	byID := map[string]AgentDTO{}
	for _, a := range agentsFromSnapshot(snap, nil) {
		byID[a.ID] = a
	}

	want := walkWireDTO{ID: "on path", Path: []tilePointDTO{{2, 1}, {3, 1}, {4, 1}}, DestKind: "position", AttemptID: 7}
	if got := byID["on path"].Walk; got == nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("walk = %+v, want %+v", got, want)
	}
	// Round someone in the way: from where they are, then back on the path.
	if got := byID["beside"].Walk; got == nil || !reflect.DeepEqual(got.Path, []tilePointDTO{{3, 2}, {3, 1}, {4, 1}}) {
		t.Errorf("walk beside the path = %+v", got)
	}
	for _, id := range []string{"arrived", "eating", "resting"} {
		if got := byID[id].Walk; got != nil {
			t.Errorf("%s walk = %+v, want none", id, got)
		}
	}
	if got := byID["eating"].Meal; got == nil || *got != (mealDTO{Item: "stew", StructureID: "tavern", Credits: 2}) {
		t.Errorf("meal = %+v, want stew with 2 credits", got)
	}
	for _, id := range []string{"on path", "resting"} {
		if got := byID[id].Meal; got != nil {
			t.Errorf("%s meal = %+v, want none", id, got)
		}
	}
}

// TestAgentsCarryDrinkingAt: the read names the well only while the drinker
// stands at it; the credit alone outlives their leaving (LLM-1569).
func TestAgentsCarryDrinkingAt(t *testing.T) {
	zero := 0
	well := &sim.VillageObject{ID: "well", DisplayName: "Well", AssetID: "stone",
		LoiterOffsetX: &zero, LoiterOffsetY: &zero, Pos: sim.WorldPos{X: 100, Y: 100}}
	at := well.Pos.Tile()
	credit := func(need sim.NeedKey, source sim.DwellCreditSource) map[sim.DwellCreditKey]*sim.DwellCredit {
		return map[sim.DwellCreditKey]*sim.DwellCredit{
			{ObjectID: "well", Attribute: need, Source: source}: {ObjectID: "well", Attribute: need, Source: source},
		}
	}
	thirst := credit("thirst", sim.DwellSourceObject)
	snap := &sim.Snapshot{
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{"well": well},
		Assets:         map[sim.AssetID]*sim.Asset{"stone": {ID: "stone"}},
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"drinking":    {Pos: at, DwellCredits: thirst},
			"beside":      {Pos: sim.TilePos{X: at.X + 1, Y: at.Y}, DwellCredits: thirst},
			"gone":        {Pos: sim.TilePos{X: at.X + 5, Y: at.Y}, DwellCredits: thirst},
			"setting off": {Pos: at, MoveDestKind: "position", DwellCredits: thirst},
			"indoors":     {Pos: at, InsideStructureID: "inn", DwellCredits: thirst},
			"resting":     {Pos: at, DwellCredits: credit("tiredness", sim.DwellSourceObject)},
			"ale":         {Pos: at, DwellCredits: credit("thirst", sim.DwellSourceItem)},
			"quenched":    {Pos: at},
		},
	}
	want := map[string]string{"drinking": "well", "beside": "well"}
	for _, a := range agentsFromSnapshot(snap, nil) {
		if a.DrinkingAt != want[a.ID] {
			t.Errorf("%s: drinking_at = %q, want %q", a.ID, a.DrinkingAt, want[a.ID])
		}
	}
}

func TestOpenCounters(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 6, 0, 0, time.UTC)
	counter := func(buyer, seller sim.ActorID, ago time.Duration) *sim.PayLedgerEntry {
		return &sim.PayLedgerEntry{BuyerID: buyer, SellerID: seller, ItemKind: "stew", Qty: 1, Amount: 3, CounterAmount: 5,
			ConsumeNow: true, State: sim.PayLedgerStateCountered, ResolvedAt: now.Add(-ago)}
	}
	pc := &sim.ActorSnapshot{CurrentHuddleID: "h1"}
	snap := &sim.Snapshot{PublishedAt: now,
		Actors: map[sim.ActorID]*sim.ActorSnapshot{
			"pc":   pc,
			"john": {DisplayName: "John Ellis", CurrentHuddleID: "h1"},
			"mary": {DisplayName: "Mary", CurrentHuddleID: "h2"},
		},
		PayLedger: map[sim.LedgerID]*sim.PayLedgerEntry{
			1: counter("pc", "john", time.Minute),
			2: counter("other", "john", time.Minute), // someone else's offer
			3: counter("pc", "mary", time.Minute),    // not in this conversation
			4: counter("pc", "john", 2*time.Hour),    // too old to answer
			5: counter("pc", "john", time.Minute),    // answered by 6
			6: {ParentID: 5, BuyerID: "pc", SellerID: "john", State: sim.PayLedgerStatePending},
		},
	}
	want := []pcCounterDTO{{LedgerID: 1, Seller: "John Ellis", Item: "stew", Qty: 1, Amount: 5, Original: 3,
		payTermsDTO: payTermsDTO{OriginalPayment: "3 coins", CounterPayment: "5 coins"}, ConsumeNow: true, AgeSeconds: 60}}
	if got := openCounters(snap, "pc", pc); !reflect.DeepEqual(got, want) {
		t.Errorf("counters = %+v, want %+v", got, want)
	}
}
