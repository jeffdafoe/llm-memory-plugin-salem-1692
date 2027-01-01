package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/repo/mem"
)

func intPtr(v int) *int { return &v }

// seededWorld stands up a running mem-backed world and applies a command that
// sets world state + a couple of actors and an object. Because Run republishes
// before replying to a command, world.Published() reflects these once Send
// returns, so the handlers (which read Published()) see them.
func seededWorld(t *testing.T) *sim.World {
	t.Helper()
	repo, _ := mem.NewRepository()
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.Run(ctx)

	_, err = w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Phase = sim.PhaseNight
		world.Environment.Weather = "clear"
		world.Environment.Atmosphere = "a hush over the square"
		world.Actors["hannah"] = &sim.Actor{
			ID: "hannah", DisplayName: "Hannah", Kind: sim.KindNPCShared,
			State: sim.StateIdle, Role: "innkeeper", Pos: sim.TilePos{X: 3, Y: 4},
			InsideStructureID: "tavern",
			LLMAgent:          "hannah-va",
			SpriteID:          "sprite-1", Facing: "east",
			// Editor metadata (ZBBS-HOME-290). Two attributes (assert sorted on
			// the wire), home/work anchors, and the schedule window set.
			Attributes: map[string][]byte{
				"tavernkeeper":  []byte("{}"),
				"businessowner": []byte(`{"flavor":"warm"}`),
			},
			HomeStructureID:  "cottage-3",
			WorkStructureID:  "tavern",
			ScheduleStartMin: intPtr(480),
			ScheduleEndMin:   intPtr(1080),
			// Live needs (ZBBS-HOME-462) — asserted on the wire by TestHandleAgents.
			Needs: map[sim.NeedKey]int{"hunger": 14, "thirst": 9, "tiredness": 3},
			// Coins (LLM-70) — purse balance carried on the wire for the editor row.
			Coins: 25,
		}
		world.Actors["bram"] = &sim.Actor{
			ID: "bram", DisplayName: "Bram", Kind: sim.KindPC,
			State: sim.StateWalking, Pos: sim.TilePos{X: 1, Y: 1},
		}
		world.VillageObjects["obj1"] = &sim.VillageObject{
			ID: "obj1", AssetID: "asset-x", Pos: sim.WorldPos{X: 5.5, Y: 6.5},
			CurrentState: "lit", DisplayName: "Tavern", Tags: []string{"vendor"},
		}
		// Noticeboard content for obj1 (ZBBS-HOME-291). AtState is engine-internal
		// (stale-guard) and must NOT reach the wire.
		world.NoticeboardContent = map[sim.VillageObjectID]*sim.NoticeboardContent{
			"obj1": {Text: "Town meeting at dusk.", PostedAt: time.Date(2026, 5, 22, 18, 0, 0, 0, time.UTC), Pinned: 2, AtState: "lit"},
		}
		// Reference state — read by the terrain/assets handlers directly off
		// *sim.World (not the published snapshot). Set here so the post-Send
		// happens-before makes them visible to the test goroutine.
		grid := make([]byte, sim.StartMapW*sim.StartMapH)
		grid[sim.StartArea().Index(0, 0)] = sim.TerrainDirt      // tile (0,0)
		grid[sim.StartArea().Index(2, 1)] = sim.TerrainDeepWater // tile (2,1)
		world.Terrain = &sim.Terrain{Area: sim.StartArea(), Data: grid}
		packURL := "https://cdn.example/tavern.png"
		world.Assets = map[sim.AssetID]*sim.Asset{
			"asset-x": {
				ID: "asset-x", Name: "Tavern", Category: "structure", CategoryGroup: "scenes",
				DefaultState: "unlit", AnchorX: 1.5, AnchorY: 2, Layer: "objects",
				ZIndex: 3, VisibleWhenInside: false,
				FootprintLeft: 1, FootprintRight: 1, FootprintTop: 0, FootprintBottom: 2,
				DoorOffsetX: intPtr(1), DoorOffsetY: intPtr(2),
				Pack: &sim.TilesetPack{ID: "pack1", Name: "Town", URL: &packURL},
				States: []sim.AssetState{
					{ID: 1, State: "unlit", Sheet: "town.png", SrcX: 0, SrcY: 0, SrcW: 64, SrcH: 96, FrameCount: 1, FrameRate: 0},
					{
						ID: 2, State: "lit", Sheet: "town.png", SrcX: 64, SrcY: 0, SrcW: 64, SrcH: 96,
						FrameCount: 2, FrameRate: 4, Tags: []string{"night-active"},
						Light: &sim.AssetLight{Color: "#ffaa33", Radius: 80, Energy: 1.2, OffsetX: 0, OffsetY: -16, PairOffsetX: 32, FlickerAmplitude: 0.1, FlickerPeriodMs: 600},
					},
				},
				Slots: []sim.AssetSlot{{SlotName: "sign", OffsetX: 4, OffsetY: -8}},
			},
			// Engine-only fields populated to prove they DON'T leak to the wire
			// (IsPassage is not one: the client draws by it).
			"asset-y": {
				ID: "asset-y", Name: "Bush", Category: "nature", DefaultState: "default",
				Layer: "objects", IsObstacle: true, IsPassage: true,
				RotationAlgo: "deterministic", TransitionSpreadSeconds: 5,
				OccupiedMinCount: 2, OccupiedNightOnly: true,
				States: []sim.AssetState{{ID: 3, State: "default", Sheet: "nature.png", SrcW: 32, SrcH: 32, FrameCount: 1}},
			},
		}
		spritePackURL := "https://cdn.example/npc/woman_A.png"
		world.Sprites = map[sim.SpriteID]*sim.Sprite{
			"sprite-1": {
				ID: "sprite-1", Name: "Woman A v00", Sheet: "npc/woman_A_v00.png",
				FrameWidth: 64, FrameHeight: 64,
				Pack: &sim.TilesetPack{ID: "tiny-swords", Name: "Tiny Swords", URL: &spritePackURL},
				Animations: []sim.SpriteAnimation{
					{Direction: "south", Animation: "idle", RowIndex: 0, FrameCount: 1, FrameRate: 6},
					{Direction: "south", Animation: "walk", RowIndex: 1, FrameCount: 4, FrameRate: 8},
				},
			},
			"sprite-2": {
				ID: "sprite-2", Name: "Old Man B v02", Sheet: "npc/old_man_B_v02.png",
				FrameWidth: 64, FrameHeight: 64,
			},
		}
		// Attribute-definition catalog (ZBBS-HOME-292). Map insertion order is
		// deliberately not display-name order, so the test proves the handler
		// sorts. Display names sort: Blacksmith < Business Owner < Tavern Keeper.
		world.AttributeDefinitions = map[string]*sim.AttributeDefinition{
			"tavernkeeper":  {Slug: "tavernkeeper", DisplayName: "Tavern Keeper"},
			"businessowner": {Slug: "businessowner", DisplayName: "Business Owner"},
			"blacksmith":    {Slug: "blacksmith", DisplayName: "Blacksmith"},
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatalf("seed command: %v", err)
	}
	return w
}

// okAuth is a test Authenticator: any non-empty token is a valid salem user;
// an empty token is rejected (exercises the missing-token path). Shared with
// hub_test.go (same package).
type okAuth struct{}

func (okAuth) Verify(token string) VerifyResult {
	if token == "" {
		return VerifyResult{Reason: "missing"}
	}
	return VerifyResult{Valid: true, User: &AuthUser{Username: "tester", Realms: []string{"salem"}}}
}

const testToken = "test-token"

func get(t *testing.T, srv *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200; body=%s", path, rec.Code, rec.Body.String())
	}
	return rec
}

func TestHandleWorld(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/world")

	var dto WorldStateDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dto.ContractVersion != ContractVersion {
		t.Errorf("contract_version = %d, want %d", dto.ContractVersion, ContractVersion)
	}
	if dto.Phase != "night" {
		t.Errorf("phase = %q, want night", dto.Phase)
	}
	if dto.Weather != "clear" {
		t.Errorf("weather = %q, want clear", dto.Weather)
	}
	if dto.Atmosphere != "a hush over the square" {
		t.Errorf("atmosphere = %q", dto.Atmosphere)
	}
	// Omit-on-unset-only (LLM-578): the seeded world never transitioned, so
	// last_transition_at must be ABSENT — not the 0001-01-01 zero instant.
	if dto.LastTransitionAt != nil {
		t.Errorf("last_transition_at = %v, want omitted on a never-transitioned world", dto.LastTransitionAt)
	}
	if dto.Build != "" {
		t.Errorf("build = %q, want omitted in a local build", dto.Build)
	}
}

// TestHandleWorld_Build: the deploy-stamped BuildCommit rides the world read,
// so a client can tell its tab predates a deploy (LLM-740).
func TestHandleWorld_Build(t *testing.T) {
	saved := BuildCommit
	BuildCommit = "00aa2b90"
	t.Cleanup(func() { BuildCommit = saved })

	rec := get(t, NewServer(seededWorld(t), okAuth{}), "/api/village/world")
	var dto WorldStateDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dto.Build != "00aa2b90" {
		t.Errorf("build = %q, want 00aa2b90", dto.Build)
	}
}

// TestHandleWorld_TransitionAndBoundaries: last_transition_at rides the public
// world DTO once a transition has happened, alongside the configured dawn/dusk
// "HH:MM" boundaries — the fields the client's phase-curve positioning and the
// editor schedule prepopulation read (LLM-578).
func TestHandleWorld_TransitionAndBoundaries(t *testing.T) {
	w := seededWorld(t)
	at := time.Date(2026, 7, 31, 23, 29, 16, 0, time.UTC)
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		world.Environment.LastPhaseFlipAt = at
		world.Settings.DawnTime = "07:00"
		world.Settings.DuskTime = "19:00"
		return nil, nil
	}}); err != nil {
		t.Fatalf("seed transition: %v", err)
	}

	srv := NewServer(w, okAuth{})
	rec := get(t, srv, "/api/village/world")
	var dto WorldStateDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dto.LastTransitionAt == nil || !dto.LastTransitionAt.Equal(at) {
		t.Errorf("last_transition_at = %v, want %v", dto.LastTransitionAt, at)
	}
	if dto.DawnTime != "07:00" || dto.DuskTime != "19:00" {
		t.Errorf("dawn/dusk = %q/%q, want 07:00/19:00", dto.DawnTime, dto.DuskTime)
	}
}

// TestHandleWorld_RedundantForceKeepsFlipStamp: an idempotent force-phase to
// the CURRENT phase advances the ticker's dedupe stamp but must NOT move the
// DTO's last_transition_at — otherwise a client resyncing right after reads
// "the phase just started", positions its sunset curve at the opposite pole,
// and animates a phantom transition (LLM-578 code_review finding).
func TestHandleWorld_RedundantForceKeepsFlipStamp(t *testing.T) {
	w := seededWorld(t) // seeded phase: night
	srv := NewServer(w, okAuth{})

	// Real flip: night -> day.
	if _, err := w.Send(sim.ApplyPhaseTransition(sim.PhaseDay, true)); err != nil {
		t.Fatalf("real flip: %v", err)
	}
	var first WorldStateDTO
	if err := json.Unmarshal(get(t, srv, "/api/village/world").Body.Bytes(), &first); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if first.LastTransitionAt == nil {
		t.Fatal("last_transition_at absent after a real flip")
	}

	// Redundant force: day -> day.
	if _, err := w.Send(sim.ApplyPhaseTransition(sim.PhaseDay, true)); err != nil {
		t.Fatalf("redundant force: %v", err)
	}
	var second WorldStateDTO
	if err := json.Unmarshal(get(t, srv, "/api/village/world").Body.Bytes(), &second); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if second.LastTransitionAt == nil || !second.LastTransitionAt.Equal(*first.LastTransitionAt) {
		t.Errorf("last_transition_at moved on a redundant force: %v -> %v", first.LastTransitionAt, second.LastTransitionAt)
	}
	// The dedupe stamp DID advance (or at minimum did not regress) — the
	// scheduler still needs it to consider the boundary processed.
	if _, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		if world.Environment.LastTransitionAt.Before(world.Environment.LastPhaseFlipAt) {
			t.Error("dedupe stamp regressed behind the flip stamp")
		}
		return nil, nil
	}}); err != nil {
		t.Fatalf("inspect: %v", err)
	}
}

func TestHandleAgentDrivers(t *testing.T) {
	// The seeded world has bram (pc, no VA) and hannah (llm_memory_agent
	// "hannah-va"). The assignable-driver catalog is the canonical shared VAs
	// unioned with every distinct actor VA, de-duplicated and sorted — so the
	// three shared slugs appear even though no seeded actor points at them, and
	// hannah-va appears exactly once. LLM-256.
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/agent-drivers")

	var drivers []string
	if err := json.Unmarshal(rec.Body.Bytes(), &drivers); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := []string{"hannah-va", "salem-generic", "salem-vendor", "salem-visitor"}
	if !reflect.DeepEqual(drivers, want) {
		t.Fatalf("drivers = %v, want %v", drivers, want)
	}
}

func TestHandleAgents(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/agents")

	var agents []AgentDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &agents); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(agents) != 2 {
		t.Fatalf("len(agents) = %d, want 2", len(agents))
	}
	// Sorted by ID: bram < hannah.
	if agents[0].ID != "bram" || agents[1].ID != "hannah" {
		t.Fatalf("order = [%s %s], want [bram hannah]", agents[0].ID, agents[1].ID)
	}
	bram, hannah := agents[0], agents[1]
	if bram.Kind != "pc" {
		t.Errorf("bram.kind = %q, want pc", bram.Kind)
	}
	if bram.State != "walking" || bram.X != 1 || bram.Y != 1 {
		t.Errorf("bram state/pos = %q (%d,%d)", bram.State, bram.X, bram.Y)
	}
	if hannah.Kind != "npc_shared" {
		t.Errorf("hannah.kind = %q, want npc_shared", hannah.Kind)
	}
	if hannah.Role != "innkeeper" || hannah.X != 3 || hannah.Y != 4 || hannah.InsideStructureID != "tavern" {
		t.Errorf("hannah fields wrong: %+v", hannah)
	}
	if hannah.LLMAgent != "hannah-va" {
		t.Errorf("hannah.llm_memory_agent = %q, want hannah-va", hannah.LLMAgent)
	}
	// bram has no LLMAgent → omitted from the wire (editor picker skips it).
	if bram.LLMAgent != "" {
		t.Errorf("bram.llm_memory_agent = %q, want empty", bram.LLMAgent)
	}
	// Live needs (ZBBS-HOME-462) — carried on the wire for the editor readout.
	if hannah.Hunger != 14 || hannah.Thirst != 9 || hannah.Tiredness != 3 {
		t.Errorf("hannah needs = %d/%d/%d, want 14/9/3", hannah.Hunger, hannah.Thirst, hannah.Tiredness)
	}
	// bram has no needs seeded → nil map → 0/0/0 on the wire. The fields are not
	// omitempty, so a fresh actor reports zeros rather than omitting the keys.
	if bram.Hunger != 0 || bram.Thirst != 0 || bram.Tiredness != 0 {
		t.Errorf("bram needs = %d/%d/%d, want 0/0/0", bram.Hunger, bram.Thirst, bram.Tiredness)
	}
	// Coins (LLM-70) — hannah's purse rides the wire; bram (no balance) reports 0.
	// Not omitempty, so a zero balance is emitted, not dropped.
	if hannah.Coins != 25 {
		t.Errorf("hannah.coins = %d, want 25", hannah.Coins)
	}
	if bram.Coins != 0 {
		t.Errorf("bram.coins = %d, want 0", bram.Coins)
	}
	// hannah has a sprite_id that resolves against the seeded catalog: the
	// inline sprite carries the render subset (no pack) and the animation rows.
	if hannah.Facing != "east" {
		t.Errorf("hannah.facing = %q, want east", hannah.Facing)
	}
	if hannah.Sprite == nil {
		t.Fatal("hannah.sprite should be resolved")
	}
	if hannah.Sprite.ID != "sprite-1" || hannah.Sprite.Sheet != "npc/woman_A_v00.png" || hannah.Sprite.FrameWidth != 64 {
		t.Errorf("hannah sprite fields wrong: %+v", hannah.Sprite)
	}
	if len(hannah.Sprite.Animations) != 2 || hannah.Sprite.Animations[0].Animation != "idle" {
		t.Errorf("hannah sprite animations wrong: %+v", hannah.Sprite.Animations)
	}
	// bram has no sprite_id → Sprite omitted; facing normalizes to "south"
	// (always present so pg-loaded and in-memory actors share a wire shape).
	if bram.Sprite != nil {
		t.Errorf("bram.sprite should be nil, got %+v", bram.Sprite)
	}
	if bram.Facing != "south" {
		t.Errorf("bram.facing = %q, want normalized south", bram.Facing)
	}
	var raw []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	// raw[0] is bram (sorted): sprite key omitted, facing always present.
	if _, present := raw[0]["sprite"]; present {
		t.Errorf("bram sprite should be omitted, got present")
	}
	if f, _ := raw[0]["facing"].(string); f != "south" {
		t.Errorf("bram facing should be present and 'south', got %q", f)
	}
	// inline sprite must NOT carry pack (that's only on the raw catalog).
	hannahRaw := raw[1]["sprite"].(map[string]any)
	if _, present := hannahRaw["pack"]; present {
		t.Errorf("inline agent sprite should not carry pack, got present")
	}

	// Editor metadata (ZBBS-HOME-290). hannah carries all fields; attributes
	// arrive sorted regardless of the source map's iteration order.
	if len(hannah.Attributes) != 2 || hannah.Attributes[0] != "businessowner" || hannah.Attributes[1] != "tavernkeeper" {
		t.Errorf("hannah.attributes = %v, want sorted [businessowner tavernkeeper]", hannah.Attributes)
	}
	if hannah.HomeStructureID != "cottage-3" || hannah.WorkStructureID != "tavern" {
		t.Errorf("hannah home/work = %q/%q, want cottage-3/tavern", hannah.HomeStructureID, hannah.WorkStructureID)
	}
	if hannah.ScheduleStartMin == nil || *hannah.ScheduleStartMin != 480 || hannah.ScheduleEndMin == nil || *hannah.ScheduleEndMin != 1080 {
		t.Errorf("hannah schedule = %v/%v, want 480/1080", hannah.ScheduleStartMin, hannah.ScheduleEndMin)
	}

	// bram is bare: omitempty fields absent, but the schedule *minute
	// fields emit as explicit null (editor reads null = "inherit dawn/dusk").
	if bram.Attributes != nil || bram.HomeStructureID != "" || bram.WorkStructureID != "" {
		t.Errorf("bram editor fields should be empty: %+v", bram)
	}
	if bram.ScheduleStartMin != nil || bram.ScheduleEndMin != nil {
		t.Errorf("bram schedule pointers should be nil, got %v/%v", bram.ScheduleStartMin, bram.ScheduleEndMin)
	}
	bramRaw := raw[0]
	// omitempty keys absent for the bare PC.
	for _, k := range []string{"attributes", "home_structure_id", "work_structure_id"} {
		if _, present := bramRaw[k]; present {
			t.Errorf("bram raw[%q] should be omitted, got present", k)
		}
	}
	// non-omitempty pointer keys present and null.
	for _, k := range []string{"schedule_start_minute", "schedule_end_minute"} {
		v, present := bramRaw[k]
		if !present || v != nil {
			t.Errorf("bram raw[%q] = (present=%v, val=%v), want present and null", k, present, v)
		}
	}
}

func TestHandleObjects(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/objects")

	var objs []ObjectDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &objs); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(objs) != 1 {
		t.Fatalf("len(objects) = %d, want 1", len(objs))
	}
	o := objs[0]
	if o.ID != "obj1" || o.AssetID != "asset-x" || o.X != 5.5 || o.Y != 6.5 {
		t.Errorf("object identity/pos wrong: %+v", o)
	}
	if o.CurrentState != "lit" || o.DisplayName != "Tavern" || len(o.Tags) != 1 || o.Tags[0] != "vendor" {
		t.Errorf("object fields wrong: %+v", o)
	}
	// obj1 has no loiter override and asset-x has door_offset (1,2) on the
	// footprint's east and bottom edges (L1 R1 T0 B2), so the effective offset
	// is the door fallback: one tile out through the wall the door opens on —
	// east, by the corridor's W > E > N > S tie order — (2, 2). Raw override
	// stays null; owner/placed_by/entry are unset on the seed (ZBBS-HOME-289).
	if o.LoiterOffsetX != nil || o.LoiterOffsetY != nil {
		t.Errorf("raw loiter offset = (%v,%v), want null (no override)", o.LoiterOffsetX, o.LoiterOffsetY)
	}
	if o.EffectiveLoiterOffsetX != 2 || o.EffectiveLoiterOffsetY != 2 {
		t.Errorf("effective loiter offset = (%d,%d), want (2,2) door fallback", o.EffectiveLoiterOffsetX, o.EffectiveLoiterOffsetY)
	}
	if o.Owner != "" || o.PlacedBy != "" || o.EntryPolicy != "" {
		t.Errorf("owner/placed_by/entry_policy = %q/%q/%q, want all empty", o.Owner, o.PlacedBy, o.EntryPolicy)
	}
	// obj1 is a noticeboard with authored content (ZBBS-HOME-291): text +
	// posted-at surface; AtState ("lit") does NOT.
	if o.ContentText != "Town meeting at dusk." {
		t.Errorf("content_text = %q, want %q", o.ContentText, "Town meeting at dusk.")
	}
	if o.ContentPostedAt == nil || !o.ContentPostedAt.Equal(time.Date(2026, 5, 22, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("content_posted_at = %v, want 2026-05-22T18:00:00Z", o.ContentPostedAt)
	}
	if o.ContentPinned != 2 {
		t.Errorf("content_pinned = %d, want 2", o.ContentPinned)
	}
	// seededWorld does not seed any Structure rows, so obj1 is a bare
	// placement and has_interior=false. The matching "shared-identity"
	// case is covered by TestHandleObjects_HasInteriorFlag below.
	if o.HasInterior {
		t.Errorf("has_interior = true, want false (no paired Structure for obj1 in seededWorld)")
	}
}

// TestHandleObjects_HasInteriorFlag verifies the ObjectDTO.has_interior
// bool tracks the shared-identity bridge (ZBBS-WORK-351): a VillageObject
// whose id matches a Structure row is has_interior=true (building / legacy
// shelled prop); a bare placement is false. The client uses this to
// dispatch click→structure_enter vs click→object_visit.
func TestHandleObjects_HasInteriorFlag(t *testing.T) {
	w := seededWorld(t)
	_, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		// "obj1" is the bare placement seeded by seededWorld. Add a paired
		// structure-shelled placement sharing its id with a Structure row.
		world.VillageObjects["shelled"] = &sim.VillageObject{
			ID: "shelled", AssetID: "asset-x", Pos: sim.WorldPos{X: 1, Y: 1},
		}
		world.Structures = map[sim.StructureID]*sim.Structure{
			"shelled": {ID: "shelled", DisplayName: "Shelled"},
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	srv := NewServer(w, okAuth{})
	rec := get(t, srv, "/api/village/objects")

	var objs []ObjectDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &objs); err != nil {
		t.Fatalf("decode: %v", err)
	}
	byID := map[string]ObjectDTO{}
	for _, o := range objs {
		byID[o.ID] = o
	}
	bare, ok := byID["obj1"]
	if !ok {
		t.Fatal("expected obj1 in response")
	}
	if bare.HasInterior {
		t.Errorf("obj1 has_interior = true, want false (no paired Structure)")
	}
	shelled, ok := byID["shelled"]
	if !ok {
		t.Fatal("expected shelled in response")
	}
	if !shelled.HasInterior {
		t.Errorf("shelled has_interior = false, want true (paired Structure)")
	}
}

// TestHandleObjects_NoticeboardContentOmitted: an object with no entry in the
// snapshot's NoticeboardContent map omits both content fields on the wire
// (ZBBS-HOME-291). Pairs with TestHandleObjects, which covers the present case.
func TestHandleObjects_NoticeboardContentOmitted(t *testing.T) {
	w := seededWorld(t)
	_, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		// A second placed object with no NoticeboardContent entry.
		world.VillageObjects["plain"] = &sim.VillageObject{
			ID: "plain", AssetID: "asset-x", Pos: sim.WorldPos{X: 1, Y: 1},
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatalf("seed object: %v", err)
	}
	srv := NewServer(w, okAuth{})
	rec := get(t, srv, "/api/village/objects")

	var raw []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	// Sorted by id: "obj1" < "plain". obj1 carries content; plain omits both keys.
	var obj1, plain map[string]any
	for _, r := range raw {
		switch r["id"] {
		case "obj1":
			obj1 = r
		case "plain":
			plain = r
		}
	}
	if obj1 == nil || plain == nil {
		t.Fatalf("expected obj1 + plain in response, got %d objects", len(raw))
	}
	if _, present := obj1["content_text"]; !present {
		t.Error("obj1 should carry content_text")
	}
	if _, present := plain["content_text"]; present {
		t.Error("plain (no content) should omit content_text")
	}
	if _, present := plain["content_posted_at"]; present {
		t.Error("plain (no content) should omit content_posted_at")
	}
}

// TestHandleObjects_LoiterOverrideAndDanglingAsset covers the metadata-read
// paths beyond the seeded obj1: a per-instance loiter override (effective ==
// override), a dangling asset_id with an override (falls back to the override,
// no panic), and a dangling asset_id with no override (effective zero). Also
// checks owner/entry_policy surface. ZBBS-HOME-289.
func TestHandleObjects_LoiterOverrideAndDanglingAsset(t *testing.T) {
	w := seededWorld(t)
	_, err := w.Send(sim.Command{Fn: func(world *sim.World) (any, error) {
		// Override + owner + entry policy, real asset.
		world.VillageObjects["obj2"] = &sim.VillageObject{
			ID: "obj2", AssetID: "asset-x", Pos: sim.WorldPos{X: 5.5, Y: 6.5},
			LoiterOffsetX: intPtr(4), LoiterOffsetY: intPtr(-3),
			OwnerActorID: "hannah", EntryPolicy: sim.EntryPolicyOwner, PlacedBy: "home",
		}
		// Dangling asset_id + override → effective falls back to the override.
		world.VillageObjects["obj3"] = &sim.VillageObject{
			ID: "obj3", AssetID: "ghost-asset", Pos: sim.WorldPos{X: 0, Y: 0},
			LoiterOffsetX: intPtr(2), LoiterOffsetY: intPtr(2),
		}
		// Dangling asset_id, no override → effective zero, no panic.
		world.VillageObjects["obj4"] = &sim.VillageObject{
			ID: "obj4", AssetID: "ghost-asset", Pos: sim.WorldPos{X: 0, Y: 0},
		}
		// Dangling asset_id + ONE-AXIS-ONLY override → treated as no override
		// (mirrors computeLoiterTile's both-or-nothing gate), so effective is
		// (0,0), NOT a per-axis blend. Not reachable via the route (both-or-
		// neither), only via direct world state.
		world.VillageObjects["obj5"] = &sim.VillageObject{
			ID: "obj5", AssetID: "ghost-asset", Pos: sim.WorldPos{X: 0, Y: 0},
			LoiterOffsetX: intPtr(7),
		}
		return nil, nil
	}})
	if err != nil {
		t.Fatalf("seed objects: %v", err)
	}

	srv := NewServer(w, okAuth{})
	rec := get(t, srv, "/api/village/objects")
	var objs []ObjectDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &objs); err != nil {
		t.Fatalf("decode: %v", err)
	}
	byID := map[string]ObjectDTO{}
	for _, o := range objs {
		byID[o.ID] = o
	}

	o2 := byID["obj2"]
	if o2.LoiterOffsetX == nil || *o2.LoiterOffsetX != 4 || o2.EffectiveLoiterOffsetX != 4 || o2.EffectiveLoiterOffsetY != -3 {
		t.Errorf("obj2 loiter = raw(%v,%v) eff(%d,%d), want raw(4,-3) eff(4,-3)", o2.LoiterOffsetX, o2.LoiterOffsetY, o2.EffectiveLoiterOffsetX, o2.EffectiveLoiterOffsetY)
	}
	if o2.Owner != "hannah" || o2.EntryPolicy != "owner-only" || o2.PlacedBy != "home" {
		t.Errorf("obj2 owner/entry/placed = %q/%q/%q, want hannah/owner-only/home", o2.Owner, o2.EntryPolicy, o2.PlacedBy)
	}

	o3 := byID["obj3"]
	if o3.EffectiveLoiterOffsetX != 2 || o3.EffectiveLoiterOffsetY != 2 {
		t.Errorf("obj3 (dangling asset + override) effective = (%d,%d), want (2,2)", o3.EffectiveLoiterOffsetX, o3.EffectiveLoiterOffsetY)
	}

	o4 := byID["obj4"]
	if o4.EffectiveLoiterOffsetX != 0 || o4.EffectiveLoiterOffsetY != 0 {
		t.Errorf("obj4 (dangling asset, no override) effective = (%d,%d), want (0,0)", o4.EffectiveLoiterOffsetX, o4.EffectiveLoiterOffsetY)
	}

	o5 := byID["obj5"]
	if o5.EffectiveLoiterOffsetX != 0 || o5.EffectiveLoiterOffsetY != 0 {
		t.Errorf("obj5 (dangling asset, one-axis override) effective = (%d,%d), want (0,0) — partial override is not honored", o5.EffectiveLoiterOffsetX, o5.EffectiveLoiterOffsetY)
	}
}

func TestHandleTerrain(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/terrain")

	var dto TerrainDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dto.ContractVersion != ContractVersion {
		t.Errorf("contract_version = %d, want %d", dto.ContractVersion, ContractVersion)
	}
	if dto.MapW != sim.StartMapW || dto.MapH != sim.StartMapH {
		t.Errorf("dims = %dx%d, want %dx%d", dto.MapW, dto.MapH, sim.StartMapW, sim.StartMapH)
	}
	if dto.PadX != 0 || dto.PadY != 0 || dto.TileSize != int(sim.TileSize) {
		t.Errorf("pad/tile = (%d,%d) %d, want (%d,%d) %d", dto.PadX, dto.PadY, dto.TileSize, 0, 0, int(sim.TileSize))
	}
	grid, err := base64.StdEncoding.DecodeString(dto.Data)
	if err != nil {
		t.Fatalf("base64 decode data: %v", err)
	}
	if len(grid) != sim.StartMapW*sim.StartMapH {
		t.Fatalf("decoded grid len = %d, want %d", len(grid), sim.StartMapW*sim.StartMapH)
	}
	// Row-major: client indexes data[y*map_w + x].
	if grid[sim.StartArea().Index(0, 0)] != sim.TerrainDirt {
		t.Errorf("tile (0,0) = %d, want dirt %d", grid[sim.StartArea().Index(0, 0)], sim.TerrainDirt)
	}
	if grid[sim.StartArea().Index(2, 1)] != sim.TerrainDeepWater {
		t.Errorf("tile (2,1) = %d, want deep-water %d", grid[sim.StartArea().Index(2, 1)], sim.TerrainDeepWater)
	}
}

func TestHandleTerrain_NilTerrain(t *testing.T) {
	// A world with no terrain loaded still answers with the metadata header and
	// an empty data string (decodes to a zero-length grid client-side).
	repo, handles := mem.NewRepository()
	handles.Terrain.Seed(nil)
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	srv := NewServer(w, okAuth{})
	rec := get(t, srv, "/api/village/terrain")

	var dto TerrainDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if dto.MapW != sim.StartMapW || dto.MapH != sim.StartMapH || dto.Data != "" || dto.Version != "" {
		t.Errorf("nil-terrain response wrong: %+v", dto)
	}
}

func TestHandleAssets(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/assets")

	var assets []AssetDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &assets); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(assets) != 2 {
		t.Fatalf("len(assets) = %d, want 2", len(assets))
	}
	// Sorted by ID: asset-x < asset-y.
	if assets[0].ID != "asset-x" || assets[1].ID != "asset-y" {
		t.Fatalf("order = [%s %s], want [asset-x asset-y]", assets[0].ID, assets[1].ID)
	}
	tavern := assets[0]
	if tavern.Name != "Tavern" || tavern.Category != "structure" || tavern.DefaultState != "unlit" {
		t.Errorf("tavern scalars wrong: %+v", tavern)
	}
	if tavern.AnchorX != 1.5 || tavern.AnchorY != 2 || tavern.Layer != "objects" || tavern.ZIndex != 3 {
		t.Errorf("tavern anchor/layer/z wrong: %+v", tavern)
	}
	if tavern.Footprint != (FootprintDTO{Left: 1, Right: 1, Top: 0, Bottom: 2}) {
		t.Errorf("tavern footprint = %+v", tavern.Footprint)
	}
	if tavern.DoorOffsetX == nil || *tavern.DoorOffsetX != 1 || tavern.DoorOffsetY == nil || *tavern.DoorOffsetY != 2 {
		t.Errorf("tavern door offset wrong: %+v", tavern)
	}
	if tavern.Pack == nil || tavern.Pack.ID != "pack1" || tavern.Pack.Name != "Town" || tavern.Pack.URL == nil || *tavern.Pack.URL != "https://cdn.example/tavern.png" {
		t.Errorf("tavern pack wrong: %+v", tavern.Pack)
	}
	if len(tavern.States) != 2 {
		t.Fatalf("tavern states = %d, want 2", len(tavern.States))
	}
	lit := tavern.States[1]
	if lit.State != "lit" || lit.SrcX != 64 || lit.FrameCount != 2 || lit.FrameRate != 4 {
		t.Errorf("lit state wrong: %+v", lit)
	}
	if len(lit.Tags) != 1 || lit.Tags[0] != "night-active" {
		t.Errorf("lit tags = %v", lit.Tags)
	}
	if lit.Light == nil || lit.Light.Color != "#ffaa33" || lit.Light.Radius != 80 || lit.Light.PairOffsetX != 32 || lit.Light.FlickerPeriodMs != 600 {
		t.Errorf("lit light wrong: %+v", lit.Light)
	}
	if tavern.States[0].Light != nil {
		t.Errorf("unlit state should have no light, got %+v", tavern.States[0].Light)
	}
	if len(tavern.Slots) != 1 || tavern.Slots[0].SlotName != "sign" || tavern.Slots[0].OffsetX != 4 || tavern.Slots[0].OffsetY != -8 {
		t.Errorf("tavern slots wrong: %+v", tavern.Slots)
	}

	// Engine-only fields must NOT appear on the wire. Re-decode asset-y into a
	// permissive map and assert the dropped keys are absent.
	var raw []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	bush := raw[1]
	for _, k := range []string{"rotation_algo", "transition_spread_seconds", "occupied_min_count", "occupied_night_only", "is_obstacle"} {
		if _, present := bush[k]; present {
			t.Errorf("engine-only key %q leaked to the wire", k)
		}
	}
	// The client draws ducks below a bridge (LLM-1191), so is_passage is sent,
	// and only for a bridge.
	if bush["is_passage"] != true {
		t.Errorf("is_passage = %v on a passage, want true", bush["is_passage"])
	}
	if _, present := raw[0]["is_passage"]; present {
		t.Errorf("is_passage should be omitted for an asset that is not a passage")
	}
	// The editor puts a category under its group (LLM-1572); most have none.
	if raw[0]["category_group"] != "scenes" {
		t.Errorf("category_group = %v, want scenes", raw[0]["category_group"])
	}
	if _, present := bush["category_group"]; present {
		t.Errorf("category_group should be omitted for a category with no group")
	}
	// asset-y has no slots and no door offset → those keys are omitted entirely.
	if _, present := bush["slots"]; present {
		t.Errorf("empty slots should be omitted, got present")
	}
	if _, present := bush["door_offset_x"]; present {
		t.Errorf("nil door_offset_x should be omitted, got present")
	}
}

func TestHandleSprites(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/sprites")

	var sprites []SpriteDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &sprites); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(sprites) != 2 {
		t.Fatalf("len(sprites) = %d, want 2", len(sprites))
	}
	// Sorted by ID: sprite-1 < sprite-2.
	if sprites[0].ID != "sprite-1" || sprites[1].ID != "sprite-2" {
		t.Fatalf("order = [%s %s], want [sprite-1 sprite-2]", sprites[0].ID, sprites[1].ID)
	}
	woman := sprites[0]
	if woman.Name != "Woman A v00" || woman.Sheet != "npc/woman_A_v00.png" {
		t.Errorf("woman scalars wrong: %+v", woman)
	}
	if woman.FrameWidth != 64 || woman.FrameHeight != 64 {
		t.Errorf("woman frame dims = %dx%d, want 64x64", woman.FrameWidth, woman.FrameHeight)
	}
	if woman.Pack == nil || woman.Pack.ID != "tiny-swords" || woman.Pack.URL == nil || *woman.Pack.URL != "https://cdn.example/npc/woman_A.png" {
		t.Errorf("woman pack wrong: %+v", woman.Pack)
	}
	if len(woman.Animations) != 2 {
		t.Fatalf("woman animations = %d, want 2", len(woman.Animations))
	}
	walk := woman.Animations[1]
	if walk.Direction != "south" || walk.Animation != "walk" || walk.RowIndex != 1 || walk.FrameCount != 4 || walk.FrameRate != 8 {
		t.Errorf("walk animation wrong: %+v", walk)
	}

	// A sprite with no pack and no animations: pack omitted, animations is [].
	var raw []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw: %v", err)
	}
	oldMan := raw[1]
	if _, present := oldMan["pack"]; present {
		t.Errorf("nil pack should be omitted, got present")
	}
	anims, ok := oldMan["animations"].([]any)
	if !ok {
		t.Fatalf("animations not an array: %T", oldMan["animations"])
	}
	if len(anims) != 0 {
		t.Errorf("empty animations should serialize as [], got %v", anims)
	}
}

func TestHandleNPCBehaviors(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/npc-behaviors")

	var behaviors []NPCBehaviorDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &behaviors); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(behaviors) != 3 {
		t.Fatalf("len(behaviors) = %d, want 3", len(behaviors))
	}
	// Sorted by display name: Blacksmith < Business Owner < Tavern Keeper.
	wantSlugs := []string{"blacksmith", "businessowner", "tavernkeeper"}
	wantNames := []string{"Blacksmith", "Business Owner", "Tavern Keeper"}
	for i, b := range behaviors {
		if b.Slug != wantSlugs[i] || b.DisplayName != wantNames[i] {
			t.Errorf("behaviors[%d] = {%s, %q}, want {%s, %q}", i, b.Slug, b.DisplayName, wantSlugs[i], wantNames[i])
		}
	}
}

func TestHandleNPCBehaviors_Empty(t *testing.T) {
	// An empty catalog must serialize as [] (non-nil slice), not null — the
	// Godot client parses the body as a JSON Array and a null would break it.
	repo, _ := mem.NewRepository()
	w, err := sim.LoadWorld(context.Background(), repo)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	srv := NewServer(w, okAuth{})
	rec := get(t, srv, "/api/village/npc-behaviors")
	if got := rec.Body.String(); got != "[]\n" {
		t.Errorf("empty catalog body = %q, want \"[]\\n\"", got)
	}
}

func TestHandleObjectTags(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/village/object-tags")

	var tags []string
	if err := json.Unmarshal(rec.Body.Bytes(), &tags); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := []string{
		"business", "cider-mill", "farm", "lodging", "meeting-house", "mending", "noticeboard_content",
		"outhouse", "sawmill", "shop", "smithy", "summon_point", "tavern", "watch-hut", "well", "wholesaler",
	}
	if len(tags) != len(want) {
		t.Fatalf("object-tags = %v (len %d), want len %d", tags, len(tags), len(want))
	}
	for i, tag := range tags {
		if tag != want[i] {
			t.Errorf("object-tags[%d] = %q, want %q (full: %v)", i, tag, want[i], tags)
		}
	}
}

func TestHandleStateTags(t *testing.T) {
	srv := NewServer(seededWorld(t), okAuth{})
	rec := get(t, srv, "/api/assets/state-tags")

	var tags []string
	if err := json.Unmarshal(rec.Body.Bytes(), &tags); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := []string{
		"day-active", "lamplighter-target", "laundry", "night-active",
		"notice-board", "occupied", "rotatable", "unoccupied",
	}
	if len(tags) != len(want) {
		t.Fatalf("state-tags = %v (len %d), want len %d", tags, len(tags), len(want))
	}
	for i, tag := range tags {
		if tag != want[i] {
			t.Errorf("state-tags[%d] = %q, want %q (full: %v)", i, tag, want[i], tags)
		}
	}
}

func TestNewServer_NilWorldPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic on nil world")
		}
	}()
	NewServer(nil, okAuth{})
}

func TestNewServer_NilAuthPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic on nil authenticator")
		}
	}()
	NewServer(seededWorld(t), nil)
}

// TestObjectsFromSnapshot_AttachedTo: an overlay carries its parent on the
// object read (LLM-747), so a loading client draws it in the parent's slot as
// a live create does; a root placement omits it.
func TestObjectsFromSnapshot_AttachedTo(t *testing.T) {
	snap := &sim.Snapshot{VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
		"tavern": {ID: "tavern", AssetID: "house"},
		"debris": {ID: "debris", AssetID: "pile", AttachedTo: "tavern", Tags: []string{"debris"}},
	}}
	byID := map[string]ObjectDTO{}
	for _, o := range objectsFromSnapshot(snap, nil) {
		byID[o.ID] = o
	}
	if got := byID["debris"].AttachedTo; got != "tavern" {
		t.Errorf("overlay attached_to = %q, want tavern", got)
	}
	if got := byID["tavern"].AttachedTo; got != "" {
		t.Errorf("root attached_to = %q, want omitted", got)
	}
}

// A client that connects late draws a worn business worn; a sound one omits the key.
func TestObjectsFromSnapshot_Condition(t *testing.T) {
	stall := func(id sim.VillageObjectID, wear int) *sim.VillageObject {
		return &sim.VillageObject{ID: id, OwnerActorID: "keeper", Tags: []string{sim.TagBusiness}, Wear: wear}
	}
	snap := &sim.Snapshot{
		StallWearRepairThreshold:  180,
		StallWearDegradeThreshold: 270,
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"sound": stall("sound", 10), "worn": stall("worn", 200), "bad": stall("bad", 300),
		},
	}
	objects := objectsFromSnapshot(snap, nil)
	if len(objects) != 3 {
		t.Fatalf("%d objects, want the three stalls", len(objects))
	}
	for _, o := range objects {
		want, known := map[string]string{"sound": "", "worn": sim.BusinessWorn, "bad": sim.BusinessBadlyWorn}[o.ID]
		if !known {
			t.Fatalf("unexpected object %q", o.ID)
		}
		if o.Condition != want {
			t.Errorf("%s condition = %q, want %q", o.ID, o.Condition, want)
		}
		b, err := json.Marshal(o)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if has := strings.Contains(string(b), `"condition"`); has != (want != "") {
			t.Errorf("%s json carries condition = %v, want %v", o.ID, has, want != "")
		}
	}
}

// LLM-1224: a client that connects late draws a burning hearth's smoke: a lit
// hearth carries its burn-out time; a cold hearth and a non-hearth omit it.
func TestObjectsFromSnapshot_HearthLitUntil(t *testing.T) {
	now := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	snap := &sim.Snapshot{
		PublishedAt: now,
		VillageObjects: map[sim.VillageObjectID]*sim.VillageObject{
			"burning": {ID: "burning", Tags: []string{sim.TagHearth}, HearthLitUntil: now.Add(2 * time.Hour)},
			"out":     {ID: "out", Tags: []string{sim.TagHearth}, HearthLitUntil: now.Add(-time.Minute)},
			"cold":    {ID: "cold", Tags: []string{sim.TagHearth}},
			"lamp":    {ID: "lamp", HearthLitUntil: now.Add(time.Hour)},
		},
	}
	want := map[string]string{"burning": "2026-12-05T22:00:00Z", "out": "", "cold": "", "lamp": ""}
	for _, o := range objectsFromSnapshot(snap, nil) {
		if o.HearthLitUntil != want[o.ID] {
			t.Errorf("%s hearth_lit_until = %q, want %q", o.ID, o.HearthLitUntil, want[o.ID])
		}
		b, err := json.Marshal(o)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if has := strings.Contains(string(b), `"hearth_lit_until"`); has != (want[o.ID] != "") {
			t.Errorf("%s json carries hearth_lit_until = %v, want %v", o.ID, has, want[o.ID] != "")
		}
	}
}

// LLM-1224: a stoke sends the new burn-out time to every client.
func TestTranslateEvent_HearthChanged(t *testing.T) {
	at := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	frame, ok := TranslateEvent(&sim.HearthChanged{ObjectID: "tavern", LitUntil: at.Add(3 * time.Hour), At: at})
	if !ok || frame.Type != "object_hearth_changed" {
		t.Fatalf("frame = %+v (sent %v), want object_hearth_changed", frame, ok)
	}
	b, err := json.Marshal(frame.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := string(b); got != `{"id":"tavern","lit_until":"2026-12-05T23:00:00Z","at":"2026-12-05T20:00:00Z"}` {
		t.Errorf("payload = %s", got)
	}
	// A fire already out (an omen can gutter it at once) omits lit_until.
	frame, _ = TranslateEvent(&sim.HearthChanged{ObjectID: "tavern", LitUntil: at, At: at})
	if b, _ = json.Marshal(frame.Data); string(b) != `{"id":"tavern","at":"2026-12-05T20:00:00Z"}` {
		t.Errorf("out payload = %s", b)
	}
}

func TestTranslateEvent_BusinessConditionChanged(t *testing.T) {
	frame, ok := TranslateEvent(&sim.BusinessConditionChanged{ObjectID: "stall", Condition: sim.BusinessWorn})
	if !ok || frame.Type != "object_condition_changed" {
		t.Fatalf("frame = %+v (sent %v), want object_condition_changed", frame, ok)
	}
	b, err := json.Marshal(frame.Data)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := string(b); got != `{"id":"stall","condition":"worn"}` {
		t.Errorf("payload = %s", got)
	}
	// Mended: the empty condition is sent, not omitted, or the client keeps the old look.
	frame, _ = TranslateEvent(&sim.BusinessConditionChanged{ObjectID: "stall"})
	if b, _ = json.Marshal(frame.Data); string(b) != `{"id":"stall","condition":""}` {
		t.Errorf("mended payload = %s", b)
	}
}

// The world read carries the night tint (LLM-842) under the key the client's
// apply_night_color reads; a snapshot without settings omits it.
func TestWorldStateFromSnapshot_NightColor(t *testing.T) {
	raw, err := json.Marshal(worldStateFromSnapshot(&sim.Snapshot{NightColor: "#101820"}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"night_color":"#101820"`) {
		t.Errorf("world wire lacks night_color: %s", raw)
	}
	bare, err := json.Marshal(worldStateFromSnapshot(&sim.Snapshot{}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(bare), "night_color") {
		t.Errorf("snapshot without settings carries night_color: %s", bare)
	}
}

// The world read carries the village date and season (LLM-840) from the
// snapshot's local date, in the year the village believes it is; a snapshot
// with no village clock omits both.
func TestWorldStateFromSnapshot_VillageDateAndSeason(t *testing.T) {
	ends := time.Date(2026, 12, 2, 5, 0, 0, 0, time.UTC)
	dto := worldStateFromSnapshot(&sim.Snapshot{LocalDateUTC: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), LocalDateEndsAt: ends})
	if dto.VillageDate != "1692-12-01" {
		t.Errorf("village_date = %q, want 1692-12-01", dto.VillageDate)
	}
	if dto.Season != "winter" {
		t.Errorf("season = %q, want winter", dto.Season)
	}
	if dto.VillageDateEndsAt == nil || !dto.VillageDateEndsAt.Equal(ends) {
		t.Errorf("village_date_ends_at = %v, want %s", dto.VillageDateEndsAt, ends)
	}

	if dto.VillageMonthOverridden {
		t.Errorf("village_month_overridden = true with no override")
	}

	bare := worldStateFromSnapshot(&sim.Snapshot{})
	if bare.VillageDate != "" || bare.Season != "" || bare.VillageDateEndsAt != nil {
		t.Errorf("no-clock snapshot: village_date = %q, season = %q, want both omitted", bare.VillageDate, bare.Season)
	}
	raw, err := json.Marshal(bare)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "village_date") || strings.Contains(string(raw), "season") {
		t.Errorf("no-clock snapshot wire carries the date keys: %s", raw)
	}
}

// Under the operator month override (LLM-889) the world read's date and season
// carry the override month, the day cut to fit it, and the flag marks it; off,
// the flag is left off the wire.
func TestWorldStateFromSnapshot_MonthOverride(t *testing.T) {
	dto := worldStateFromSnapshot(&sim.Snapshot{
		LocalDateUTC:         time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC),
		VillageMonthOverride: 2,
	})
	if dto.VillageDate != "1692-02-29" {
		t.Errorf("village_date = %q, want 1692-02-29", dto.VillageDate)
	}
	if dto.Season != "winter" {
		t.Errorf("season = %q, want winter", dto.Season)
	}
	if !dto.VillageMonthOverridden {
		t.Errorf("village_month_overridden = false, want true")
	}
	raw, err := json.Marshal(dto)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"village_month_overridden":true`) {
		t.Errorf("wire is missing village_month_overridden: %s", raw)
	}

	off := worldStateFromSnapshot(&sim.Snapshot{LocalDateUTC: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)})
	raw, err = json.Marshal(off)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "village_month_overridden") {
		t.Errorf("override off, wire still carries the flag: %s", raw)
	}
}

// TestWorldStateFromSnapshot_VillageUTCOffset (LLM-854): the offset rides the
// world read as published — EDT, EST, and a real 0 all serialize — and a
// snapshot with no village clock omits the key.
func TestWorldStateFromSnapshot_VillageUTCOffset(t *testing.T) {
	for _, off := range []int{-14400, -18000, 0} {
		o := off
		dto := worldStateFromSnapshot(&sim.Snapshot{VillageUTCOffsetSeconds: &o})
		if dto.VillageUTCOffsetSeconds == nil || *dto.VillageUTCOffsetSeconds != off {
			t.Errorf("offset %d: dto = %v", off, dto.VillageUTCOffsetSeconds)
		}
		raw, err := json.Marshal(dto)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if want := fmt.Sprintf(`"village_utc_offset_seconds":%d`, off); !strings.Contains(string(raw), want) {
			t.Errorf("offset %d: wire %s lacks %s", off, raw, want)
		}
	}
	raw, err := json.Marshal(worldStateFromSnapshot(&sim.Snapshot{}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "village_utc_offset") {
		t.Errorf("no-clock snapshot wire carries the offset keys: %s", raw)
	}

	// The change instant rides only on a day the offset changes.
	until := time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC)
	dto := worldStateFromSnapshot(&sim.Snapshot{VillageUTCOffsetUntil: until})
	if dto.VillageUTCOffsetUntil == nil || !dto.VillageUTCOffsetUntil.Equal(until) {
		t.Errorf("village_utc_offset_until = %v, want %s", dto.VillageUTCOffsetUntil, until)
	}
}
