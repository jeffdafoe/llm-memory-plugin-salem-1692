package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
)

// umbilical_admin_bridge.go — LLM-1268. The editor's object and NPC admin
// routes (/api/village/admin/object/*, /api/village/admin/npc/*), run for an
// operator through the umbilical at /api/village/umbilical/admin/<same path>.
//
// The editor routes require an in-world actor with admin = true (adminCommand →
// findAdminByLogin). Only the human operators have one, so an operator agent
// (plugins/administer, no actor) could not place a building or set up an NPC:
// the only ways in were the editor or stop-engine → SQL → start-engine. Earlier
// operator siblings (npc/create, npc/set-schedule) each copied their handler;
// the bridge runs the SAME handler instead, so the two paths cannot drift.
//
// How: each bridge route is an ordinary umbilical control route (requireOperator,
// armed only with UMBILICAL_CONTROL_ENABLED, listed in the manifest). Its
// wrapper audits the call, then marks the request context with the operator
// grant and calls the editor handler. The bridged handlers gate through
// bridgeAdminCommand, which skips the admin-actor check for a marked request;
// every other admin handler keeps adminCommand, which never reads the mark.
// Validation, the world command, the broadcast and the response are the editor
// handler's own.

// operatorBridgeKey is the context key of the operator grant. Unexported and
// set only by umbilicalAdminBridge and byOperator (umbilical_terrain.go), so no client
// input can forge the mark.
type operatorBridgeKey struct{}

// operatorBridgeGranted reports whether the request came through the
// umbilical's admin bridge or one of its routes for the land.
func operatorBridgeGranted(ctx context.Context) bool {
	granted, _ := ctx.Value(operatorBridgeKey{}).(bool)
	return granted
}

// umbilicalAdminBridge wraps an editor admin handler for the umbilical. The
// body is read once (under the admin cap) and handed to the editor handler
// unchanged. The audit line records the attempt: operator, action and the
// body's size. It logs nothing from the body, which is caller input not yet
// validated (code_review). Whether the call then succeeded is the response's
// status, which the error capture logs when it is not a 2xx.
func umbilicalAdminBridge(action string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := userFromContext(r.Context())
		if user == nil {
			writeAuthError(w, "invalid")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAdminBodyBytes))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		auditUmbilical(user.Username, "admin."+action, fmt.Sprintf("attempt bytes=%d", len(body)))

		bridged := r.WithContext(context.WithValue(r.Context(), operatorBridgeKey{}, true))
		bridged.Body = io.NopCloser(bytes.NewReader(body))
		next(w, bridged)
	}
}

// umbilicalAdminBridgeRoutes lists the bridged editor routes. Placement and NPC
// set-up only: the world-wide switches (phase, zoom, agent ticks, rotation), the
// asset catalog writes, fences and npc/delete stay editor-only.
func (s *Server) umbilicalAdminBridgeRoutes() []umbilicalRoute {
	type bridged struct {
		path    string
		summary string
		handler http.HandlerFunc
	}
	list := []bridged{
		{"object/create", "Place an object. Body: {asset_id, x, y, attached_to?} (world pixels). Response: {id, asset_id, current_state, x, y, placed_by, entry_policy, attached_to?}.", s.handleAdminObjectCreate},
		{"object/move", "Move a placed object. Body: {object_id, x, y}.", s.handleAdminObjectMove},
		{"object/delete", "Delete a placed object. Body: {object_id}.", s.handleAdminObjectDelete},
		{"object/set-state", "Set a placed object's current state. Body: {object_id, state}.", s.handleAdminObjectSetState},
		{"object/set-owner", "Set or clear a placed object's owning actor. Body: {object_id, owner_actor_id}.", s.handleAdminObjectSetOwner},
		{"object/set-loiter-offset", "Set a placed object's loiter pin, offset from its anchor. Body: {object_id, x, y}.", s.handleAdminObjectSetLoiterOffset},
		{"object/set-entry-policy", "Set a placed object's entry policy. Body: {object_id, entry_policy}.", s.handleAdminObjectSetEntryPolicy},
		{"object/set-display-name", "Set a placed object's display name. Body: {object_id, display_name}.", s.handleAdminObjectSetDisplayName},
		{"object/set-leads-to", "Make a signpost (an object whose asset is of the category sign) lead to other villages, or to none (LLM-1545). Body: {object_id, village_ids:[ids], move?}; an empty list makes it an ordinary signpost. GET /umbilical/connections has the ids of the villages; one that is not in that list is 422 with the code unknown_village, but without a list any id is taken. The road opens when the other village has a sign to us too, and ends when one of the two goes. One sign for each village: 409 names the sign that leads there already, and move:true takes the village off it. The sign gets its name from the villages. Response: {id, display_name, sign:{words, leads_to}, moved_from?}.", s.handleAdminObjectSetLeadsTo},
		{"connections/open-again", "Say that the village behind an old sign is the one that the sign was set for (state old_sign in GET /umbilical/connections, LLM-1638). Until then its road is impassable. Body: {village_id, address}, the address as in that answer. Answers as GET /umbilical/connections. 409 changed when the village has another address now, 422 unknown_village when it is not in the list.", s.handleOpenOldRoad},
		{"object/add-tag", "Add a tag to a placed object (village_object.tags, the tags the engine reads). Body: {object_id, tag}.", s.handleAdminObjectAddTag},
		{"object/remove-tag", "Remove a tag from a placed object. Body: {object_id, tag}.", s.handleAdminObjectRemoveTag},
		{"object/set-refresh", "Replace a placed object's refresh rows (gatherable stock, regrow). Body: {object_id, rows:[{attribute, amount, available_quantity, max_quantity, refresh_mode, refresh_period_hours, dwell_delta, dwell_period_minutes, gather_item}]}.", s.handleAdminObjectSetRefresh},
		{"object/promote-to-structure", "Make a placed building a structure sharing its id. Body: {object_id, display_name?, tags?}.", s.handleAdminObjectPromoteToStructure},
		{"npc/set-display-name", "Rename an NPC. Body: {npc_id, display_name}.", s.handleAdminNPCSetDisplayName},
		{"npc/set-agent", "Link an NPC to an llm-memory agent (empty unlinks). Body: {npc_id, llm_memory_agent}.", s.handleAdminNPCSetAgent},
		{"npc/set-home-structure", "Set an NPC's home structure (empty clears). Body: {npc_id, structure_id}.", s.handleAdminNPCSetHomeStructure},
		{"npc/set-work-structure", "Set an NPC's work structure (empty clears). Body: {npc_id, structure_id}.", s.handleAdminNPCSetWorkStructure},
		{"npc/add-attribute", "Grant an NPC an attribute, with empty params. Body: {npc_id, slug}.", s.handleAdminNPCAddAttribute},
		{"npc/remove-attribute", "Remove an attribute from an NPC. Body: {npc_id, slug}.", s.handleAdminNPCRemoveAttribute},
		{"npc/set-sprite", "Change an NPC's sprite. Body: {npc_id, sprite_id}.", s.handleAdminNPCSetSprite},
		{"npc/set-inventory", "Replace an NPC's inventory. Body: {npc_id, rows:[{item_kind, quantity}]}.", s.handleAdminNPCSetInventory},
		{"npc/outfit", "Dress a villager: set its outfit layers (the editor's Dress… button). Body: {npc_id, layers:[{sheet, ramps}]}. Response: {id, sprite_id}.", s.handleAdminNPCOutfit},
	}
	routes := make([]umbilicalRoute, 0, len(list))
	for _, b := range list {
		routes = append(routes, umbilicalRoute{
			method:  http.MethodPost,
			path:    umbilicalBasePath + "/admin/" + b.path,
			summary: "Editor route /admin/" + b.path + ", run for an operator (LLM-1268): same handler, validation and broadcast; audited. " + b.summary,
			control: true,
			handler: umbilicalAdminBridge(b.path, b.handler),
		})
	}
	return routes
}
