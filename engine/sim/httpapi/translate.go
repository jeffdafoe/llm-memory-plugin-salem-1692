package httpapi

import (
	"encoding/json"
	"time"

	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim"
	"github.com/jeffdafoe/llm-memory-plugin-salem-1692/engine/sim/roomlayout"
)

// translate.go — the production EventTranslator: it maps the v2 sim event bus
// to client wire frames ({type, data}, matching the client's _handle_message
// dispatch). Pass TranslateEvent to NewHub.
//
// Mapped so far: MOVEMENT (the engine announces a walk with the full
// cost-weighted tile path it computed — npc_walking — and is authoritative on
// the outcome via npc_arrived / npc_move_stopped, and tells of a detour or a
// wait on the way with npc_way_changed; the client follows the path
// tile by tile and snaps to the engine's arrival; broadcasting the path vs only
// the destination keeps road-preferring / building-avoiding routing on screen
// without the client re-implementing the cost model), SPEECH (Spoke →
// npc_spoke, the huddle-scoped utterance the player's pc/speak and NPC speak
// both produce), PHASE (PhaseApplied → world_phase_changed, the day/night
// boundary the client uses to flip its lighting), and OBJECT STATE
// (VillageObjectStateChanged → object_state_changed, an object's sprite/light
// flip — e.g. a lamp lighting at dusk), OBJECT REPOSITION/DELETE
// (VillageObjectMoved → object_moved and VillageObjectDeleted → object_deleted,
// the admin object write routes — a deleted object's cascade-removed overlays
// each emit their own object_deleted), and PAY-WITH-ITEM COMMERCE
// (PayOfferReceived → pay_offer, PayCountered → pay_countered,
// PayWithItemResolved → pay_resolved — the buyer-initiated offer lifecycle a PC
// buyer drives via pc/pay and observes resolve; scoped client-side off huddle_id
// like npc_spoke, since the hub broadcasts every frame to every viewer), and PC
// SLEEP (PCSleepStarted → pc_sleep_started, PCSleepEnded → pc_sleep_ended — the
// player-facing bed-down / wake transitions driven by idle auto-bed + the
// pc/sleep + pc/wake routes; the client filters to its own PC and raises/clears
// the sleep-fade overlay + top-bar chip), and PC LODGING RELOCATION
// (PCRelocatedToCommon → room_event — the private brown-panel narration shown
// when the lodging day-cycle moves a PC from a private room to the common room,
// on checkout eviction or morning descent), and INSIDE STATE
// (ActorInsideChanged → npc_inside_changed — the sprite visibility +
// see-through-structure stand-offset flip when an actor enters or leaves a
// structure, restoring the v1 broadcast the rewrite dropped, ZBBS-WORK-373),
// and MEALS (DwellStarted → npc_meal_started, item-source DwellEnded →
// npc_meal_ended — the room window keeps a dish on the table while it is
// eaten, LLM-758), and DRINKING ON AT A SOURCE (thirst SourceDwellStarted →
// npc_drinking_started, its DwellEnded → npc_drinking_ended, LLM-1569), and CLIENT TRIGGERS (ClientTrigger → client_trigger, a
// client-only effect for one player, LLM-881).
//
// A frame for one player goes to that player's sockets alone (LLM-1530). The hub
// knows a room_event is private from its payload; every other such frame is
// marked with onlyFor. The sleep frames are not among them: every client draws a
// sleeping player.
//
// Per-tile ActorMoved is deliberately NOT mapped — it stays internal; nor are
// spawn/despawn or object create (no sim bus source until those write routes
// exist). An unmapped event returns ok=false and is dropped, so adding cases
// later needs no change here or in the hub. Wire shapes:
// shared/notes/codebase/salem-engine-v2/client-contract.

// TranslateEvent maps a sim.Event to a client WireFrame. ok=false drops the
// event (the common case — most bus events are engine-internal). Pure and
// non-blocking: it runs on the world goroutine via Hub.Handle.
func TranslateEvent(evt sim.Event) (WireFrame, bool) {
	switch e := evt.(type) {
	case *sim.ActorMoveStarted:
		return WireFrame{Type: "npc_walking", Data: walkWireDTO{
			ID:          string(e.ActorID),
			Path:        tilePath(e.Path),
			DestKind:    string(e.DestinationKind),
			StructureID: string(e.StructureID),
			ObjectID:    string(e.ObjectID),
			AttemptID:   uint64(e.MovementAttemptID),
		}}, true
	case *sim.ActorWayChanged:
		return WireFrame{Type: "npc_way_changed", Data: wayChangedWireDTO{
			ID:        string(e.ActorID),
			Path:      tilePath(e.Path),
			AttemptID: uint64(e.MovementAttemptID),
		}}, true
	case *sim.PCNeedsChanged:
		needs := make(map[string]int, len(e.Needs))
		for k, v := range e.Needs {
			needs[string(k)] = v
		}
		return onlyFor(e.ActorID, WireFrame{Type: "pc_needs_changed", Data: pcNeedsChangedWireDTO{
			ActorID: string(e.ActorID),
			Needs:   needs,
		}}), true
	case *sim.ActorArrived:
		return WireFrame{Type: "npc_arrived", Data: arrivedWireDTO{
			ID:          string(e.ActorID),
			X:           e.FinalPosition.X,
			Y:           e.FinalPosition.Y,
			StructureID: string(e.FinalStructureID),
			AttemptID:   uint64(e.MovementAttemptID),
		}}, true
	case *sim.ActorMoveStopped:
		return WireFrame{Type: "npc_move_stopped", Data: moveStoppedWireDTO{
			ID:        string(e.ActorID),
			X:         e.Position.X,
			Y:         e.Position.Y,
			Reason:    string(e.Reason),
			AttemptID: uint64(e.MovementAttemptID),
		}}, true
	case *sim.ActorInsideChanged:
		return WireFrame{Type: "npc_inside_changed", Data: insideChangedWireDTO{
			ID:                string(e.ActorID),
			Inside:            e.InsideStructureID != "",
			InsideStructureID: string(e.InsideStructureID),
			X:                 e.X,
			Y:                 e.Y,
			RoomSquare:        e.RoomSquare,
		}}, true
	case *sim.ActorRoomSquareChanged:
		return WireFrame{Type: "npc_room_square_changed", Data: roomSquareChangedWireDTO{
			ID:          string(e.ActorID),
			StructureID: string(e.StructureID),
			Room:        e.Room,
			Square:      e.Square,
			Path:        e.Path,
			Chore:       e.Chore,
		}}, true
	case *sim.ActorTeleported:
		// An operator teleport (ZBBS-HOME-448) reuses the npc_arrived frame —
		// the client's authoritative snap-to-tile — so the viewer updates with
		// no client change. AttemptID 0: there was no movement attempt, and the
		// client's arrived handler snaps unconditionally without correlating it.
		return WireFrame{Type: "npc_arrived", Data: arrivedWireDTO{
			ID:          string(e.ActorID),
			X:           e.ToPosition.X,
			Y:           e.ToPosition.Y,
			StructureID: string(e.InsideStructureID),
			AttemptID:   0,
		}}, true
	case *sim.Spoke:
		// recipient_ids is the frame's RENDER audience: huddle members plus
		// the PC bystanders within earshot (ZBBS-HOME-437). The hub
		// broadcasts every frame to every client; this list is what a
		// client's talk panel checks itself against, so merging bystanders
		// here is what lets a player overhear room conversation without
		// being a huddle member. Engine-side speech consumers read the
		// EVENT's RecipientIDs and never see this merge.
		// Dedup while preserving order (code_review): pcBystanders never
		// overlaps RecipientIDs today, but the translator defines the wire
		// contract and can be fed arbitrary events — recipient_ids must
		// stay a set.
		recipients := make([]string, 0, len(e.RecipientIDs)+len(e.PCBystanderIDs))
		seen := make(map[sim.ActorID]struct{}, len(e.RecipientIDs)+len(e.PCBystanderIDs))
		for _, list := range [][]sim.ActorID{e.RecipientIDs, e.PCBystanderIDs} {
			for _, id := range list {
				if _, dup := seen[id]; dup {
					continue
				}
				seen[id] = struct{}{}
				recipients = append(recipients, string(id))
			}
		}
		// Structured sale hints (ZBBS-WORK-400): forward the commit-time-
		// filtered mentions, so a vendor's VERBAL offer feeds the PC Pay UI's
		// offer rows without a formal quote. Price 0 = "no price named" —
		// the item still lands in mentions, just with no mention_prices row.
		var mentionItems []string
		var mentionPrices map[string]int
		for _, m := range e.Mentions {
			mentionItems = append(mentionItems, string(m.Item))
			if m.Price > 0 {
				if mentionPrices == nil {
					mentionPrices = make(map[string]int, len(e.Mentions))
				}
				mentionPrices[string(m.Item)] = m.Price
			}
		}
		return WireFrame{Type: "npc_spoke", Data: spokeWireDTO{
			ID:            string(e.SpeakerID),
			HuddleID:      string(e.HuddleID),
			RecipientIDs:  recipients,
			Text:          e.Text,
			Mentions:      mentionItems,
			MentionPrices: mentionPrices,
			SpeechID:      uint64(e.EventID()),
			At:            e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.SceneQuoteCreated:
		// A posted offer only rings a bell: the client's Pay box opens by itself
		// for an offer put to its player (LLM-1499) and reads the terms from GET
		// /pc/quotes, which decides who may take what. The frame has no words for
		// the talk log, because the seller voices the offer (ZBBS-HOME-470).
		return WireFrame{Type: "quote_posted", Data: quotePostedWireDTO{
			QuoteID:       uint64(e.QuoteID),
			SellerID:      string(e.SellerID),
			TargetBuyerID: string(e.TargetBuyer),
			HuddleID:      string(e.HuddleID),
			At:            e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.PhaseApplied:
		return WireFrame{Type: "world_phase_changed", Data: phaseChangedWireDTO{
			Phase:  string(e.To),
			Forced: e.Forced,
		}}, true
	case *sim.WeatherChanged:
		return WireFrame{Type: "weather_changed", Data: weatherChangedWireDTO{
			Weather: e.Weather,
			At:      e.At,
		}}, true
	case *sim.VillageObjectStateChanged:
		if e.Grouped { // the pages hear of it in an objects_changed
			return WireFrame{}, false
		}
		return WireFrame{Type: "object_state_changed", Data: objectStateChangedWireDTO{
			ID:    string(e.ObjectID),
			State: e.ToState,
		}}, true
	case *sim.BusinessConditionChanged:
		return WireFrame{Type: "object_condition_changed", Data: objectConditionChangedWireDTO{
			ID:        string(e.ObjectID),
			Condition: e.Condition,
		}}, true
	case *sim.DamageNewsChanged:
		return WireFrame{Type: "damage_news_changed", Data: damageNewsChangedWireDTO{
			At: e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.NoticeboardContentChanged:
		return WireFrame{Type: "noticeboard_content_changed", Data: noticeboardContentChangedWireDTO{
			ID:              string(e.ObjectID),
			ContentText:     e.Text,
			ContentPostedAt: e.PostedAt,
			ContentPinned:   e.Pinned,
		}}, true
	case *sim.VillageObjectMoved:
		return WireFrame{Type: "object_moved", Data: objectMovedWireDTO{
			ID: string(e.ObjectID),
			X:  e.X,
			Y:  e.Y,
		}}, true
	case *sim.VillageObjectDeleted:
		return WireFrame{Type: "object_deleted", Data: objectDeletedWireDTO{
			ID: string(e.ObjectID),
		}}, true
	case *sim.VillageObjectCreated:
		return WireFrame{Type: "object_created", Data: objectCreatedWireDTO{
			ID:           string(e.ObjectID),
			AssetID:      string(e.AssetID),
			CurrentState: e.CurrentState,
			X:            e.X,
			Y:            e.Y,
			PlacedBy:     e.PlacedBy,
			EntryPolicy:  string(e.EntryPolicy),
			AttachedTo:   string(e.AttachedTo),
		}}, true
	case *sim.VillageObjectsLaid:
		dto := objectsCreatedWireDTO{Objects: make([]ObjectDTO, 0, len(e.Objects))}
		for _, o := range e.Objects {
			one := ObjectDTO{ID: string(o.ID), AssetID: string(o.AssetID), X: o.Pos.X, Y: o.Pos.Y, CurrentState: o.CurrentState,
				DisplayName: o.DisplayName, Tags: o.Tags, Owner: string(o.OwnerActorID), PlacedBy: o.PlacedBy, EntryPolicy: string(o.EntryPolicy),
				LoiterOffsetX: o.LoiterOffsetX, LoiterOffsetY: o.LoiterOffsetY}
			if o.LoiterOffsetX != nil && o.LoiterOffsetY != nil {
				one.EffectiveLoiterOffsetX, one.EffectiveLoiterOffsetY = *o.LoiterOffsetX, *o.LoiterOffsetY
			}
			if len(o.Refreshes) > 0 {
				one.Refreshes = refreshRowsToWire(o.Refreshes)
			}
			dto.Objects = append(dto.Objects, one)
		}
		return WireFrame{Type: "objects_created", Data: dto}, true
	case *sim.VillageObjectsChanged:
		dto := objectsChangedWireDTO{Objects: make([]changedObjectWireDTO, len(e.Objects))}
		for i, o := range e.Objects {
			dto.Objects[i] = changedObjectWireDTO{ID: string(o.ID), State: o.State, Tags: append([]string{}, o.Tags...)}
			if at := o.Place; at != nil {
				dto.Objects[i].changedPlaceWireDTO = &changedPlaceWireDTO{string(at.Owner), at.Pos.X, at.Pos.Y, at.LoiterOffsetX, at.LoiterOffsetY, at.EffectiveX, at.EffectiveY}
			}
		}
		return WireFrame{Type: "objects_changed", Data: dto}, true
	case *sim.VillageObjectsRemoved:
		dto := objectsDeletedWireDTO{IDs: make([]string, len(e.ObjectIDs))}
		for i, id := range e.ObjectIDs {
			dto.IDs[i] = string(id)
		}
		return WireFrame{Type: "objects_deleted", Data: dto}, true
	case *sim.VillageObjectPromotedToStructure:
		return WireFrame{Type: "object_promoted_to_structure", Data: objectPromotedToStructureWireDTO{
			ID: string(e.ObjectID),
		}}, true
	case *sim.VillageObjectDisplayNameChanged:
		return WireFrame{Type: "object_display_name_changed", Data: objectDisplayNameChangedWireDTO{
			ID:          string(e.ObjectID),
			DisplayName: e.DisplayName,
		}}, true
	case *sim.RoadSignChanged:
		dto := objectSignChangedWireDTO{ID: string(e.ObjectID)}
		if e.Words != "" {
			dto.Sign = &RoadSignDTO{Words: e.Words, LeadsTo: e.LeadsTo}
		}
		return WireFrame{Type: "object_sign_changed", Data: dto}, true
	case *sim.VillageObjectTagsUpdated:
		// Copy the set rather than alias e.Tags. The production emitters already
		// pass a fresh slice, but the translator is a serialization boundary and
		// the hub may encode this frame asynchronously after the world goroutine
		// moves on — a future/test producer that hands us a live world slice must
		// not see it mutate out from under a queued frame (code_review,
		// ZBBS-HOME-283). The copy also satisfies the wire contract "always an
		// array, never null": a nil set copies to nil, which we then coerce to []
		// so it marshals as [] rather than a JSON null the client would choke on.
		tags := append([]string(nil), e.Tags...)
		if tags == nil {
			tags = []string{}
		}
		return WireFrame{Type: "village_object_tags_updated", Data: objectTagsUpdatedWireDTO{
			ID:   string(e.ObjectID),
			Tags: tags,
		}}, true
	case *sim.VillageObjectLoiterOffsetChanged:
		return WireFrame{Type: "object_loiter_offset_changed", Data: objectLoiterOffsetChangedWireDTO{
			ID:                     string(e.ObjectID),
			LoiterOffsetX:          e.LoiterOffsetX,
			LoiterOffsetY:          e.LoiterOffsetY,
			EffectiveLoiterOffsetX: e.EffectiveLoiterOffsetX,
			EffectiveLoiterOffsetY: e.EffectiveLoiterOffsetY,
		}}, true
	case *sim.ZoomSettingsChanged:
		// Keys match what the client's apply_zoom_floor_from_config reads
		// (world.gd) — the same shape the public /world DTO carries.
		return WireFrame{Type: "zoom_settings_changed", Data: zoomSettingsChangedWireDTO{
			ZoomMinAdmin:   e.ZoomMinAdmin,
			ZoomMinRegular: e.ZoomMinRegular,
		}}, true
	case *sim.NightColorChanged:
		// Same key as the public /world DTO, which the client's
		// apply_night_color reads on load (world.gd).
		return WireFrame{Type: "night_color_changed", Data: nightColorChangedWireDTO{
			NightColor: e.NightColor,
		}}, true
	case *sim.SnowTierChanged:
		// Same key as the public /world DTO's snow_tier (LLM-850).
		return WireFrame{Type: "snow_tier_changed", Data: snowTierChangedWireDTO{
			SnowTier: e.Tier.String(),
		}}, true
	case *sim.CartChanged:
		return WireFrame{Type: "cart_changed", Data: cartChangedWireDTO{ID: string(e.ID), Cart: cartToDTO(e.Cart)}}, true
	case *sim.MusicChanged:
		// LLM-1205: the fiddle started or stopped; an empty structure is silence.
		return WireFrame{Type: "music_changed", Data: musicChangedWireDTO{
			MusicAt: string(e.Music.StructureID),
			MusicBy: string(e.Music.ActorID),
		}}, true
	case *sim.AgentTicksPausedChanged:
		return WireFrame{Type: "agent_ticks_paused_changed", Data: agentTicksPausedChangedWireDTO{
			AgentTicksPaused: e.Paused,
		}}, true
	case *sim.NPCCreated:
		// Reuse AgentDTO so the frame is byte-identical to a per-NPC entry from
		// the /api/village/agents load the client already renders. A fresh actor
		// has no editor metadata yet (schedule/anchors/attributes all zero), so
		// only the render fields plus the backing VA slug are populated; the
		// sprite is resolved from the *Sprite the event carried (no catalog
		// lookup needed here). LLMAgent is omitempty, so an admin-created NPC
		// (no VA linked yet) omits the key exactly as before, while a visitor
		// carries salem-visitor the way his /agents entry does.
		return WireFrame{Type: "npc_created", Data: AgentDTO{
			ID:                string(e.ActorID),
			DisplayName:       e.DisplayName,
			Kind:              actorKindString(e.Kind),
			State:             string(sim.StateIdle),
			LLMAgent:          e.LLMAgent,
			X:                 e.X,
			Y:                 e.Y,
			Facing:            normalizeFacing(e.Facing),
			Sprite:            agentSpriteDTOFromSprite(e.Sprite),
			InsideStructureID: string(e.InsideStructureID),
			RoomSquare:        e.RoomSquare,
			FamiliarOf:        string(e.FamiliarOf),
		}}, true
	case *sim.ActorDeparted:
		// An actor left World.Actors — admin delete (DeleteActor) or visitor
		// cleanup both emit this. The client's remove_npc_by_id handler is
		// idempotent (a no-op if the sprite is already gone), so emitting for
		// both paths is safe and also closes the latent visitor-despawn gap
		// where the client sprite was never told to disappear.
		//
		// INVARIANT this relies on: every ActorDeparted emitter today removes a
		// client-rendered actor (NPC or visitor, both drawn via placed_npcs) that
		// remove_npc_by_id is the correct cleanup for. PCs also live in
		// placed_npcs, but no PC-departure path emits ActorDeparted today (see the
		// event doc — VisitorContext-nil is "reserved for future"). If a
		// non-rendered or PC departure path is ever added, this must gain a
		// kind/reason discriminator (or admin delete must emit a distinct
		// NPCDeleted event) so it doesn't broadcast their ids as npc_deleted.
		return WireFrame{Type: "npc_deleted", Data: npcDeletedWireDTO{ID: string(e.ActorID)}}, true
	case *sim.NPCDisplayNameChanged:
		return WireFrame{Type: "npc_display_name_changed", Data: npcDisplayNameChangedWireDTO{
			ID:          string(e.ActorID),
			DisplayName: e.DisplayName,
		}}, true
	case *sim.NPCAgentChanged:
		// "" unlinks — the client treats a null llm_memory_agent as remove-meta,
		// so an empty link marshals as JSON null (not "").
		return WireFrame{Type: "npc_agent_changed", Data: npcAgentChangedWireDTO{
			ID:       string(e.ActorID),
			LLMAgent: strPtrOrNil(e.LLMAgent),
		}}, true
	case *sim.NPCHomeStructureChanged:
		return WireFrame{Type: "npc_home_structure_changed", Data: npcHomeStructureChangedWireDTO{
			ID:              string(e.ActorID),
			HomeStructureID: strPtrOrNil(e.StructureID),
		}}, true
	case *sim.NPCWorkStructureChanged:
		return WireFrame{Type: "npc_work_structure_changed", Data: npcWorkStructureChangedWireDTO{
			ID:              string(e.ActorID),
			WorkStructureID: strPtrOrNil(e.StructureID),
		}}, true
	case *sim.NPCScheduleChanged:
		// Nil bounds marshal as null — the client reads that as "inherit
		// dawn/dusk". lateness_window_minutes is intentionally absent (ZBBS-HOME-309
		// moved staggering to the global shift_lateness_window_minutes setting); the
		// client defaults the field to 0 when missing.
		return WireFrame{Type: "npc_schedule_changed", Data: npcScheduleChangedWireDTO{
			ID:               string(e.ActorID),
			ScheduleStartMin: e.ScheduleStartMin,
			ScheduleEndMin:   e.ScheduleEndMin,
		}}, true
	case *sim.NPCSpriteChanged:
		return WireFrame{Type: "npc_sprite_changed", Data: npcSpriteChangedWireDTO{
			ID:     string(e.ActorID),
			Sprite: agentSpriteDTOFromSprite(e.Sprite),
		}}, true
	case *sim.NPCAttributesChanged:
		// Copy + coerce nil→[] so the frame is always a JSON array, never null
		// (same boundary discipline as village_object_tags_updated above).
		attrs := append([]string(nil), e.Attributes...)
		if attrs == nil {
			attrs = []string{}
		}
		return WireFrame{Type: "npc_attributes_changed", Data: npcAttributesChangedWireDTO{
			ID:         string(e.ActorID),
			Attributes: attrs,
		}}, true
	case *sim.NPCNeedsChanged:
		// Full post-change triple (not a delta); the client's
		// apply_npc_needs_changed patches each meta and refreshes the editor
		// readout. See World.emitNeedsDeltas for the change-detection source.
		return WireFrame{Type: "npc_needs_changed", Data: npcNeedsChangedWireDTO{
			ID:        string(e.ActorID),
			Hunger:    e.Hunger,
			Thirst:    e.Thirst,
			Tiredness: e.Tiredness,
		}}, true
	case *sim.NPCDormancyChanged:
		// state is "sleeping"/"resting" while dormant (client shows a Zzz marker +
		// dims the sprite) or "" when the NPC woke (clear). Same dormancy vocabulary
		// AgentDTO.State sends on the REST snapshot. See World.emitDormancyDeltas.
		return WireFrame{Type: "npc_dormancy_changed", Data: npcDormancyChangedWireDTO{
			ID:    string(e.ActorID),
			State: e.State,
		}}, true
	case *sim.NPCCoinsChanged:
		// Full post-change balance (not a delta); the client's
		// apply_npc_coins_changed patches the coins meta and refreshes the editor
		// villager-row readout. See World.emitCoinsDeltas for the change-detection
		// source.
		return WireFrame{Type: "npc_coins_changed", Data: npcCoinsChangedWireDTO{
			ID:    string(e.ActorID),
			Coins: e.Coins,
		}}, true
	case *sim.NPCAppearanceChanged:
		return WireFrame{Type: "npc_appearance_changed", Data: npcAppearanceChangedWireDTO{
			ID:          string(e.ActorID),
			WorkClothes: e.Appearance.WorkClothes,
			ClothesWear: int(e.Appearance.Clothes),
			Making:      string(e.Appearance.Making),
		}}, true
	case *sim.PayOfferReceived:
		return WireFrame{Type: "pay_offer", Data: payOfferWireDTO{
			Lines:      payLineWireDTOs(e.Lines),
			LedgerID:   uint64(e.LedgerID),
			BuyerID:    string(e.BuyerID),
			SellerID:   string(e.SellerID),
			Item:       string(e.ItemKind),
			Qty:        e.QtyPerConsumer,
			Goods:      e.Goods,
			Amount:     e.Amount,
			PayItems:   payItemWireDTOs(e.PayItems),
			Payment:    e.Payment,
			ConsumeNow: e.ConsumeNow,
			HuddleID:   string(e.HuddleID),
			SceneID:    string(e.SceneID),
			At:         e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.PayCountered:
		return WireFrame{Type: "pay_countered", Data: payCounteredWireDTO{
			Lines:          payLineWireDTOs(e.Lines),
			Goods:          e.Goods,
			LedgerID:       uint64(e.ParentID),
			BuyerID:        string(e.BuyerID),
			SellerID:       string(e.SellerID),
			Item:           string(e.ItemKind),
			Qty:            e.QtyPerConsumer,
			OriginalAmount: e.OriginalAmount,
			CounterAmount:  e.CounterAmount,
			payTermsDTO: payTermsDTO{
				OriginalPayItems: payItemWireDTOs(e.OriginalPayItems),
				OriginalPayment:  e.OriginalPayment,
				CounterPayItems:  payItemWireDTOs(e.CounterPayItems),
				CounterPayment:   e.CounterPayment,
			},
			Message:  e.Message,
			HuddleID: string(e.HuddleID),
			SceneID:  string(e.SceneID),
			At:       e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.PayWithItemResolved:
		// A gift to a player has its own line (GiftReceivedNarrated). The client would
		// word this frame as "0 coins for an item" (LLM-1418).
		if e.GivenAtOnce {
			return WireFrame{}, false
		}
		return WireFrame{Type: "pay_resolved", Data: payResolvedWireDTO{
			LedgerID:       uint64(e.LedgerID),
			BuyerID:        string(e.BuyerID),
			SellerID:       string(e.SellerID),
			Item:           string(e.ItemKind),
			Qty:            e.QtyPerConsumer,
			Lines:          payLineWireDTOs(e.Lines),
			Goods:          e.Goods,
			Amount:         e.Amount,
			PayItems:       payItemWireDTOs(e.PayItems),
			Payment:        e.Payment,
			ConsumeNow:     e.ConsumeNow,
			ConsumerIDs:    saleConsumerWireIDs(e.BuyerID, e.ConsumerIDs),
			StillToCome:    e.StillToCome,
			TerminalState:  string(e.TerminalState),
			BuyerTookQuote: e.BuyerTookQuote,
			Message:        e.Message,
			HuddleID:       string(e.HuddleID),
			SceneID:        string(e.SceneID),
			At:             e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.DwellStarted:
		// LLM-758: someone sat down to a meal that takes time (stew,
		// porridge) — the room window keeps the dish on their table until the
		// meal ends. Every DwellStarted is item-source.
		return WireFrame{Type: "npc_meal_started", Data: mealStartedWireDTO{
			ID:          string(e.ActorID),
			Item:        string(e.Kind),
			StructureID: string(e.StructureID),
			Credits:     len(e.Credits),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.SourceDwellStarted:
		// LLM-1569: still thirsty after the first drink at a well, they go on
		// drinking there. A rest is not sent: the client seats anyone who stands
		// at a rest spot.
		if e.Attribute != "thirst" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "npc_drinking_started", Data: drinkingWireDTO{
			ID:       string(e.ActorID),
			ObjectID: string(e.ObjectID),
			At:       e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.DwellEnded:
		// An object-source dwell (resting under a tree, drinking at a well) has
		// no dish to clear; the drinking one ends the drinker's trips to the well.
		if e.Source == sim.DwellSourceObject && e.Attribute == "thirst" {
			return WireFrame{Type: "npc_drinking_ended", Data: drinkingWireDTO{
				ID:       string(e.ActorID),
				ObjectID: string(e.ObjectID),
				At:       e.At.UTC().Format(time.RFC3339),
			}}, true
		}
		if e.Source != sim.DwellSourceItem {
			return WireFrame{}, false
		}
		return WireFrame{Type: "npc_meal_ended", Data: mealEndedWireDTO{
			ID:          string(e.ActorID),
			Item:        string(e.Kind),
			StructureID: string(e.ObjectID),
			Reason:      e.Reason.String(),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.HearthChanged:
		// LLM-1224: a hearth stoked. Every viewer draws the smoke, so the
		// frame is not login-scoped. Burning down on the clock sends nothing;
		// the client stops the smoke at lit_until.
		return WireFrame{Type: "object_hearth_changed", Data: hearthChangedWireDTO{
			ID:       string(e.ObjectID),
			LitUntil: lanternLitUntilWire(e.LitUntil, e.At),
			At:       e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.HomeFireChanged:
		// LLM-1581: a home's fire is out for want of wood, or can burn again. Every
		// viewer draws the smoke and the light, so the frame is not login-scoped.
		return WireFrame{Type: "home_fire_changed", Data: homeFireChangedWireDTO{
			ID:  string(e.ObjectID),
			Out: e.Out,
			At:  e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.LanternChanged:
		// LLM-846: a lantern lit or put out. Every viewer draws the light, so
		// the frame is not login-scoped. Burning out on the clock sends
		// nothing; the client removes the light at lit_until.
		return WireFrame{Type: "npc_lantern_changed", Data: lanternChangedWireDTO{
			ID:       string(e.ActorID),
			LitUntil: lanternLitUntilWire(e.LitUntil, e.At),
			At:       e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.PCSleepStarted:
		return WireFrame{Type: "pc_sleep_started", Data: pcSleepStartedWireDTO{
			ActorID: string(e.ActorID),
			WakeAt:  e.WakeAt.UTC().Format(time.RFC3339),
			At:      e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.PCSleepEnded:
		return WireFrame{Type: "pc_sleep_ended", Data: pcSleepEndedWireDTO{
			ActorID: string(e.ActorID),
			Reason:  e.Reason,
			At:      e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.ClientTrigger:
		// LLM-881: a client-only effect for ONE player, sent only to the sockets
		// of the login stamped on the event.
		detail := e.Detail
		if len(detail) == 0 {
			detail = []byte("{}")
		}
		return onlyFor(e.ActorID, WireFrame{Type: "client_trigger", Target: e.Login, Data: clientTriggerWireDTO{
			Kind:   e.Kind,
			Detail: detail,
		}}), true
	case *sim.StoryChanged:
		// LLM-892: a player's whole story view, to that player's sockets only.
		return onlyFor(e.ActorID, WireFrame{Type: "story_changed", Target: e.Login, Data: storyWire(e.View)}), true
	case *sim.AttentionChanged:
		// LLM-1642: a player's list "For your attention", to that player's sockets only.
		return onlyFor(e.ActorID, WireFrame{Type: "attention_changed", Target: e.Login, Data: attentionWire(e.View)}), true
	case *sim.CoordinatorChanged:
		// LLM-1638: this admin's panel about the coordinator should ask again.
		return onlyFor(e.ActorID, WireFrame{Type: "coordinator_changed", Target: e.Login}), true
	case *sim.GuestCalled:
		// LLM-1638: the fog comes for this player, who is a guest here. Nobody else sees it.
		return onlyFor(e.ActorID, WireFrame{Type: "guest_called", Target: e.Login, Data: guestCalledWireDTO{
			fogDTO(e.Fog), guestHomeWireDTO{e.Village, e.Address},
		}}), true
	case *sim.GuestWentHome:
		return onlyFor(e.ActorID, WireFrame{Type: "guest_home", Target: e.Login, Data: guestHomeWireDTO{e.Village, e.Address}}), true
	case *sim.PCIdlePromptShown:
		// LLM-466: this PC's client has gone an hour without input, so it no
		// longer counts as an audience. The client raises the candle overlay; a
		// click POSTs /pc/attend.
		return onlyFor(e.ActorID, WireFrame{Type: "pc_idle_prompt", Data: pcIdlePromptWireDTO{
			ActorID: string(e.ActorID),
			At:      e.At.UTC().Format(time.RFC3339),
		}}), true
	case *sim.PCIdlePromptCleared:
		return onlyFor(e.ActorID, WireFrame{Type: "pc_idle_prompt_cleared", Data: pcIdlePromptWireDTO{
			ActorID: string(e.ActorID),
			At:      e.At.UTC().Format(time.RFC3339),
		}}), true
	case *sim.PCRelocatedToCommon:
		if e.Text == "" {
			// No narration line (empty pool) — drop rather than send a room_event
			// the client would discard for empty text. Emitters also skip emit on
			// empty text; this is the belt-and-suspenders so a blank frame can
			// never reach the client regardless of emit site.
			return WireFrame{}, false
		}
		// A PC was moved from a private room to its structure's common room by
		// the lodging day-cycle (checkout eviction or morning descent). Surfaced
		// as a private room_event narration — the client's _on_room_event matches
		// it to its own PC by actor_id and renders the brown-panel line. actor_name
		// is "" (the engine convention for second-person felt narration: there is
		// no speaker, just a line addressed to the PC); kind is the relocation
		// reason. private=true makes the client bypass room-scope filtering, so the
		// line lands even though the PC's loaded scope is mid-change.
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   "",
			Kind:        e.Reason,
			Text:        e.Text,
			Private:     true,
			StructureID: string(e.StructureID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.ActorArrivalNarrated:
		// ZBBS-WORK-422: observer-facing "X arrives at Y" line for co-present PCs,
		// rendered by the talk panel's _on_room_event as a narration line. NON-private
		// + structure-scoped: the engine emits this only for a public-scope arrival,
		// so the client's structure filter delivers it to co-present common-room PCs
		// (no room_id needed — public scope is room_id=""). actor_name satisfies the
		// client's non-private non-empty-actor guard; the narration render shows Text.
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   e.ActorName,
			Kind:        "peer_arrival",
			Text:        e.Text,
			Private:     false,
			StructureID: string(e.StructureID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.ActorRepairNarrated:
		// LLM-354: observer-facing "X is mending the Y" line for co-present PCs,
		// rendered by the talk panel's _on_room_event as a narration line (any kind
		// that isn't a known speech kind falls through to the narration style, so
		// `peer_repair` needs no client patch). NON-private + structure-scoped: the
		// engine emits this only for a public-scope mend, so the client's structure
		// filter delivers it to co-present common-room PCs (no room_id needed —
		// public scope is room_id=""). actor_name satisfies the client's non-private
		// non-empty-actor guard; the narration render shows Text.
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   e.ActorName,
			Kind:        "peer_repair",
			Text:        e.Text,
			Private:     false,
			StructureID: string(e.StructureID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.SourceActivityStarted:
		// LLM-441: surface a player-observable in-flight source activity (a keeper
		// mending / stoking, a forager gathering) so the Godot actor tooltip reads
		// "Mending the <place>" / "Tending the fire" / "Gathering" — the player-facing
		// counterpart to the LLM-440 co-presence prompt annotation. Gated to the
		// rendered kinds (renderedSourceActivityKind). Refresh (eat/drink at a
		// source) rides too since LLM-719, for the drink and pick animations; the
		// client reads eat vs drink off the object's refresh rows. SourceName is stamped on the event at emit; only repair
		// uses it (stoke/harvest render place-less), but it rides along uniformly. The
		// line clears on the matching Completed / Cancelled below.
		if !renderedSourceActivityKind(e.Kind) {
			return WireFrame{}, false
		}
		dto := sourceActivityChangedWireDTO{
			ID:         string(e.ActorID),
			Kind:       string(e.Kind),
			SourceName: e.SourceName,
			ObjectID:   string(e.ObjectID),
			AnimalID:   string(e.AnimalID),
			Beat:       e.Beat,
		}
		if e.Target != nil {
			dto.Target = &campTargetWireDTO{X: e.Target.X, Y: e.Target.Y}
		}
		return WireFrame{Type: "npc_source_activity_changed", Data: dto}, true
	case *sim.SourceActivityCompleted:
		// Clear the tooltip busy line when the window closes on its own. Same gate.
		// An empty kind is the client's idle signal. A PC's auto-repeat bite
		// (Continues) is not the end: the next window's Started follows at once and
		// keeps the actor busy, so no clear goes out between bites (one would drop
		// the eating animation to idle for a frame per bite).
		if !renderedSourceActivityKind(e.Kind) || e.Continues {
			return WireFrame{}, false
		}
		return WireFrame{Type: "npc_source_activity_changed", Data: sourceActivityChangedWireDTO{
			ID: string(e.ActorID),
		}}, true
	case *sim.LivestockFed:
		// LLM-797: an animal was fed — by a player's click or an NPC at the end
		// of a milking. The client moos when the animal is on screen.
		return WireFrame{Type: "livestock_fed", Data: livestockFedWireDTO{
			ID: string(e.AnimalID),
		}}, true
	case *sim.OuthouseUsed:
		// LLM-806: a player went into an outhouse. Every client hides them for
		// the stay and plays the outhouse sounds at the outhouse.
		return WireFrame{Type: "outhouse_used", Data: outhouseUsedWireDTO{
			ObjectID: string(e.ObjectID),
			ActorID:  string(e.ActorID),
			Seconds:  e.Stay.Seconds(),
		}}, true
	case *sim.SourceActivityCancelled:
		// Clear on abandonment (today: a committed move off the source). Same gate.
		if !renderedSourceActivityKind(e.Kind) {
			return WireFrame{}, false
		}
		return WireFrame{Type: "npc_source_activity_changed", Data: sourceActivityChangedWireDTO{
			ID: string(e.ActorID),
		}}, true
	case *sim.ActorDepartureNarrated:
		// Departure twin of ActorArrivalNarrated: observer-facing "X leaves Y" line
		// for co-present PCs, rendered by the talk panel's _on_room_event as a narration
		// line. NON-private + structure-scoped, emitted only for a public-scope
		// departure, so the client's structure filter delivers it to co-present
		// common-room PCs (no room_id needed — public scope is room_id="").
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   e.ActorName,
			Kind:        "peer_departure",
			Text:        e.Text,
			Private:     false,
			StructureID: string(e.StructureID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.ObjectConditionNarrated:
		// LLM-654: a PC walked up to a broken well — the same private,
		// speaker-less carrier as stall_condition. structure_id carries the well's
		// object id (private frames skip the room filter), which the client uses
		// to float the thought over the well. repair carries the terms for the
		// repair dialog (LLM-690).
		if e.Text == "" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   "",
			Kind:        "object_condition",
			Text:        e.Text,
			Private:     true,
			StructureID: string(e.ObjectID),
			At:          e.At.UTC().Format(time.RFC3339),
			Repair:      repairOfferWire(e.Offer),
			WalkedTo:    string(e.WalkedTo),
		}}, true
	case *sim.PCRepairNarrated:
		// LLM-690: the player's own repair landed — the same private carrier as
		// object_condition, structure_id the mended object's id.
		if e.Text == "" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   "",
			Kind:        "repair_done",
			Text:        e.Text,
			Private:     true,
			StructureID: string(e.ObjectID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.StallConditionNarrated:
		// LLM-118: a PC walked up to a worn market stall — a second-person felt
		// atmosphere line ("The market stall here looks worn…"). PRIVATE +
		// actor-scoped (actor_name "" — no speaker, addressed to the PC), the same
		// carrier as the sleep / lodging narrations, so the client's _on_room_event
		// matches it to its own PC by actor_id and renders the brown-panel line.
		if e.Text == "" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   "",
			Kind:        "stall_condition",
			Text:        e.Text,
			Private:     true,
			StructureID: string(e.StructureID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.PCOmenNarrated:
		// LLM-845: an omen happened to the player — the scene, second person,
		// as the record of what the story popup shows. PRIVATE + actor-scoped,
		// the stall_condition carrier; no structure (it may happen outdoors).
		if e.Text == "" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:   string(e.ActorID),
			ActorName: "",
			Kind:      "omen",
			Text:      e.Text,
			Private:   true,
			At:        e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.KnockUnansweredNarrated:
		// LLM-784: the player's knock went unanswered — told on arrival, after
		// the knock. PRIVATE + actor-scoped, the stall_condition carrier; the
		// client also floats it over the house (spawn_structure_bubble).
		if e.Text == "" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			ActorName:   "",
			Kind:        "knock_unanswered",
			Text:        e.Text,
			Private:     true,
			StructureID: string(e.StructureID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.DoorNoteLeft:
		// LLM-19: the author's note is on the door — PRIVATE + actor-scoped,
		// like knock_unanswered, and floated over the house.
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID:     string(e.ActorID),
			Kind:        "note_left",
			Text:        e.Text,
			Private:     true,
			StructureID: string(e.StructureID),
			At:          e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.CourtNewsNarrated:
		// LLM-1329: word from the court for one player: the floor is open, a ruling, coins
		// that moved by its order. PRIVATE + actor-scoped, the stall_condition carrier; no
		// structure, because it also reaches a player who is somewhere else.
		if e.Text == "" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID: string(e.ActorID),
			Kind:    "court",
			Text:    e.Text,
			Private: true,
			At:      e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.GiftReceivedNarrated:
		// LLM-1418: a villager gave the player goods. PRIVATE + actor-scoped, the
		// stall_condition carrier. The pack itself is on the client's next pc/me poll.
		if e.Text == "" {
			return WireFrame{}, false
		}
		return WireFrame{Type: "room_event", Data: roomEventWireDTO{
			ActorID: string(e.ActorID),
			Kind:    "gift",
			Text:    e.Text,
			Private: true,
			At:      e.At.UTC().Format(time.RFC3339),
		}}, true
	case *sim.DoorNotePinned:
		// LLM-19: a door gained or lost its unread note. No text — broadcast.
		return WireFrame{Type: "door_note_changed", Data: doorNoteChangedWireDTO{
			ID:      string(e.StructureID),
			HasNote: e.HasNote,
		}}, true
	case *sim.AssetDoorOffsetChanged:
		// LLM-263: an admin dragged the editor's door marker. x/y are the new tile
		// offset from the asset anchor, or null when the door was cleared — the
		// client's _on_asset_door_updated patches the catalog and refreshes the
		// marker if the asset is selected. Pointers (no omitempty) so a cleared
		// door marshals x/y as JSON null, which the client reads as "unset".
		return WireFrame{Type: "asset_door_updated", Data: assetDoorUpdatedWireDTO{
			AssetID: string(e.AssetID),
			X:       e.X,
			Y:       e.Y,
		}}, true
	case *sim.AssetFootprintChanged:
		return WireFrame{Type: "asset_footprint_updated", Data: assetFootprintUpdatedWireDTO{
			AssetID: string(e.AssetID),
			Left:    e.Left,
			Right:   e.Right,
			Top:     e.Top,
			Bottom:  e.Bottom,
		}}, true
	case *sim.TerrainChanged:
		return WireFrame{Type: "terrain_updated", Data: terrainUpdatedWireDTO{Version: e.Version}}, true
	case *sim.AssetStandOffsetChanged:
		// Twin of asset_door_updated for the orange stand marker (the render offset
		// for NPCs inside a visible_when_inside structure). x/y null = cleared; the
		// client's _on_asset_stand_updated repositions any currently-inside NPC.
		return WireFrame{Type: "asset_stand_updated", Data: assetStandUpdatedWireDTO{
			AssetID: string(e.AssetID),
			X:       e.X,
			Y:       e.Y,
		}}, true
	case *sim.AssetVisibleWhenInsideChanged:
		// LLM-516: an admin toggled the per-asset visible-when-inside flag. The
		// client's _on_asset_visible_when_inside_updated patches the catalog and
		// flips any currently-inside NPC of this asset's structures on/off.
		return WireFrame{Type: "asset_visible_when_inside_updated", Data: assetVisibleWhenInsideUpdatedWireDTO{
			AssetID:           string(e.AssetID),
			VisibleWhenInside: e.VisibleWhenInside,
		}}, true
	case *sim.AssetStateTagsChanged:
		// LLM-517: an admin added/removed a tag on one of the asset's states. tags is
		// the full post-mutation set; the client replaces its catalog copy for that
		// state (event_client.gd _on asset_state_tags_updated → Catalog).
		return WireFrame{Type: "asset_state_tags_updated", Data: assetStateTagsUpdatedWireDTO{
			AssetID: string(e.AssetID),
			State:   e.State,
			Tags:    e.Tags,
		}}, true
	default:
		return WireFrame{}, false
	}
}

// terrainUpdatedWireDTO is the terrain_updated frame payload (LLM-1489). It does not
// carry the land: a client that has another version loads it again.
type terrainUpdatedWireDTO struct {
	Version string `json:"version"`
}

// pcNeedsChangedWireDTO is the pc_needs_changed frame payload (LLM-56): the PC
// whose needs changed and its full post-bite need snapshot (hunger/thirst/
// tiredness). The client matches ActorID against its own PC and feeds Needs
// straight into top_bar.set_needs, so a bite ticks the HUD without waiting on
// the ~10s /pc/me poll.
// clientTriggerWireDTO is the client_trigger frame (LLM-881): which client-only
// effect to run and its detail object. Sent only to the target player.
type clientTriggerWireDTO struct {
	Kind   string          `json:"kind"`
	Detail json.RawMessage `json:"detail"`
}

type pcNeedsChangedWireDTO struct {
	ActorID string         `json:"actor_id"`
	Needs   map[string]int `json:"needs"`
}

// walkWireDTO is the npc_walking payload — the engine's full cost-weighted tile
// path (roads preferred, buildings avoided), which the client follows tile by
// tile. Path is in TILE coordinates (matching AgentDTO's tile x/y convention);
// the client converts to world-pixels with the pad/tile_size it already gets
// from the terrain DTO. Path[0] is the walk start, Path[len-1] the resolved
// goal. dest_kind is structure_enter | structure_visit | object_visit | position.
// structure_id is present for the structure kinds; object_id is present for
// object_visit (ZBBS-WORK-351). attempt_id correlates with the npc_arrived /
// npc_move_stopped that conclude this walk; a fresh attempt_id for the same
// actor supersedes any earlier in-flight walk.
type walkWireDTO struct {
	ID          string         `json:"id"`
	Path        []tilePointDTO `json:"path"`
	DestKind    string         `json:"dest_kind"`
	StructureID string         `json:"structure_id,omitempty"`
	ObjectID    string         `json:"object_id,omitempty"`
	AttemptID   uint64         `json:"attempt_id"`
}

// tilePointDTO is a single tile waypoint in a walk path.
type tilePointDTO struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func tilePath(path []sim.GridPoint) []tilePointDTO {
	out := make([]tilePointDTO, len(path))
	for i, p := range path {
		out[i] = tilePointDTO{X: p.X, Y: p.Y}
	}
	return out
}

// wayChangedWireDTO is the npc_way_changed payload — a walk under way that goes on
// by another path (LLM-1583). Path is as in walkWireDTO and begins on the tile the
// actor stands on; that one tile alone means that they wait there. attempt_id is the
// walk's own: the client goes over from where it draws the actor, with no jump.
type wayChangedWireDTO struct {
	ID        string         `json:"id"`
	Path      []tilePointDTO `json:"path"`
	AttemptID uint64         `json:"attempt_id"`
}

// arrivedWireDTO is the npc_arrived payload — the authoritative end of a walk.
// The client snaps the actor to (x, y) and goes idle regardless of where its
// local nav reached. structure_id is the structure the actor ended inside (empty
// for a bare position or a visitor slot). No facing — the client derives it from
// its movement delta, falling back to last-known.
type arrivedWireDTO struct {
	ID          string `json:"id"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	StructureID string `json:"structure_id,omitempty"`
	AttemptID   uint64 `json:"attempt_id"`
}

// moveStoppedWireDTO is the npc_move_stopped payload — an accepted walk that
// failed to reach its goal (blocked | unreachable | invalidated). The client
// stops its local nav and snaps to (x, y). Distinct from npc_arrived so a viewer
// doesn't render an arrival that never happened.
type moveStoppedWireDTO struct {
	ID        string `json:"id"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Reason    string `json:"reason"`
	AttemptID uint64 `json:"attempt_id"`
}

// insideChangedWireDTO is the npc_inside_changed payload — an actor's
// inside-a-structure state flipped. The client (apply_npc_inside_change)
// re-derives sprite visibility (plain houses hide; see-through stalls stay
// visible) and the behind-the-counter stand offset from it. inside is sent
// explicitly; inside_structure_id is omitted when outdoors (the client reads a
// missing value as ""). x/y are the actor's tile at the flip; the
// client snaps the sprite to it before changing visibility so a not-yet-rendered
// walk doesn't strand it at a stale spot (ZBBS-HOME-464). Restores the v1
// broadcast the rewrite dropped (ZBBS-WORK-373).
type insideChangedWireDTO struct {
	ID                string `json:"id"`
	Inside            bool   `json:"inside"`
	InsideStructureID string `json:"inside_structure_id,omitempty"`
	X                 int    `json:"x"`
	Y                 int    `json:"y"`
	// RoomSquare: where they were placed in the room entered, as [x, y] (LLM-768);
	// absent leaving, asleep, or for a structure without a floor plan.
	RoomSquare *roomlayout.Square `json:"room_square,omitempty"`
}

// roomSquareChangedWireDTO is the npc_room_square_changed payload (LLM-768): an
// actor's square in a room changed without an inside flip — given up on going
// to sleep (square absent), taken again on waking, or walked to (a player's
// tap, with the path walked).
//
// Room names the room of the structure they are in now (LLM-801): absent for
// the common room, else "hall", "bedroom_2", … — a change of room comes on this
// frame too, square or none.
type roomSquareChangedWireDTO struct {
	ID          string             `json:"id"`
	StructureID string             `json:"structure_id,omitempty"`
	Room        string             `json:"room,omitempty"`
	Square      *roomlayout.Square `json:"square,omitempty"`
	// Path: the squares walked, both ends included, when they walked there.
	Path []roomlayout.Square `json:"path,omitempty"`
	// Chore: the work they are at there (LLM-1208); absent for none.
	Chore string `json:"chore,omitempty"`
}

// spokeWireDTO is the npc_spoke payload — one utterance the client renders as a
// speech bubble over the speaker. id is the speaker's actor id (the client
// resolves the display name + position from its agent roster). huddle_id scopes
// the conversation; recipient_ids is the huddle audience at commit time (empty
// when speaking to no one — a valid v2 state). speech_id (= the event id) lets a
// client correlate its own optimistic bubble with this authoritative event and
// dedupe. No x/y — v2 speech is huddle-scoped, not proximity-based (unlike v1).
//
// mentions + mention_prices are the structured offer hints (ZBBS-HOME-408):
// the item kinds a vendor speaks of and their unit price in coins, for the Pay
// box's list. Both are absent when the line names no goods.
type spokeWireDTO struct {
	ID            string         `json:"id"`
	HuddleID      string         `json:"huddle_id,omitempty"`
	RecipientIDs  []string       `json:"recipient_ids"`
	Text          string         `json:"text"`
	Mentions      []string       `json:"mentions,omitempty"`
	MentionPrices map[string]int `json:"mention_prices,omitempty"`
	SpeechID      uint64         `json:"speech_id"`
	At            string         `json:"at"`
}

// phaseChangedWireDTO is the world_phase_changed payload — the day/night
// boundary. phase is the post-transition phase ("day" | "night", matching the
// world DTO's phase token); the client flips its global lighting on receipt
// (event_client.gd _on_world_phase_changed → world.set_phase). Idempotent
// re-applies (admin force-phase to the current phase) still emit with the same
// value, which the client treats as a harmless no-op set. The bulk per-object
// lamp flips the transition schedules surface separately as object_state_changed
// frames, so this carries only the scalar phase.
type phaseChangedWireDTO struct {
	Phase string `json:"phase"`
	// Forced marks an operator force-phase (admin panel / umbilical). The
	// client renders it with a short tween so the button visibly responds;
	// scheduled dawn/dusk transitions (forced absent/false) keep the
	// hour-long sunset pace (LLM-578). Additive — old clients ignore it.
	Forced bool `json:"forced,omitempty"`
}

// weatherChangedWireDTO is the weather_changed payload — the storm boundary
// (LLM-117). weather is the post-transition value ("clear" | "storm", matching
// the world DTO's weather token); the client raises / tweens out the storm FX
// layer on receipt (event_client.gd _on_world_weather_changed → world.set_weather).
// at is the RFC3339 instant the change landed (carried for parity with the
// event; the client uses only weather). A client connecting / reconnecting
// mid-storm renders the storm from the world DTO's weather field instead of this
// frame, so the two share the same token vocabulary.
type weatherChangedWireDTO struct {
	Weather string    `json:"weather"`
	At      time.Time `json:"at"`
}

// objectConditionChangedWireDTO is the object_condition_changed payload: a worn
// business's new look (sim.BusinessCondition), "" when it is sound again.
type objectConditionChangedWireDTO struct {
	ID        string `json:"id"`
	Condition string `json:"condition"`
}

// objectStateChangedWireDTO is the object_state_changed payload — one placed
// object's CurrentState flipped (e.g. a streetlamp unlit→lit at dusk, a
// noticeboard gaining authored content). id is the village object id; state is
// the new state name, which the client resolves against the asset catalog to
// swap the sprite + light (event_client.gd _on_object_state_changed). The
// previous state is not carried — the client renders the new state outright.
type objectStateChangedWireDTO struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// damageNewsChangedWireDTO is the damage_news_changed payload (LLM-654): the
// town's broken-things news changed — a well broke or was mended, or the chest
// crossed the line where it can pay the bounty — or the magistrates' notices
// changed (LLM-706: a case filed, ruled, or a ruling's notice days ran out). The
// sprite change rides object_state_changed and the boards
// noticeboard_content_changed as usual; this frame tells the client to refresh
// the ticker's damaged and court lines from the world read. Additive — no
// contract_version bump.
type damageNewsChangedWireDTO struct {
	At string `json:"at"`
}

// noticeboardContentChangedWireDTO is the noticeboard_content_changed payload —
// a board's authored prose was (re)written (ZBBS-HOME-293, the live-update
// fast-follow to HOME-291's ObjectDTO read fields). id is the village object id;
// content_text is the new line; content_posted_at is when it landed (RFC3339).
// The client patches the object's content meta and refreshes an open content
// modal in place instead of waiting for the next full objects fetch. The fields
// mirror ObjectDTO.content_text / content_posted_at / content_pinned so the client
// reuses one apply path. Additive — no contract_version bump.
type noticeboardContentChangedWireDTO struct {
	ID              string    `json:"id"`
	ContentText     string    `json:"content_text"`
	ContentPostedAt time.Time `json:"content_posted_at"`
	ContentPinned   int       `json:"content_pinned"`
}

// doorNoteChangedWireDTO is the door_note_changed payload (LLM-19): whether
// the structure id now has an unread note on its door.
type doorNoteChangedWireDTO struct {
	ID      string `json:"id"`
	HasNote bool   `json:"has_note"`
}

// objectMovedWireDTO is the object_moved payload — a placed object repositioned
// by an admin. id is the village object id; x / y are the new absolute
// world-pixel anchor (matching ObjectDTO's float coordinate space, NOT the
// integer tile space agents use). The client moves the rendered object to
// (x, y); an event for an object the client doesn't know is ignored client-side.
type objectMovedWireDTO struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// objectDeletedWireDTO is the object_deleted payload — a placed object removed
// by an admin (or cascade-removed as an overlay attached to a deleted object).
// id is the village object id; the client removes the rendered object. An event
// for an object the client doesn't know is ignored client-side.
type objectDeletedWireDTO struct {
	ID string `json:"id"`
}

// objectCreatedWireDTO is the object_created payload — a placed object created
// by an admin via the editor. Carries the fields the client's _place_object
// reads to render the new object; absent metadata (owner, display_name, tags)
// defaults client-side. attached_to is omitted (→ client null) for a root
// placement. The placing client dedupes this against its optimistic node by id.
type objectCreatedWireDTO struct {
	ID           string  `json:"id"`
	AssetID      string  `json:"asset_id"`
	CurrentState string  `json:"current_state"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	PlacedBy     string  `json:"placed_by,omitempty"`
	EntryPolicy  string  `json:"entry_policy,omitempty"`
	AttachedTo   string  `json:"attached_to,omitempty"`
}

// objectsCreatedWireDTO is the objects_created payload: many new objects in one frame, each as
// in GET /objects (LLM-1635).
type objectsCreatedWireDTO struct {
	Objects []ObjectDTO `json:"objects"`
}

// objectsChangedWireDTO is the objects_changed payload: object_state_changed and
// village_object_tags_updated of many objects in one frame.
type objectsChangedWireDTO struct {
	Objects []changedObjectWireDTO `json:"objects"`
}

type changedObjectWireDTO struct {
	ID    string   `json:"id"`
	State string   `json:"state"`
	Tags  []string `json:"tags"`
	*changedPlaceWireDTO
}

// changedPlaceWireDTO has the fields of object_moved and of object_loiter_offset_changed, and the
// owner as in GET /objects. An object that has only a new state or tags comes without them (a nil embedded pointer is left out).
type changedPlaceWireDTO struct {
	Owner                  string  `json:"owner"`
	X                      float64 `json:"x"`
	Y                      float64 `json:"y"`
	LoiterOffsetX          *int    `json:"loiter_offset_x"`
	LoiterOffsetY          *int    `json:"loiter_offset_y"`
	EffectiveLoiterOffsetX int     `json:"effective_loiter_offset_x"`
	EffectiveLoiterOffsetY int     `json:"effective_loiter_offset_y"`
}

// objectsDeletedWireDTO is the objects_deleted payload.
type objectsDeletedWireDTO struct {
	IDs []string `json:"ids"`
}

// objectPromotedToStructureWireDTO is the object_promoted_to_structure payload —
// a placed object that just became a Structure (LLM-250). Only the id ships: the
// single client-visible change is ObjectDTO.has_interior false → true, which the
// client re-derives from the id alone.
//
// The structure's display_name and tags are deliberately OMITTED. A structure's
// display_name is a different field from the village object's (promotion may
// resolve the structure name off the asset catalog without ever touching the
// object's own name), and object tags live on the village_object, not the
// Structure. Shipping either would invite the client to write the wrong field.
type objectPromotedToStructureWireDTO struct {
	ID string `json:"id"`
}

// objectDisplayNameChangedWireDTO is the object_display_name_changed payload — a
// placed object's display-name override edited by an admin. id is the village
// object id (keyed on id, matching ObjectDTO and the rest of the object_* frames);
// display_name is the new name, or "" when the override was cleared (the client
// falls back to the catalog name). ZBBS-HOME-283.
type objectDisplayNameChangedWireDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

// zoomSettingsChangedWireDTO is the zoom_settings_changed payload — the
// post-change camera floors after an admin saves them (ZBBS-WORK-363). Keys
// match the public /world DTO + what the client's apply_zoom_floor_from_config
// reads, so the client reloads whichever floor applies to its role live.
type zoomSettingsChangedWireDTO struct {
	ZoomMinAdmin   float64 `json:"zoom_min_admin"`
	ZoomMinRegular float64 `json:"zoom_min_regular"`
}

// snowTierChangedWireDTO is the snow_tier_changed payload (LLM-850).
type snowTierChangedWireDTO struct {
	SnowTier string `json:"snow_tier"`
}

// musicChangedWireDTO is the music_changed payload (LLM-1205).
type musicChangedWireDTO struct {
	MusicAt string `json:"music_at"`
	MusicBy string `json:"music_by"`
}

// nightColorChangedWireDTO is the night_color_changed payload (LLM-842).
type nightColorChangedWireDTO struct {
	NightColor string `json:"night_color"`
}

// agentTicksPausedChangedWireDTO is the agent_ticks_paused_changed payload — the
// new global LLM-agent pause state (ZBBS-WORK-363).
type agentTicksPausedChangedWireDTO struct {
	AgentTicksPaused bool `json:"agent_ticks_paused"`
}

// objectTagsUpdatedWireDTO is the village_object_tags_updated payload — a placed
// object's per-instance tag set after an admin add/remove. id is the village
// object id; tags is the AUTHORITATIVE full set (not a delta), always a JSON
// array (never null — see TranslateEvent). The client replaces its local tag set
// outright. ZBBS-HOME-283.
type objectTagsUpdatedWireDTO struct {
	ID   string   `json:"id"`
	Tags []string `json:"tags"`
}

// NPC editor write frames (ZBBS-HOME-309). Each mirrors the field set the Godot
// editor's apply_npc_* handler reads (world.gd) — all keyed on `id`. Nullable
// fields (agent link, home/work anchors, schedule bounds) use pointers so an
// unset value marshals as JSON null, which the client reads as
// "unlinked / inherit" rather than the zero value.
type npcDisplayNameChangedWireDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type npcDeletedWireDTO struct {
	ID string `json:"id"`
}

type npcAgentChangedWireDTO struct {
	ID       string  `json:"id"`
	LLMAgent *string `json:"llm_memory_agent"`
}

type npcHomeStructureChangedWireDTO struct {
	ID              string  `json:"id"`
	HomeStructureID *string `json:"home_structure_id"`
}

type npcWorkStructureChangedWireDTO struct {
	ID              string  `json:"id"`
	WorkStructureID *string `json:"work_structure_id"`
}

type npcScheduleChangedWireDTO struct {
	ID               string `json:"id"`
	ScheduleStartMin *int   `json:"schedule_start_minute"`
	ScheduleEndMin   *int   `json:"schedule_end_minute"`
}

type npcAttributesChangedWireDTO struct {
	ID         string   `json:"id"`
	Attributes []string `json:"attributes"`
}

// sourceActivityChangedWireDTO is the npc_source_activity_changed payload
// (LLM-441): an actor's in-flight source activity opened or closed. Kind is
// "repair"/"stoke"/"harvest"/"refresh" while busy, or absent (omitempty) to clear the
// tooltip line. SourceName is the resolved place label, present only for a
// repair (stoke/harvest render place-less); absent otherwise. The client keys
// the update to the actor by id and updates its placed_npcs container meta.
type sourceActivityChangedWireDTO struct {
	ID         string `json:"id"`
	Kind       string `json:"kind,omitempty"`
	SourceName string `json:"source_name,omitempty"`
	// ObjectID is the object being worked (LLM-743); empty on a clear.
	ObjectID string `json:"object_id,omitempty"`
	// AnimalID is the animal being milked (LLM-797); empty otherwise.
	AnimalID string `json:"animal_id,omitempty"`
	// Beat and Target ride a camp beat (LLM-798): the piece being pitched or
	// struck ("tent", "fire", "stool", "woodpile") and where it stands, so the
	// client turns the player toward it and picks the motion.
	Beat   string             `json:"beat,omitempty"`
	Target *campTargetWireDTO `json:"target,omitempty"`
}

// campTargetWireDTO is a camp beat's world-pixel target.
type campTargetWireDTO struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// livestockFedWireDTO is the livestock_fed payload (LLM-797): the animal fed.
type livestockFedWireDTO struct {
	ID string `json:"id"`
}

// outhouseUsedWireDTO is the outhouse_used payload (LLM-806).
type outhouseUsedWireDTO struct {
	ObjectID string  `json:"object_id"`
	ActorID  string  `json:"actor_id"`
	Seconds  float64 `json:"seconds"`
}

// renderedSourceActivityKind reports whether a source-activity kind reaches the
// client: the three "work" kinds (LLM-441 tooltip), refresh (LLM-719, the
// eating and drinking animations) and a player pitching or striking a camp
// (LLM-798). Bake is left out (the baker is indoors and never drawn), and an
// unhandled future kind stays silent rather than flagging busy with no phrase.
// Shared by the event translator (busy/clear frames) and the snapshot builder
// (agentsFromSnapshot).
func renderedSourceActivityKind(k sim.SourceActivityKind) bool {
	switch k {
	case sim.SourceActivityRepair, sim.SourceActivityStoke, sim.SourceActivityHarvest, sim.SourceActivityRefresh,
		sim.SourceActivityPitch, sim.SourceActivityStrike, sim.SourceActivityMilk,
		// LLM-1092: the wright's equipment job inside a business — drawn at the
		// bench, with a "Servicing the equipment at X" tooltip.
		sim.SourceActivityService:
		return true
	}
	return false
}

type npcNeedsChangedWireDTO struct {
	ID        string `json:"id"`
	Hunger    int    `json:"hunger"`
	Thirst    int    `json:"thirst"`
	Tiredness int    `json:"tiredness"`
}

type npcSpriteChangedWireDTO struct {
	ID     string          `json:"id"`
	Sprite *AgentSpriteDTO `json:"sprite"`
}

// npcDormancyChangedWireDTO is the npc_dormancy_changed payload — an agent NPC
// entered or left a sleep/rest state. state is "sleeping"/"resting" while dormant
// (the client renders a Zzz marker + dims the sprite) or "" when awake (clear it).
type npcDormancyChangedWireDTO struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// npcAppearanceChangedWireDTO is the npc_appearance_changed payload: AgentDTO's
// work_clothes, clothes_wear and making, always all three.
type npcAppearanceChangedWireDTO struct {
	ID          string `json:"id"`
	WorkClothes string `json:"work_clothes"`
	ClothesWear int    `json:"clothes_wear"`
	Making      string `json:"making"`
}

// npcCoinsChangedWireDTO is the npc_coins_changed payload — an actor's purse
// balance after a transaction. coins is the full post-change value (not a delta);
// the client patches the villager-row "Coins N" readout in place.
type npcCoinsChangedWireDTO struct {
	ID    string `json:"id"`
	Coins int    `json:"coins"`
}

// strPtrOrNil returns nil for an empty string, else a pointer to it — so a
// cleared link/anchor marshals as JSON null instead of "".
func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// objectLoiterOffsetChangedWireDTO is the object_loiter_offset_changed payload —
// a placed object's loiter pin edited by an admin. id is the village object id;
// loiter_offset_x/y are the raw per-instance override (null when cleared);
// effective_loiter_offset_x/y are the SERVER-resolved offset (tile units relative
// to the anchor) the editor renders the pin at, so it lands exactly where the
// engine parks visitors. The client updates the pin on receipt. ZBBS-HOME-289
// (matches v1's object_loiter_offset_changed; both raw + effective carried).
type objectLoiterOffsetChangedWireDTO struct {
	ID                     string `json:"id"`
	LoiterOffsetX          *int   `json:"loiter_offset_x"`
	LoiterOffsetY          *int   `json:"loiter_offset_y"`
	EffectiveLoiterOffsetX int    `json:"effective_loiter_offset_x"`
	EffectiveLoiterOffsetY int    `json:"effective_loiter_offset_y"`
}

// Asset-geometry editor write frames (LLM-263) — the door / footprint / stand
// marker drags. Keyed on asset_id (the catalog template, not a placement). The
// client's _on_asset_{door,footprint,stand}_updated handlers patch Catalog.assets
// and refresh the editor marker. door/stand x/y are pointers with NO omitempty so
// a cleared offset marshals as JSON null (the client reads null as "unset"); the
// footprint sides are always present non-negative ints.
type assetDoorUpdatedWireDTO struct {
	AssetID string `json:"asset_id"`
	X       *int   `json:"x"`
	Y       *int   `json:"y"`
}

type assetFootprintUpdatedWireDTO struct {
	AssetID string `json:"asset_id"`
	Left    int    `json:"left"`
	Right   int    `json:"right"`
	Top     int    `json:"top"`
	Bottom  int    `json:"bottom"`
}

type assetStandUpdatedWireDTO struct {
	AssetID string `json:"asset_id"`
	X       *int   `json:"x"`
	Y       *int   `json:"y"`
}

// assetVisibleWhenInsideUpdatedWireDTO — the asset_visible_when_inside_updated frame
// (LLM-516): the asset and its new flag. The client keys the flag into its catalog
// so future inside-flips render correctly.
type assetVisibleWhenInsideUpdatedWireDTO struct {
	AssetID           string `json:"asset_id"`
	VisibleWhenInside bool   `json:"visible_when_inside"`
}

// assetStateTagsUpdatedWireDTO — the asset_state_tags_updated frame (LLM-517): the
// full post-mutation tag set for one asset state. tags is always present (possibly
// empty []), never null, so the client replaces its copy unconditionally.
type assetStateTagsUpdatedWireDTO struct {
	AssetID string   `json:"asset_id"`
	State   string   `json:"state"`
	Tags    []string `json:"tags"`
}

// quotePostedWireDTO is the quote_posted payload: a seller has just posted an
// offer. target_buyer_id is absent for an offer to everyone in the conversation.
type quotePostedWireDTO struct {
	QuoteID       uint64 `json:"quote_id"`
	SellerID      string `json:"seller_id"`
	TargetBuyerID string `json:"target_buyer_id,omitempty"`
	HuddleID      string `json:"huddle_id,omitempty"`
	At            string `json:"at"`
}

// payOfferWireDTO is the pay_offer payload — a buyer (PC or NPC) has
// staked a pending pay-with-item offer on a seller. The client renders it
// as an offer notice scoped to huddle_id (same client-side scoping model
// as npc_spoke; the hub broadcasts to every viewer and the client decides
// what to surface). buyer_id / seller_id are actor ids the client
// resolves to display names from its roster. ledger_id correlates this
// offer with the later pay_countered / pay_resolved frame. amount is the
// offered coin total; qty is per-consumer item count; consume_now
// distinguishes eat-now from a take-home order. Only the slow path emits
// this — a quote fast-path match resolves instantly and emits pay_resolved
// directly. No coins move on a pay_offer (pending reserves nothing).
// goods names the item in plain words ("3 bowls of stew") for the talk log.
// pay_items are the goods the buyer pays with, beside amount or in place of it, and
// payment is all of it in words ("1 bar of iron and 4 coins"; LLM-1445).
type payOfferWireDTO struct {
	LedgerID uint64 `json:"ledger_id"`
	BuyerID  string `json:"buyer_id"`
	SellerID string `json:"seller_id"`
	Item     string `json:"item"`
	Qty      int    `json:"qty"`
	// Lines are the goods of an offer for several goods (LLM-1316), with item
	// empty and qty 0, as on pay_resolved. goods names them either way.
	Lines      []payLineWireDTO `json:"lines,omitempty"`
	Goods      string           `json:"goods,omitempty"`
	Amount     int              `json:"amount"`
	PayItems   []payLineWireDTO `json:"pay_items,omitempty"`
	Payment    string           `json:"payment,omitempty"`
	ConsumeNow bool             `json:"consume_now"`
	HuddleID   string           `json:"huddle_id,omitempty"`
	SceneID    string           `json:"scene_id,omitempty"`
	At         string           `json:"at"`
}

// payCounteredWireDTO is the pay_countered payload — the seller proposed
// counter terms on a pending offer (the commerce is NOT ended; the buyer
// may respond with a fresh in_response_to offer). ledger_id is the parent
// (countered) entry's id. original_amount is the buyer's offer;
// counter_amount is the seller's proposed price. message is the seller's
// optional counter note. Item terms (item, qty) don't change across a
// counter — only the price. Client scopes by huddle_id like npc_spoke.
type payCounteredWireDTO struct {
	LedgerID       uint64           `json:"ledger_id"`
	BuyerID        string           `json:"buyer_id"`
	SellerID       string           `json:"seller_id"`
	Item           string           `json:"item"`
	Qty            int              `json:"qty"`
	Lines          []payLineWireDTO `json:"lines,omitempty"` // several goods, as on pay_offer
	Goods          string           `json:"goods,omitempty"`
	OriginalAmount int              `json:"original_amount"`
	CounterAmount  int              `json:"counter_amount"`
	payTermsDTO
	Message  string `json:"message,omitempty"`
	HuddleID string `json:"huddle_id,omitempty"`
	SceneID  string `json:"scene_id,omitempty"`
	At       string `json:"at"`
}

// payTermsDTO is the two sides of a counter beyond their coins (LLM-1445), on the
// pay_countered frame and on a row of pc/quotes counters. The goods are lists for the
// client's logic, absent when there are none. The payments are goods and coins
// together in words, "1 bar of iron and 4 coins", for its texts.
type payTermsDTO struct {
	OriginalPayItems []payLineWireDTO `json:"original_pay_items,omitempty"`
	OriginalPayment  string           `json:"original_payment,omitempty"`
	CounterPayItems  []payLineWireDTO `json:"counter_pay_items,omitempty"`
	CounterPayment   string           `json:"counter_payment,omitempty"`
}

// payResolvedWireDTO is the pay_resolved payload — a pay-with-item offer
// reached a non-counter terminal. terminal_state is the outcome token
// (accepted | declined | withdrawn_by_buyer | expired |
// failed_unavailable | failed_insufficient_stock |
// failed_insufficient_funds), which the client maps to its outcome UI.
// message carries the seller's decline reason or the buyer's withdraw
// note (empty otherwise). On accepted, this is the frame that confirms the
// transfer; physical take-home goods have already moved to the buyer at
// accept (ZBBS-HOME-398). ledger_id correlates with the originating pay_offer.
// buyer_took_quote is true only on an instant quote-take (the seller posted
// the offer, the buyer took it); the client uses it to word the accepted line
// ("you took their offer" vs the backwards "they accepted your offer").
// consume_now is the offer's eat-here flag: the room window leaves a good
// eaten here on the buyer's table and hands a take-home good over (LLM-758).
// lines is a bundle's goods (a quote-take of several lines, LLM-101), where
// item is empty — the window hands them all over (LLM-770); absent otherwise.
// goods names all of it in plain words for the talk log, as on pay_offer. pay_items and
// payment are the terms of the offer, as amount is, however it ended. On a gift between villagers, item is empty
// and pay_items are the goods given.
type payResolvedWireDTO struct {
	LedgerID   uint64           `json:"ledger_id"`
	BuyerID    string           `json:"buyer_id"`
	SellerID   string           `json:"seller_id"`
	Item       string           `json:"item"`
	Qty        int              `json:"qty"`
	Lines      []payLineWireDTO `json:"lines,omitempty"`
	Goods      string           `json:"goods,omitempty"`
	Amount     int              `json:"amount"`
	PayItems   []payLineWireDTO `json:"pay_items,omitempty"`
	Payment    string           `json:"payment,omitempty"`
	ConsumeNow bool             `json:"consume_now"`
	// ConsumerIDs are the people who get the goods, each the full qty or lines.
	// Left out when that is the buyer alone (LLM-1520).
	ConsumerIDs []string `json:"consumer_ids,omitempty"`
	// StillToCome: paid for, and nothing handed over yet (LLM-1520).
	StillToCome    bool   `json:"still_to_come,omitempty"`
	TerminalState  string `json:"terminal_state"`
	BuyerTookQuote bool   `json:"buyer_took_quote,omitempty"`
	Message        string `json:"message,omitempty"`
	HuddleID       string `json:"huddle_id,omitempty"`
	SceneID        string `json:"scene_id,omitempty"`
	At             string `json:"at"`
}

// saleConsumerWireIDs is who gets the goods of a sale, nil for the buyer alone.
func saleConsumerWireIDs(buyer sim.ActorID, consumers []sim.ActorID) []string {
	if others, _ := sim.SaleReceivers(buyer, consumers); len(others) == 0 {
		return nil
	}
	out := make([]string, 0, len(consumers))
	for _, id := range consumers {
		out = append(out, string(id))
	}
	return out
}

// payLineWireDTO is one good with its count: a good of a trade for several goods, on
// the lines of pay_offer, pay_countered and pay_resolved, or one that is paid with.
type payLineWireDTO struct {
	Item string `json:"item"`
	Qty  int    `json:"qty"`
}

// payLineWireDTOs maps a trade's goods to the wire, nil for a one-good trade.
func payLineWireDTOs(lines []sim.QuoteLine) []payLineWireDTO {
	var out []payLineWireDTO
	for _, l := range lines {
		out = append(out, payLineWireDTO{Item: string(l.ItemKind), Qty: l.Qty})
	}
	return out
}

// payItemWireDTOs maps the goods of a payment to the wire, nil for coins alone.
func payItemWireDTOs(items []sim.ItemKindQty) []payLineWireDTO {
	var out []payLineWireDTO
	for _, it := range items {
		out = append(out, payLineWireDTO{Item: string(it.Kind), Qty: it.Qty})
	}
	return out
}

// mealStartedWireDTO is the npc_meal_started payload (LLM-758) — an actor
// began eating an item whose satisfaction comes over time (an item dwell).
// structure_id is the dwell pin, where they eat. credits is how many need
// credits the meal stamped: one npc_meal_ended comes per credit, so the meal
// is over when that many have ended. A second helping of the same good
// refreshes the credits and sends this frame again, so the client sets the
// count, never adds to it.
// lanternChangedWireDTO is the npc_lantern_changed payload (LLM-846). lit_until
// is when the lantern burns out, omitted when it was put out.
type lanternChangedWireDTO struct {
	ID       string `json:"id"`
	LitUntil string `json:"lit_until,omitempty"`
	At       string `json:"at"`
}

// hearthChangedWireDTO is the object_hearth_changed payload (LLM-1224):
// lit_until is when the hearth's fire burns out, omitted when it is out.
type hearthChangedWireDTO struct {
	ID       string `json:"id"`
	LitUntil string `json:"lit_until,omitempty"`
	At       string `json:"at"`
}

// homeFireChangedWireDTO is the home_fire_changed payload (LLM-1581).
type homeFireChangedWireDTO struct {
	ID  string `json:"id"`
	Out bool   `json:"out"`
	At  string `json:"at"`
}

// lanternLitUntilWire is the RFC3339 burn-out time of a lantern (or a hearth's
// fire, LLM-1224) lit as of now, or "" when it is out.
func lanternLitUntilWire(litUntil, now time.Time) string {
	if !litUntil.After(now) {
		return ""
	}
	return litUntil.UTC().Format(time.RFC3339)
}

type mealStartedWireDTO struct {
	ID          string `json:"id"`
	Item        string `json:"item"`
	StructureID string `json:"structure_id"`
	Credits     int    `json:"credits"`
	At          string `json:"at"`
}

// mealEndedWireDTO is the npc_meal_ended payload — one item-source dwell
// credit ended. reason is item_exhausted | floor_hit | walked_away |
// catalog_unknown | stale_at_floor (sim.DwellEndReason.String()).
type mealEndedWireDTO struct {
	ID          string `json:"id"`
	Item        string `json:"item"`
	StructureID string `json:"structure_id"`
	Reason      string `json:"reason"`
	At          string `json:"at"`
}

// drinkingWireDTO is the npc_drinking_started and npc_drinking_ended payload
// (LLM-1569) — an actor still thirsty after their first drink at object_id goes
// on drinking there, or is done. The start is sent again at every new drink. The
// end can come up to one credit period after they walked off, so the client
// drops an end that names another object than the one they drink at now.
type drinkingWireDTO struct {
	ID       string `json:"id"`
	ObjectID string `json:"object_id"`
	At       string `json:"at"`
}

// pcSleepStartedWireDTO is the pc_sleep_started payload — a PC bedded down
// (idle auto-bed or the /pc/sleep route). actor_id is the sleeping PC; the
// client filters to its own PC and raises the sleep-fade overlay + the
// "Sleeping — wake HH:MM" top-bar chip (event_client.gd → main.gd
// _on_pc_sleep_started). wake_at is the safety-cap instant (RFC3339) the chip
// renders as the wake time (the PC usually wakes earlier, when rested). at is
// the bed-down instant. Broadcast to all viewers; the client scopes by
// actor_id, like the other PC frames.
type pcSleepStartedWireDTO struct {
	ActorID string `json:"actor_id"`
	WakeAt  string `json:"wake_at"`
	At      string `json:"at"`
}

// pcSleepEndedWireDTO is the pc_sleep_ended payload — a PC woke. actor_id is the
// PC; the client clears the overlay + chip (main.gd _on_pc_sleep_ended). reason
// is "manual" (Wake button), "auto" (rested or the cap), or "input" (acted
// while asleep) — currently informational on the client (plumbed for a future
// "you woke because X" surface). at is the wake instant.
type pcSleepEndedWireDTO struct {
	ActorID string `json:"actor_id"`
	Reason  string `json:"reason"`
	At      string `json:"at"`
}

// pcIdlePromptWireDTO is the payload of both LLM-466 candle-prompt frames
// (pc_idle_prompt / pc_idle_prompt_cleared) — one shape, since raise and clear
// carry the same two facts. No reason field: the client renders the overlay the
// same way regardless of which path cleared it (the /pc/attend click, or an
// in-world action by a player who came back and just walked off).
type pcIdlePromptWireDTO struct {
	ActorID string `json:"actor_id"`
	At      string `json:"at"`
}

// roomEventWireDTO is the room_event payload — a private, second-person
// brown-panel narration line addressed to one PC (the v1 room_event shape the
// Godot client's _on_room_event already renders; see world.gd apply_room_event).
// private=true makes the hub send it only to the sockets of the player actor_id
// (LLM-1530). Client-side the two also bypass the talk-panel room-scope filter, so
// the line surfaces even while the PC's loaded scope is mid-change (e.g. just
// relocated). actor_name is "" by convention for these speaker-less felt lines.
// kind is informational (the relocation reason). structure_id is where the
// relocation happened. No room_id: private events skip the subspace filter, so it
// is not needed.
type roomEventWireDTO struct {
	ActorID     string `json:"actor_id"`
	ActorName   string `json:"actor_name"`
	Kind        string `json:"kind"`
	Text        string `json:"text"`
	Private     bool   `json:"private"`
	StructureID string `json:"structure_id"`
	At          string `json:"at"`
	// Repair is the town's repair work at the site, on an object_condition
	// frame only (LLM-690) — the client opens its repair dialog from it.
	Repair *repairOfferWireDTO `json:"repair,omitempty"`
	// WalkedTo is the placement the arrival's walk was to, on an
	// object_condition frame (LLM-793): the client opens the repair dialog
	// only when the player walked to the work.
	WalkedTo string `json:"walked_to,omitempty"`
}

// privateTo tells the hub who the line is for (selfAddressed).
func (d roomEventWireDTO) privateTo() (sim.ActorID, bool) {
	return sim.ActorID(d.ActorID), d.Private
}
