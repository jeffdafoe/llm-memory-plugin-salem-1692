package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// pc_me.go — the PC bootstrap read. The v2 Godot client polls
// POST /api/village/pc/me to enter the village: the response tells it whether
// the caller's PC exists, where it is, what it's carrying, who it's talking to,
// and what's been said nearby. Until this route the v2 engine served no pc/me,
// so a human player could never bootstrap into v2 — this closes the keystone
// PC-surface parity gap.
//
// The response is built as a pure read over s.world.Published() (snapshot
// aggregate + DTO mapper, like agentsFromSnapshot) — no world mutation. The PC's
// presence heartbeat used to hang off this poll (StampPCSeen, ZBBS-WORK-326), but
// LLM-342 moved presence onto the WS connection: the render-loop-driven poll died
// whenever the tab was hidden, erasing a player who was still there. Presence now
// derives from the live socket (RunPCPresenceHeartbeat) plus deliberate PC actions
// (TouchPCInput), so this read no longer stamps anything. The v1 handler
// (engine/pc_handlers.go handlePCMe) queried the live DB directly. Three pieces
// of v1's response are
// re-expressed in the v2-native shape rather than ported literally:
//
//   - Audience structure scope uses sim.ResolveLoiteringObject (the exported
//     v1 resolveLoiteringStructure port) instead of a hand-rolled loiter scan.
//   - Audience room scope (v1 actorPrivateRoomScope) resolves the PC's
//     InsideRoomID against its structure's Rooms on the snapshot — a private/
//     staff room scopes speech; common/outdoor/stale resolves to public.
//   - Recent-speech backload is huddle-scoped. v2's ActionLog is keyed by
//     HuddleID (it carries no structure/room coords and stores raw, un-rendered
//     Text), so this handler filters by the PC's current huddle and renders the
//     prose itself from ActionType + the speaker's DisplayName.
//
// POST (not GET) matches the v1 verb and the client (main.gd METHOD_POST). The
// body is ignored — there are no request parameters; the caller is identified
// by the authenticated session.

// pcRecentSpeechLimit / pcRecentSpeechCutoff bound the talk-panel backload: at
// most N entries within the last cutoff window, so a quiet huddle doesn't dredge
// up day-old chatter and an active one only surfaces the recent thread. Mirrors
// the v1 constants.
const (
	pcRecentSpeechLimit  = 20
	pcRecentSpeechCutoff = 24 * time.Hour
	// pcOutdoorRosterTiles is the Chebyshev radius for the outdoor proximity
	// roster (no huddle, outdoors). Matches v1's GREATEST(ABS dx, ABS dy) <= 6
	// and the client's outdoor npc_spoke distance filter so the launcher chip
	// strip and the speech audience agree on "near."
	pcOutdoorRosterTiles = 6
)

// pcMeResponse is the PC bootstrap payload. Field names + json tags mirror the
// v1 pcMeResponse so the existing Godot client (main.gd / talk_panel.gd /
// inventory_panel.gd) consumes it unchanged. x/y are TILE coordinates (the v2
// wire contract — same as AgentDTO; the client converts to world pixels via
// VillageApi.tile_to_world), NOT v1's pixel floats.
type pcMeResponse struct {
	LoginUsername string `json:"login_username"`
	// CanEdit gates the client's operator tools (the Village tab, the alarms). It
	// mirrors the operator capability (plugins/administer) — the same gate
	// requireOperator uses for the umbilical. The Godot client reads this on
	// token-verify (auth.gd); it is identity-level, so it's set whether or not
	// the caller has a PC yet.
	CanEdit bool `json:"can_edit"`
	// Admin: the caller is an admin of this village, whom requireAdmin lets change it
	// (LLM-1618). The client shows the editor and the config to him too: the owner of a
	// village need not be an operator.
	Admin bool `json:"admin"`
	// TestGames are the games in test that this player may open, for which the client shows a
	// way in (LLM-1699). By the login name, with or without a PC, and left out when there is none.
	TestGames []string `json:"test_games,omitempty"`
	// TrayInStore: the game called tray lies on the table in the store room (LLM-1702), and is
	// no longer opened from the menu.
	TrayInStore bool `json:"tray_in_store,omitempty"`
	Exists      bool `json:"exists"`
	// ActorID is the PC's actor id, surfaced so the client can recognize its
	// own PC in WS broadcasts (npc_arrived etc., which carry actor id, not
	// login). Empty when the PC hasn't been created yet.
	ActorID           string  `json:"actor_id,omitempty"`
	CharacterName     string  `json:"character_name,omitempty"`
	X                 int     `json:"x"`
	Y                 int     `json:"y"`
	InsideStructureID *string `json:"inside_structure_id,omitempty"`
	// AudienceStructureID scopes the talk panel. Indoors it equals
	// InsideStructureID; loitering at a booth/doorway it's the nearest named
	// object's loiter pin within AudienceScopeTiles while InsideStructureID
	// stays nil. Absent when in transit / open road.
	AudienceStructureID *string `json:"audience_structure_id,omitempty"`
	// AudienceRoomID pairs with AudienceStructureID to scope the talk panel to
	// one subspace: set to the PC's room id only when in a private/staff room,
	// nil for common-room or outdoor PCs (public scope).
	AudienceRoomID  *string          `json:"audience_room_id,omitempty"`
	StructureName   string           `json:"structure_name,omitempty"`
	HomeStructureID *string          `json:"home_structure_id,omitempty"`
	HomeName        string           `json:"home_name,omitempty"`
	CurrentHuddleID *string          `json:"current_huddle_id,omitempty"`
	HuddleMembers   []pcHuddleMember `json:"huddle_members"`
	// DormantMembers lists co-present actors that are asleep (ZBBS-WORK-427) —
	// the talk panel renders them as passive "(asleep)" chips so an indoor
	// sleeper, whose map sprite is hidden behind the structure, is still legible.
	// SEPARATE from HuddleMembers on purpose: a sleeper is out of the audience
	// (scope 1), so it must never enter the talk/pay target roster.
	DormantMembers []pcHuddleMember   `json:"dormant_members,omitempty"`
	RecentSpeech   []pcRecentSpeech   `json:"recent_speech,omitempty"`
	Coins          int                `json:"coins"`
	Inventory      []pcInventoryEntry `json:"inventory"`
	// Needs is the PC's current need snapshot (keys hunger/thirst/tiredness).
	// Always a non-nil map so it serializes as {} (not null) for a PC with no
	// need rows yet.
	Needs map[string]int `json:"needs"`
	// NeedThresholds is the engine's per-need red-line so the HUD colors with
	// the same boundaries the engine uses. Omitted when unset (client falls
	// back to its own defaults).
	NeedThresholds map[string]int `json:"need_thresholds,omitempty"`
	// DwellingAttributes lists the needs the PC is actively recovering via a
	// non-stale dwell credit right now, so the HUD pulse engages immediately on
	// bootstrap rather than waiting for client-side decrease detection.
	DwellingAttributes []string `json:"dwelling_attributes,omitempty"`

	// SleepingUntil is when the PC wakes at the latest (pc_sleep_started's
	// wake_at, RFC3339), so a client that connects during the sleep shows it.
	// Omitted when awake.
	SleepingUntil string `json:"sleeping_until,omitempty"`
	// SpriteID is nil until the player picks one — the client uses the nil
	// state to open the sprite picker on first login. Sprite inlines the
	// resolved catalog row (same shape as AgentDTO.Sprite) so a fresh client
	// can render the PC without a follow-up catalog fetch.
	SpriteID *string         `json:"sprite_id,omitempty"`
	Sprite   *AgentSpriteDTO `json:"sprite,omitempty"`
	// Lodging is the PC's active lodging when it holds a room (LLM-38) — so the
	// client can show a "lodged here" indicator and the Pay modal can explain an
	// empty quote list ("you already have a room…") instead of dead-ending.
	// Absent (omitempty) when the PC holds no active ledger grant.
	Lodging *pcLodgingDTO `json:"lodging,omitempty"`
	// Camp is the PC's pitched camp (LLM-798) — the pack's "Tent — pitched by
	// the Inn" row with its Strike button. Absent when the tent is in the pack.
	Camp *pcCampDTO `json:"camp,omitempty"`
	// Story is the player's story (LLM-892): Standing, rank, the open beat and
	// the popups not yet closed. Same shape as the story_changed frame. Absent
	// when the player has no story rows.
	Story *storyWireDTO `json:"story,omitempty"`
	// Attention is the list "For your attention" (LLM-1642), as in the attention_changed
	// frame. Absent without a character.
	Attention *attentionWireDTO `json:"attention,omitempty"`
	// VacantRooms names the bedrooms nobody has taken at the building the PC
	// is in, when it has an upstairs hall the client draws (LLM-801) — those
	// doors stand open. Absent anywhere else (and when every room is let).
	VacantRooms []string `json:"vacant_rooms,omitempty"`
	// MyRoom names the bedroom the PC holds at the building it is in, scoped
	// like VacantRooms — the door the client marks with an arrow in the
	// upstairs hall (LLM-847). Absent without a room there.
	MyRoom string `json:"my_room,omitempty"`
	// Away says that he is in another village (LLM-1552). Exists is false then, and he has a
	// character all the same: the client must not make him a new one. Guest is for a player
	// from another village, and JourneyEnd says how his last journey ended.
	Away       *pcAwayDTO     `json:"away,omitempty"`
	Guest      *pcGuestDTO    `json:"guest,omitempty"`
	JourneyEnd *journeyEndDTO `json:"journey_end,omitempty"`
}

// pcCampDTO is a PC's pitched camp (LLM-798). Place is where it stands, for
// the pack row ("by the Inn"; "" when there is no building to name it by).
// FireID is the fire ring, absent while the camp is still going up.
type pcCampDTO struct {
	TentID string `json:"tent_id"`
	FireID string `json:"fire_id,omitempty"`
	Place  string `json:"place,omitempty"`
}

// pcCampSurface returns the PC's pitched camp, or nil when it has none.
func pcCampSurface(snap *sim.Snapshot, pcID sim.ActorID) *pcCampDTO {
	camp := sim.FindCamp(snap.VillageObjects, pcID)
	if camp == nil {
		return nil
	}
	out := &pcCampDTO{
		TentID: string(camp.Tent.ID),
		Place:  sim.CampPlaceLabel(snap.VillageObjects, snap.Structures, camp.Tent),
	}
	if camp.Fire != nil {
		out.FireID = string(camp.Fire.ID)
	}
	return out
}

// pcLodgingDTO is the PC's active-lodging surface (LLM-38).
type pcLodgingDTO struct {
	// InnName is the display name of the structure the held room is in.
	InnName string `json:"inn_name"`
	// KeeperName is the display name of the inn's keeper, when one works there —
	// so the client can tell whether the PC's own innkeeper is the co-present
	// pay recipient and scope the held-room empty-state to that case. Empty when
	// the inn has no resolvable keeper.
	KeeperName string `json:"keeper_name,omitempty"`
	// UntilLabel says how long the stay is paid, after the word "paid": "for 2
	// more nights", or "until 11am today" on the morning it ends. Computed here so
	// the client needs no timezone math.
	UntilLabel string `json:"until_label"`
	// ExpiresAt is the held grant's expiry instant, surfaced raw (RFC3339) for
	// any future precise client use; the human-facing string is UntilLabel.
	ExpiresAt time.Time `json:"expires_at"`
}

// pcInventoryEntry is one stack of items the PC carries, enriched from the
// item-kind catalog so the UI renders "Bread" not "bread" and the pay modal
// can read capabilities without a second fetch.
type pcInventoryEntry struct {
	ItemKind     string `json:"item_kind"`
	DisplayLabel string `json:"display_label"`
	Quantity     int    `json:"quantity"`
	// Tradeable is how many of them the PC can pay with now (sim.TradeableUnits,
	// LLM-1445): 0 for a good that is never payment, and less than Quantity when
	// some are spoken for. pc/pay refuses more.
	Tradeable    int      `json:"tradeable"`
	Category     string   `json:"category,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	// Actions are the Your Pack buttons for this row (LLM-800): sim.ItemActions.
	// Always present, [] when the good has none.
	Actions []string `json:"actions"`
	// Pitched marks the row for the PC's pitched tent (LLM-798): out of the pack
	// (Quantity 0), shown without a count, its action Strike.
	Pitched bool `json:"pitched,omitempty"`
	// Uncounted marks a row that is not a counted good, such as the pitched tent or an
	// admin's map: the pack shows it with Quantity 0, and without a count.
	Uncounted bool `json:"uncounted,omitempty"`
	// CandleLeftMinutes is the part-burned candle kept by Put out (LLM-846), on
	// the lantern's row only, rounded up so any stub shows; omitted when none.
	CandleLeftMinutes int `json:"candle_left_minutes,omitempty"`
	// Description is the good's catalog prose (item_kind.description), shown
	// when the player taps the row (LLM-894); omitted when the good has none.
	Description string `json:"description,omitempty"`
}

// pcHuddleMember is one co-present actor in the PC's conversational scope.
// Kind is "npc" or "pc"; TargetAgent carries the NPC's backing VA slug (the
// chat_send recipient) and is absent for PCs / VA-less actors.
type pcHuddleMember struct {
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	Role        *string `json:"role,omitempty"`
	TargetAgent *string `json:"target_agent,omitempty"`
	// Status marks a non-addressable rest state for the chip suffix — "asleep"
	// for a co-present sleeper carried in DormantMembers. Empty for ordinary
	// (addressable) HuddleMembers; the client renders the "(asleep)" suffix off it.
	Status string `json:"status,omitempty"`
}

// pcRecentSpeech is one historical entry backloaded into the talk panel. Kind
// drives client rendering: "speech_npc"/"speech_player" render as quoted,
// color-coded dialogue; every other kind ("act") renders as italic narration
// with the actor's name already embedded in Text.
type pcRecentSpeech struct {
	SpeakerName string    `json:"speaker_name"`
	Text        string    `json:"text"`
	Kind        string    `json:"kind"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// handlePCMe serves the PC bootstrap read for the caller's own PC, resolved
// from the authenticated session against the published snapshot. requireAuth
// has already populated the session AuthUser. A caller with no PC gets
// exists=false at 200 (the client branches on it to open creation/sprite flow).
func (s *Server) handlePCMe(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		// requireAuth always populates this; guard rather than nil-deref.
		writeAuthError(w, "invalid")
		return
	}

	snap := s.world.Published()
	resp := pcMeResponse{
		LoginUsername: user.Username,
		CanEdit:       hasPermission(user, permResourcePlugins, permActionAdminister),
		Admin:         publishedAdmin(snap, user.Username),
		TestGames:     sim.TestGamesOf(snap.TestGames, user.Username),
		TrayInStore:   snap.StoreGuestHasCome(),
		HuddleMembers: []pcHuddleMember{},
		Inventory:     []pcInventoryEntry{},
		Needs:         map[string]int{},
	}

	pcID, pc, ok := findPCSnapshotByLogin(snap, user.Username)
	s.journeyOf(&resp, snap, user.Username, pcID)
	if !ok {
		// No PC for this session yet — exists=false, 200. Empty huddle/
		// inventory/needs already set above so the shape is stable.
		resp.Exists = false
		writeJSON(w, resp)
		return
	}

	// No presence stamp here (LLM-342): presence derives from the live WS
	// (RunPCPresenceHeartbeat) plus deliberate PC actions (TouchPCInput), not this
	// poll — the poll rode the render loop and vanished with a hidden tab. This
	// handler is now a pure read.
	resp.Exists = true
	resp.ActorID = string(pcID)
	resp.CharacterName = pc.DisplayName
	resp.X, resp.Y = pc.Pos.X, pc.Pos.Y
	if pc.Guest != nil {
		resp.Guest = s.guestDTO(pc.Guest)
		if fog, called := snap.GuestFogs[pcID]; called {
			called := fogDTO(fog)
			resp.Guest.Called = &called
		}
	}
	resp.Coins = pc.Coins

	if pc.InsideStructureID != "" {
		id := string(pc.InsideStructureID)
		resp.InsideStructureID = &id
		resp.StructureName = objectDisplayName(snap, pc.InsideStructureID)
	}
	if pc.HomeStructureID != "" {
		id := string(pc.HomeStructureID)
		resp.HomeStructureID = &id
		resp.HomeName = objectDisplayName(snap, pc.HomeStructureID)
	}
	if pc.CurrentHuddleID != "" {
		id := string(pc.CurrentHuddleID)
		resp.CurrentHuddleID = &id
	}

	// Resolve the conversational scope once and feed BOTH the talk-panel scope
	// field and the roster (ZBBS-HOME-378): a customer at an owner-only stall's
	// loiter point is scoped to that stall, so the roster must list the owner
	// working inside it — not fall through to the players-only outdoor roster.
	audienceStructureID, hasAudience := pcAudienceStructure(snap, pc, snap.Assets)
	if hasAudience {
		resp.AudienceStructureID = &audienceStructureID
	}
	if room, ok := pcAudienceRoom(snap, pc); ok {
		resp.AudienceRoomID = &room
	}

	resp.HuddleMembers = pcHuddleRoster(snap, pc, pcID, audienceStructureID, snap.PublishedAt, snap.PCPresenceStaleAfter)
	resp.DormantMembers = pcDormantRoster(snap, pc, pcID, audienceStructureID)
	resp.RecentSpeech = pcRecentSpeechBackload(snap, pc, audienceStructureID)
	tradeable := sim.TradeableUnits(snap.ItemKinds, snap.Recipes, sim.SnapshotBarterHolder(snap, pcID, pc))
	resp.Inventory = pcPackEntries(pc.PackState(), adminsMapOf(pc.IsAdmin, pc.Guest != nil, snap.VillageName), tradeable, snap.ItemKinds, snap.VillageObjects, snap.Structures, pcID, time.Now().UTC())

	for k, v := range pc.Needs {
		resp.Needs[string(k)] = v
	}
	if len(snap.NeedThresholds) > 0 {
		th := make(map[string]int, len(snap.NeedThresholds))
		for k, v := range snap.NeedThresholds {
			th[string(k)] = v
		}
		resp.NeedThresholds = th
	}
	resp.DwellingAttributes = pcDwellingAttributes(pc, snap.PublishedAt)
	if !pc.SleepingUntil.IsZero() {
		resp.SleepingUntil = pc.SleepingUntil.UTC().Format(time.RFC3339)
	}

	if pc.SpriteID != "" {
		id := string(pc.SpriteID)
		resp.SpriteID = &id
		resp.Sprite = resolveAgentSprite(pc.SpriteID, snap.Sprites)
	}

	resp.Lodging = pcLodgingSurface(snap, pc)
	resp.Camp = pcCampSurface(snap, pcID)
	if view, ok := snap.StoryViews[pcID]; ok {
		resp.Story = storyWire(view)
	}
	resp.Attention = attentionOf(snap, pcID, pc)
	if pc.InsideStructureID != "" && roomlayout.ForRoom(string(pc.InsideStructureID), sim.HallRoomName) != nil {
		resp.VacantRooms = sim.VacantRooms(snap, pc.InsideStructureID)
		resp.MyRoom = sim.HeldRoomName(snap, pc, pc.InsideStructureID)
	}

	writeJSON(w, resp)
}

// pcLodgingSurface returns the PC's active-lodging surface, or nil when the PC
// holds no active ledger grant. Selects the soonest-expiring grant (the stay
// the PC would renew first), resolves the inn via the room's structure, and
// voices the remaining time as a duration phrase. Mirrors the perception
// buildLodgingView grant selection on the httpapi side. LLM-38.
func pcLodgingSurface(snap *sim.Snapshot, pc *sim.ActorSnapshot) *pcLodgingDTO {
	if snap == nil || pc == nil {
		return nil
	}
	now := snap.PublishedAt
	var best *sim.RoomAccess
	for _, ra := range pc.RoomAccess {
		if !sim.IsActiveLedgerGrant(ra, now) {
			continue
		}
		if best == nil || ra.ExpiresAt.Before(*best.ExpiresAt) {
			best = ra
		}
	}
	if best == nil {
		return nil
	}
	innName := "the inn"
	keeperName := ""
	if sid, ok := structureIDForRoom(snap, best.RoomID); ok {
		if name := objectDisplayName(snap, sid); name != "" {
			innName = name
		}
		keeperName = lodgingKeeperName(snap, sid)
	}
	return &pcLodgingDTO{
		InnName:    innName,
		KeeperName: keeperName,
		UntilLabel: pcLodgingUntilLabel(*best.ExpiresAt, now, snap.VillageLocation),
		ExpiresAt:  *best.ExpiresAt,
	}
}

// lodgingKeeperName returns the display name of the actor working at
// structureID (its keeper), or "" when none. Deterministic smallest-id tiebreak
// for the rare multi-worker case, mirroring sim.keeperForStructure on the
// snapshot.
func lodgingKeeperName(snap *sim.Snapshot, structureID sim.StructureID) string {
	var bestID sim.ActorID
	var best *sim.ActorSnapshot
	for id, a := range snap.Actors {
		if a == nil || a.WorkStructureID != structureID {
			continue
		}
		if best == nil || id < bestID {
			bestID = id
			best = a
		}
	}
	if best == nil {
		return ""
	}
	return best.DisplayName
}

// structureIDForRoom finds the structure that declares roomID. RoomID is a
// globally unique per-instance id, so the first match is authoritative;
// ok=false when no structure declares it.
func structureIDForRoom(snap *sim.Snapshot, roomID sim.RoomID) (sim.StructureID, bool) {
	for id, s := range snap.Structures {
		if s == nil {
			continue
		}
		for _, r := range s.Rooms {
			if r != nil && r.ID == roomID {
				return id, true
			}
		}
	}
	return "", false
}

// pcLodgingUntilLabel says how long a stay is still paid (see UntilLabel). It
// counts the nights by the village's calendar. The hours left would not do: a stay
// ends at the check-out hour, so at 7 in the evening three nights are 2 days and 16
// hours. loc is nil on a hand-built snapshot only.
func pcLodgingUntilLabel(expires, now time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	expires, now = expires.In(loc), now.In(loc)
	switch nights := calendarDays(now, expires); {
	case nights > 1:
		return fmt.Sprintf("for %d more nights", nights)
	case nights == 1:
		return "for 1 more night"
	default:
		// time.Format takes a sample of the wanted text, not a pattern: "3pm" gives "11am".
		return "until " + expires.Format("3pm") + " today"
	}
}

// calendarDays is how many dates to is after from, each read in its own zone. The
// dates are compared in UTC, where every day has 24 hours; a village day has 23 or 25
// when the clocks change.
func calendarDays(from, to time.Time) int {
	date := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return int(date(to).Sub(date(from)) / (24 * time.Hour))
}

// findPCSnapshotByLogin returns the PC actor (id + snapshot) whose LoginUsername
// matches loginUsername. Snapshot analog of write_handlers.go findPCByLogin —
// login_username is unique by construction (it mirrors the llm-memory-api
// account), so the first match is authoritative. ok=false when no PC matches.
func findPCSnapshotByLogin(snap *sim.Snapshot, loginUsername string) (sim.ActorID, *sim.ActorSnapshot, bool) {
	for id, a := range snap.Actors {
		if a == nil {
			continue
		}
		if a.Kind == sim.KindPC && a.LoginUsername == loginUsername {
			return id, a, true
		}
	}
	return "", nil, false
}

// objectDisplayName returns the display name of a placed village object (a
// building is a village object under the shared-identity bridge), or "" when
// the id doesn't resolve. Used for structure_name / home_name.
func objectDisplayName(snap *sim.Snapshot, id sim.StructureID) string {
	if o := snap.VillageObjects[sim.VillageObjectID(id)]; o != nil {
		return o.DisplayName
	}
	return ""
}

// pcAudienceStructure resolves the PC's conversational structure scope. Indoors
// it's the literal InsideStructureID; outdoors it's the nearest named object
// whose loiter pin is within AudienceScopeTiles of the PC's tile (the v1
// "loitering at a booth" 64px ring). ok=false when in transit (nothing in
// range and not inside) → the talk panel shows no room scope.
//
// LLM-359: the loiter-pin (cross-threshold) branch is gated by
// sim.LoiterScopeConversableInSnapshot, mirroring the engine's
// conversationalScopeStructure so the WRITE (huddle) and READ (talk roster) paths
// stay in lockstep. A bare prop (a well) keeps its loiter scope; a STRUCTURE must
// be OPEN — a SHUT shop's wall blocks the PC from the occupants inside, so a PC in
// the street at a closed shop's door gets no cross-threshold scope.
func pcAudienceStructure(snap *sim.Snapshot, pc *sim.ActorSnapshot, assets map[sim.AssetID]*sim.Asset) (string, bool) {
	if pc.InsideStructureID != "" {
		return string(pc.InsideStructureID), true
	}
	if id, ok := sim.ResolveLoiteringObject(snap.VillageObjects, assets, pc.Pos, sim.AudienceScopeTiles); ok &&
		sim.LoiterScopeConversableInSnapshot(snap, assets, sim.StructureID(id)) {
		return string(id), true
	}
	return "", false
}

// pcAudienceRoom is the v2 snapshot port of v1 actorPrivateRoomScope: the PC's
// room id is the audience room ONLY when the PC is in a private/staff room that
// belongs to its current structure. Looking the room up in that structure's
// Rooms gives v1's structure-bound JOIN for free — a stale InsideRoomID that
// doesn't belong to the current structure simply isn't found and resolves to
// public scope (ok=false). Common rooms and outdoors are public too. Failing
// closed to public is the safe direction: over-scoped speech (heard a little
// more broadly) beats speech that vanishes for the right audience.
func pcAudienceRoom(snap *sim.Snapshot, pc *sim.ActorSnapshot) (string, bool) {
	if pc.InsideRoomID == 0 {
		return "", false
	}
	st := snap.Structures[pc.InsideStructureID]
	if st == nil {
		return "", false
	}
	for _, rm := range st.Rooms {
		if rm == nil || rm.ID != pc.InsideRoomID {
			continue
		}
		// Whitelist the scoped kinds explicitly (sim.RoomKindScoped: private,
		// staff, the upstairs hall) — an unrecognized kind (corrupt data)
		// under-scopes to public rather than inventing a private bucket nobody
		// can match. Mirrors v1's switch.
		if sim.RoomKindScoped(rm.Kind) {
			return strconv.FormatInt(int64(pc.InsideRoomID), 10), true
		}
		return "", false
	}
	return "", false
}

// pcHuddleRoster lists the actors conversationally co-present with the PC,
// excluding the PC itself. When the PC is in a huddle, that's the huddle's
// members (the huddle IS the conversational pocket — membership is canonical on
// Huddle.Members). With no huddle and standing INSIDE a structure, it's that
// structure's conversational occupants. Outdoors with no huddle it's the nearby
// PCs within pcOutdoorRosterTiles — PLUS (ZBBS-HOME-378) the conversational
// occupants of an owner-only stall the PC is loitering at, so a customer outside
// a market stall sees the owner working within while still seeing nearby players.
// Sorted by name for a deterministic, stable response.
func pcHuddleRoster(snap *sim.Snapshot, pc *sim.ActorSnapshot, selfID sim.ActorID, audienceStructureID string, now time.Time, staleAfter time.Duration) []pcHuddleMember {
	out := []pcHuddleMember{}

	switch {
	case pc.CurrentHuddleID != "":
		hud := snap.Huddles[pc.CurrentHuddleID]
		if hud != nil {
			for mid := range hud.Members {
				if mid == selfID {
					continue
				}
				if m := snap.Actors[mid]; m != nil {
					out = append(out, pcHuddleMemberOf(m))
				}
			}
		}
	case pc.InsideStructureID != "":
		// Indoor roster: the conversational occupants of the structure the PC
		// stands in. Without this a PC standing in (say) the Tavern with NPCs
		// gets an empty roster, so the talk-panel launcher stays hidden
		// (talk_panel.gd gates it on huddle_members) and the player can never
		// speak — yet HOME-358's EnsureColocatedHuddle forms the real huddle only
		// ON the PC's first speak (the HOME-371 chicken-and-egg).
		out = append(out, structureConversationalOccupants(snap, string(pc.InsideStructureID), selfID, now, staleAfter)...)
	default:
		// Outdoor roster: nearby PCs, no last-seen filter (a logged-out PC
		// phantoms in until presence-staleness is its own feature — v1 accepts
		// the same).
		for id, a := range snap.Actors {
			if a == nil || id == selfID {
				continue
			}
			if a.LoginUsername == "" || a.InsideStructureID != "" {
				continue
			}
			if pc.Pos.Chebyshev(a.Pos) > pcOutdoorRosterTiles {
				continue
			}
			out = append(out, pcHuddleMember{Kind: "pc", Name: a.DisplayName})
		}
		// ZBBS-HOME-378: a customer loitering at an owner-only stall's loiter
		// point ALSO sees the owner working inside it. audienceStructureID is the
		// loiter-resolved stall (pcAudienceStructure); add its conversational
		// occupants — the read-path mirror of conversationalScopeStructure, whose
		// speak path forms the customer↔owner huddle on first address. A loitered
		// object with no occupants (a well, a sign) adds nothing, leaving the
		// nearby-PC roster intact. (Inside-occupants and outdoor PCs are disjoint
		// — InsideStructureID is set for one and empty for the other — so no dup.)
		if audienceStructureID != "" {
			out = append(out, structureConversationalOccupants(snap, audienceStructureID, selfID, now, staleAfter)...)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// pcDormantRoster returns the co-present actors in the PC's conversational scope
// that are ASLEEP — surfaced to the talk panel as passive "(asleep)" chips
// (ZBBS-WORK-427) so an indoor sleeper, whose map sprite is hidden behind the
// structure, is still legible. Deliberately distinct from pcHuddleRoster: a
// sleeper is out of the audience (scope 1) and feeds neither the talk nor the pay
// target list, so it must NOT appear in HuddleMembers. Sleeping is an indoor
// state (StateSleeping is bedded-down indoors; outdoors the dormant state is
// StateResting, which stays an addressable, map-visible member), so only the
// structure-scoped cases can hold one: the PC's own structure and a loitered
// owner-only stall (audienceStructureID, deduped against InsideStructureID).
func pcDormantRoster(snap *sim.Snapshot, pc *sim.ActorSnapshot, selfID sim.ActorID, audienceStructureID string) []pcHuddleMember {
	out := []pcHuddleMember{}
	if pc.InsideStructureID != "" {
		out = append(out, structureSleepingOccupants(snap, string(pc.InsideStructureID), selfID)...)
	}
	if audienceStructureID != "" && audienceStructureID != string(pc.InsideStructureID) {
		out = append(out, structureSleepingOccupants(snap, audienceStructureID, selfID)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// structureSleepingOccupants returns the actors asleep inside structureID
// (excluding selfID) as roster members tagged Status "asleep" — the sleeping
// counterpart of structureConversationalOccupants: same structure-membership
// scoping, opposite state selection. A sleeper has already left any huddle on
// bed-down, so no huddle-membership filter is needed.
func structureSleepingOccupants(snap *sim.Snapshot, structureID string, selfID sim.ActorID) []pcHuddleMember {
	var out []pcHuddleMember
	for id, a := range snap.Actors {
		if a == nil || id == selfID {
			continue
		}
		if string(a.InsideStructureID) != structureID {
			continue
		}
		if a.State != sim.StateSleeping {
			continue
		}
		m := pcHuddleMemberOf(a)
		m.Status = "asleep"
		out = append(out, m)
	}
	return out
}

// structureConversationalOccupants returns talk-roster entries for the
// conversational actors INSIDE structureID (excluding selfID): a stateful/shared
// NPC or non-stale PC that is awake, and either unhuddled or already in THIS
// structure's huddle. An actor conversing in a DIFFERENT structure (a stale
// cross-structure back-ref, or a nil/missing huddle) is excluded — the speaker's
// join won't pull it in (ZBBS-HOME-363). Eligibility mirrors EnsureColocatedHuddle
// / colocatedConversationalActors so the roster never advertises a target the
// speak path won't include. Shared by the indoor roster and the HOME-378
// loiter-stall roster.
func structureConversationalOccupants(snap *sim.Snapshot, structureID string, selfID sim.ActorID, now time.Time, staleAfter time.Duration) []pcHuddleMember {
	var out []pcHuddleMember
	// Who is in another room is not in this talk: upstairs, or behind the blanket.
	scope := sim.RoomID(0)
	if self := snap.Actors[selfID]; self != nil && string(self.InsideStructureID) == structureID {
		scope = sim.RoomScopeIn(snap.Structures, self.InsideStructureID, self.InsideRoomID)
	}
	for id, a := range snap.Actors {
		if a == nil || id == selfID {
			continue
		}
		if string(a.InsideStructureID) != structureID || sim.RoomScopeIn(snap.Structures, a.InsideStructureID, a.InsideRoomID) != scope {
			continue
		}
		if a.CurrentHuddleID != "" {
			h := snap.Huddles[a.CurrentHuddleID]
			if h == nil || string(h.StructureID) != structureID {
				continue
			}
		}
		if !snapshotConversational(a) {
			continue
		}
		if a.Kind == sim.KindPC && sim.PCPresenceStale(a.LastPCSeenAt, now, staleAfter) {
			continue // absent player — the speak path excludes stale PCs too
		}
		out = append(out, pcHuddleMemberOf(a))
	}
	return out
}

// snapshotConversational mirrors the non-presence part of
// sim.colocatedConversational against a read-path ActorSnapshot: a
// conversational kind (stateful/shared NPC or PC) that is not asleep;
// decorative NPCs and sleepers are excluded. PC presence-staleness is applied
// separately by callers (the indoor roster) that need parity with
// EnsureColocatedHuddle — see pcHuddleRoster.
func snapshotConversational(a *sim.ActorSnapshot) bool {
	switch a.Kind {
	case sim.KindNPCStateful, sim.KindNPCShared, sim.KindPC:
		return a.State != sim.StateSleeping
	default:
		return false // decorative / unknown
	}
}

// pcHuddleMemberOf maps an actor snapshot to a roster member. An actor with a
// LoginUsername is a PC; otherwise an NPC, whose backing VA slug (LLMAgent) is
// surfaced as the chat_send target. Role/TargetAgent are pointers (omitempty)
// so they're absent when unset.
func pcHuddleMemberOf(a *sim.ActorSnapshot) pcHuddleMember {
	m := pcHuddleMember{Kind: "npc", Name: a.DisplayName}
	if a.LoginUsername != "" {
		m.Kind = "pc"
	}
	if a.Role != "" {
		role := a.Role
		m.Role = &role
	}
	if a.LLMAgent != "" {
		agent := a.LLMAgent
		m.TargetAgent = &agent
	}
	return m
}

// pcRecentSpeechBackload renders the talk-panel backload from the action log.
// A huddled PC gets its huddle's thread (the conversation is the pocket); a
// huddle-less PC standing in a conversational scope gets the entries stamped
// with that STRUCTURE scope and a matching room subspace (ZBBS-HOME-437) — so
// walking into the Tavern after an NPC↔NPC sale still shows what the room
// recently heard, even though those huddles have concluded and their ids no
// longer resolve. A PC in a private/staff room only backloads that room's
// entries; a public-scope PC only public ones — mirroring the live npc_spoke
// filter. Out of any scope (open ground, in transit) → no backload; the panel
// fills from live WS instead.
// ActionLog is append-ordered (oldest→newest); the client appends in that order,
// so the last pcRecentSpeechLimit entries are returned oldest→newest.
func pcRecentSpeechBackload(snap *sim.Snapshot, pc *sim.ActorSnapshot, audienceStructureID string) []pcRecentSpeech {
	if pc.CurrentHuddleID == "" && audienceStructureID == "" {
		return nil
	}
	// The PC's room subspace for structure-scope matching: its room id when
	// that room is private/staff (pcAudienceRoom ok), else 0 = public.
	pcRoomScope := sim.RoomID(0)
	if _, ok := pcAudienceRoom(snap, pc); ok {
		pcRoomScope = pc.InsideRoomID
	}
	cutoff := snap.PublishedAt.Add(-pcRecentSpeechCutoff)
	out := []pcRecentSpeech{}
	for i := range snap.ActionLog {
		e := snap.ActionLog[i]
		if pc.CurrentHuddleID != "" {
			if e.HuddleID != pc.CurrentHuddleID {
				continue
			}
		} else if string(e.StructureID) != audienceStructureID || e.RoomID != pcRoomScope {
			continue
		}
		if e.OccurredAt.Before(cutoff) {
			continue
		}
		speaker, text, kind, ok := renderActionLogEntry(snap, e)
		if !ok {
			continue
		}
		out = append(out, pcRecentSpeech{
			SpeakerName: speaker,
			Text:        text,
			Kind:        kind,
			OccurredAt:  e.OccurredAt,
		})
	}
	if len(out) > pcRecentSpeechLimit {
		out = out[len(out)-pcRecentSpeechLimit:]
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// actionLogActorName is the name a log line goes under: the one kept with the entry,
// so that a traveler's or the Magistrate's lines still carry it after he has left
// (LLM-1333). An entry without one takes the actor's name of now. "" when neither has
// a name.
func actionLogActorName(snap *sim.Snapshot, e sim.ActionLogEntry) string {
	if e.ActorName != "" {
		return e.ActorName
	}
	if a := snap.Actors[e.ActorID]; a != nil {
		return a.DisplayName
	}
	return ""
}

// renderActionLogEntry turns one ActionLogEntry into a talk-panel line:
// (speaker_name, text, kind, ok). Speech keeps its raw utterance and a speech_*
// kind (color-coded, quoted client-side); every other action renders as "act"
// narration with the actor's name embedded in the text (the client's narration
// path shows no separate name label, but still requires a non-empty speaker, so
// it's always set). ok=false when the entry can't render (a speaker with no name,
// empty utterance/item) and is skipped.
func renderActionLogEntry(snap *sim.Snapshot, e sim.ActionLogEntry) (speaker, text, kind string, ok bool) {
	name := actionLogActorName(snap, e)
	if name == "" {
		return "", "", "", false
	}
	// What a job is paid with, or a counter asks: coins, goods or both (LLM-1439).
	hasPay := e.Amount > 0 || len(e.PayItems) > 0
	pay := sim.FormatPayment(snap.ItemKinds, e.Amount, e.PayItems)
	switch e.ActionType {
	case sim.ActionTypeSpoke:
		if e.Text == "" {
			return "", "", "", false
		}
		// A player's character is never taken out of the world, so a speaker who is
		// gone was not a player.
		k := "speech_npc"
		if actor := snap.Actors[e.ActorID]; actor != nil && actor.LoginUsername != "" {
			k = "speech_player"
		}
		return name, e.Text, k, true
	case sim.ActionTypePaid:
		if e.PanelLine != "" {
			return name, e.PanelLine, "act", true
		}
		// ZBBS-WORK-377: narrate recipient + payment + item, degrading gracefully —
		// "X pays Y <tender> for Z." → "X pays Y <tender>." → "X pays Y." →
		// "X makes a payment." (counterparty unknown). LLM-374: <tender> is the full
		// coins-and/or-goods payment (sim.FormatPayment), so a barter settlement shows
		// its goods leg instead of silently reading as coins-only.
		if e.IsGift {
			to := e.CounterpartyName
			if to == "" {
				to = "someone"
			}
			return name, name + " gives " + to + " " + sim.FormatPayment(snap.ItemKinds, 0, e.PayItems) + " as a gift.", "act", true
		}
		if e.CounterpartyName == "" {
			return name, name + " makes a payment.", "act", true
		}
		line := name + " pays " + e.CounterpartyName
		if e.Amount > 0 || len(e.PayItems) > 0 {
			line += " " + sim.FormatPayment(snap.ItemKinds, e.Amount, e.PayItems)
		}
		if goods := e.ForWords(snap.ItemKinds); goods != "" {
			line += " for " + goods
		}
		return name, line + ".", "act", true
	case sim.ActionTypeCollected:
		// Coin taken in for the town (the estate rate at a keeper's door) or drawn
		// from the chest (the constable's wage) — estate_rate.go. Degrades like the
		// paid case.
		if e.Amount <= 0 {
			return "", "", "", false
		}
		line := name + " collects " + formatCoins(e.Amount)
		if e.CounterpartyName != "" {
			line += " from " + e.CounterpartyName
		}
		if e.Text != "" {
			line += " for " + e.Text
		}
		return name, line + ".", "act", true
	case sim.ActionTypeConsumed:
		goods := e.ForWords(snap.ItemKinds)
		if goods == "" {
			return "", "", "", false
		}
		return name, name + " consumes " + goods + ".", "act", true
	case sim.ActionTypeGathered:
		// LLM-273: the gatherer harvested the goods from a source object.
		// CounterpartyName is the source's display name — name it when known
		// ("gathers 20 flasks of water from the Well"), else drop the source clause.
		// Same WithDefiniteArticle treatment as the walked/departed place names.
		goods := e.ForWords(snap.ItemKinds)
		if goods == "" {
			return "", "", "", false
		}
		if e.CounterpartyName != "" {
			return name, name + " gathers " + goods + " from " + sim.WithDefiniteArticle(e.CounterpartyName) + ".", "act", true
		}
		return name, name + " gathers " + goods + ".", "act", true
	case sim.ActionTypeRepairing:
		// LLM-354: the mender opened a repair window on a worn business. Text is
		// the business's display name — named rather than possessive ("his stall")
		// so the line stays right when a hired hand mends the employer's business.
		// Same WithDefiniteArticle treatment as the walked/departed place names.
		// Kept in sync with the live line (emitRepairNarration).
		if e.Text != "" {
			return name, name + " is mending " + sim.WithDefiniteArticle(e.Text) + ".", "act", true
		}
		return name, name + " is making repairs.", "act", true
	case sim.ActionTypeDelivered:
		goods := e.ForWords(snap.ItemKinds)
		if goods == "" {
			return "", "", "", false
		}
		// ZBBS-HOME-432: a lodging delivery is a check-in, not a parcel
		// handoff — "delivers nights_stay to Jefferey" read as the keeper
		// handing over a sack labeled lodging. LLM-1431: a mend is no parcel either.
		service, units := e.DeliveredService(snap.ItemKinds)
		switch service {
		case sim.ServiceRoom:
			if e.CounterpartyName == "" {
				return name, name + " readies a room for a guest.", "act", true
			}
			nights := "the night"
			if units > 1 {
				nights = strconv.Itoa(units) + " nights"
			}
			return name, name + " shows " + e.CounterpartyName + " to a room — it's theirs for " + nights + ".", "act", true
		case sim.ServiceMending:
			whose := "a customer's"
			if e.CounterpartyName != "" {
				whose = e.CounterpartyName + "'s"
			}
			return name, name + " mends " + whose + " clothes.", "act", true
		case sim.ServiceWrightWork:
			_, does := sim.WrightWorkWords(snap.ItemKinds, e.Goods[0].Kind, e.CounterpartyName)
			return name, name + " " + does + ".", "act", true
		}
		// ZBBS-WORK-377: name the recipient when known.
		verb := " delivers "
		if service == sim.ServiceOther {
			verb = " provides "
		}
		line := name + verb + goods
		if e.CounterpartyName != "" {
			line += " to " + e.CounterpartyName
		}
		return name, line + ".", "act", true
	case sim.ActionTypeWalked:
		// WithDefiniteArticle adds "the" for a common-noun place ("the Tavern") and
		// leaves possessives / already-articled names alone ("Hannah's Inn", "the
		// Village Well"). Kept in sync with the live arrival line (emitArrivalNarration).
		if e.Text != "" {
			return name, name + " arrives at " + sim.WithDefiniteArticle(e.Text) + ".", "act", true
		}
		return name, name + " arrives.", "act", true
	case sim.ActionTypeDeparted:
		// The inverse of ActionTypeWalked: Text is the structure the actor left.
		// Same article treatment, kept in sync with the live emitDepartureNarration line.
		if e.Text != "" {
			return name, name + " leaves " + sim.WithDefiniteArticle(e.Text) + ".", "act", true
		}
		return name, name + " leaves.", "act", true
	case sim.ActionTypeTookBreak:
		return name, name + " steps away.", "act", true
	case sim.ActionTypeLabored:
		// LLM-162: settle-at-completion labor — the worker earned the reward
		// working for the employer. There is always a reward, in coins, goods or both
		// (LLM-1439), but degrade like the paid case so a missing counterparty or
		// reward still renders a clean line.
		switch {
		case hasPay && e.CounterpartyName != "":
			return name, name + " earns " + pay + " working for " + e.CounterpartyName + ".", "act", true
		case hasPay:
			return name, name + " earns " + pay + " for a job.", "act", true
		case e.CounterpartyName != "":
			return name, name + " finishes a job for " + e.CounterpartyName + ".", "act", true
		default:
			return name, name + " finishes a job.", "act", true
		}
	case sim.ActionTypeSolicitedWork:
		// LLM-213: the worker offered to work for the employer at a reward.
		// The pay asked is in coins, goods or both (consistent with the paid/labored
		// lines); degrade gracefully on a missing counterparty or pay.
		switch {
		case hasPay && e.CounterpartyName != "":
			return name, name + " offers to work for " + e.CounterpartyName + " for " + pay + ".", "act", true
		case e.CounterpartyName != "":
			return name, name + " offers to work for " + e.CounterpartyName + ".", "act", true
		default:
			return name, name + " offers to work for coin.", "act", true
		}
	case sim.ActionTypeOfferedWork:
		// LLM-564: the employer-side mint, attributed to the employer.
		switch {
		case hasPay && e.CounterpartyName != "":
			return name, name + " offers " + e.CounterpartyName + " a job for " + pay + ".", "act", true
		case e.CounterpartyName != "":
			return name, name + " offers " + e.CounterpartyName + " a job.", "act", true
		default:
			return name, name + " offers someone a job for pay.", "act", true
		}
	case sim.ActionTypeHired:
		// LLM-213: the employer took the worker on at the agreed reward.
		switch {
		case hasPay && e.CounterpartyName != "":
			return name, name + " hires " + e.CounterpartyName + " for " + pay + ".", "act", true
		case e.CounterpartyName != "":
			return name, name + " hires " + e.CounterpartyName + ".", "act", true
		default:
			return name, name + " takes someone on.", "act", true
		}
	case sim.ActionTypeOffered:
		// LLM-283: buyer's pending pay offer. Degrade like the paid line —
		// "X offers Y <tender> for Z." → drop the tender → drop the counterparty.
		// LLM-431: <tender> is the full coins-and/or-goods offer (sim.FormatPayment),
		// so a goods-only barter shows what the buyer offered to trade instead of
		// reading as "X offers Y for Z" with the give side silently dropped.
		if e.CounterpartyName == "" {
			return name, name + " makes an offer.", "act", true
		}
		line := name + " offers " + e.CounterpartyName
		if e.Amount > 0 || len(e.PayItems) > 0 {
			line += " " + sim.FormatPayment(snap.ItemKinds, e.Amount, e.PayItems)
		}
		if goods := e.ForWords(snap.ItemKinds); goods != "" {
			line += " for " + goods
		}
		return name, line + ".", "act", true
	case sim.ActionTypeDeclined:
		// LLM-283: seller declined the buyer's pending offer.
		if e.CounterpartyName == "" {
			return name, name + " declines an offer.", "act", true
		}
		return name, name + " declines " + e.CounterpartyName + "'s offer.", "act", true
	case sim.ActionTypeCountered:
		// LLM-283: seller countered with new terms: coins, goods or both. The
		// fallbacks below are for an entry with neither, which the counter's gate
		// does not let happen.
		if hasPay {
			return name, name + " counters at " + pay + ".", "act", true
		}
		if e.CounterpartyName != "" {
			return name, name + " counters " + e.CounterpartyName + "'s offer.", "act", true
		}
		return name, name + " makes a counteroffer.", "act", true
	default:
		return "", "", "", false
	}
}

// formatCoins renders a whole-coin amount for talk-panel narration, singularizing
// "1 coin". Caller gates on amount > 0 (zero means "no amount to show").
func formatCoins(n int) string {
	if n == 1 {
		return "1 coin"
	}
	return strconv.Itoa(n) + " coins"
}

// pcInventoryEntries maps the PC's item-kind→quantity map to enriched DTO
// entries, joining the catalog for display label / category / capabilities, and
// the item actions open on each (st: what the PC has on, its lantern). A kind
// absent from the catalog still serializes (raw kind, no label, no actions).
// tradeable is sim.TradeableUnits for the PC.
// Sorted by item kind for a deterministic response; always non-nil so it's []
// not null.
func pcInventoryEntries(st sim.PackState, tradeable map[sim.ItemKind]int, catalog map[sim.ItemKind]*sim.ItemKindDef, now time.Time) []pcInventoryEntry {
	out := make([]pcInventoryEntry, 0, st.Goods.Len())
	for kind, qty := range st.Goods.Kinds() {
		e := pcInventoryEntry{ItemKind: string(kind), Quantity: qty, Tradeable: tradeable[kind], Actions: []string{}}
		if def := catalog[kind]; def != nil {
			e.DisplayLabel = def.DisplayLabel
			e.Category = string(def.Category)
			e.Capabilities = def.Capabilities
			e.Actions = sim.ItemActions(def, st, now)
			e.Description = def.Description
			if def.Learned() && def.HasCapability(sim.CapabilityMap) {
				// No button, so the card says why (LLM-1646).
				e.Description = "The whole of " + def.Origin.VillageName + " on one sheet. You can open it when you are there."
			}
		}
		if kind == sim.HornLanternKind && st.LanternCandleLeft > 0 {
			e.CandleLeftMinutes = int((st.LanternCandleLeft + time.Minute - 1) / time.Minute)
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ItemKind < out[j].ItemKind })
	return out
}

// pcDwellingAttributes lists the distinct needs the PC is actively recovering
// via a non-stale dwell credit. "Non-stale" = LastCreditedAt within the credit's
// DwellPeriodMinutes window relative to the snapshot's publish time; an actor
// who walked away has the row deleted on the next dwell tick, so staleness is
// bounded. Sorted for determinism; nil (→ omitempty) when none.
func pcDwellingAttributes(pc *sim.ActorSnapshot, now time.Time) []string {
	seen := map[string]bool{}
	var attrs []string
	for _, dc := range pc.DwellCredits {
		if dc == nil || dc.DwellPeriodMinutes <= 0 {
			continue
		}
		window := time.Duration(dc.DwellPeriodMinutes) * time.Minute
		if now.Sub(dc.LastCreditedAt) > window {
			continue
		}
		a := string(dc.Attribute)
		if !seen[a] {
			seen[a] = true
			attrs = append(attrs, a)
		}
	}
	sort.Strings(attrs)
	return attrs
}

// adminsMapKind is the row of an admin's map of the village (LLM-1615). It is no good of the
// catalog: he has it without carrying anything, so it cannot be sold, lost or taken on a
// journey. The map that players buy is the good sim.VillageMapKind.
const adminsMapKind = "village_map"

// adminsMapOf is the village's name for one of its admins, who always has a map of it, and
// "" for anybody else. The same rule as publishedAdmin: a guest is no admin here.
func adminsMapOf(admin, guest bool, village string) string {
	if !admin || guest {
		return ""
	}
	return sim.VillageNameOr(village)
}

// pcPackEntries is the Your Pack list: the carried goods (pcInventoryEntries)
// and, while the PC's tent is pitched (LLM-798), a row for it — out of the pack,
// so quantity 0 and Pitched, labelled with where it stands ("Tent — pitched by
// the Inn"), its one action Strike.
//
// mapOf is the village of which the PC has a map without carrying one, "" for no map
// (adminsMapOf). An admin who has also bought one sees that one only: two rows with one name
// would leave him to guess which of them he can sell. When it is sold, his own is there again.
func pcPackEntries(st sim.PackState, mapOf string, tradeable map[sim.ItemKind]int, catalog map[sim.ItemKind]*sim.ItemKindDef,
	objects map[sim.VillageObjectID]*sim.VillageObject, structures map[sim.StructureID]*sim.Structure, pcID sim.ActorID, now time.Time) []pcInventoryEntry {
	out := pcInventoryEntries(st.WithCamp(objects, pcID), tradeable, catalog, now)
	if mapOf != "" && !sim.CarriesOurMap(st.Goods, catalog) {
		out = append(out, pcInventoryEntry{
			ItemKind:     adminsMapKind,
			DisplayLabel: "Map of " + mapOf,
			Actions:      []string{sim.ItemActionOpen},
			Uncounted:    true,
			Description:  "The whole village on one sheet: the houses, the roads and the water. Press a place on it to look there.",
		})
	}
	camp := sim.FindCamp(objects, pcID)
	if camp == nil {
		return out
	}
	label := "Tent"
	description := ""
	if def := catalog[sim.TentItemKind]; def != nil {
		if def.DisplayLabel != "" {
			label = def.DisplayLabel
		}
		description = def.Description
	}
	label += " — pitched"
	if place := sim.CampPlaceLabel(objects, structures, camp.Tent); place != "" {
		label += " " + place
	}
	return append(out, pcInventoryEntry{
		ItemKind:     string(sim.TentItemKind),
		DisplayLabel: label,
		Actions:      []string{sim.ItemActionStrike},
		Pitched:      true,
		Uncounted:    true,
		Description:  description,
	})
}
