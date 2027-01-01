package pg

// starter_tables.go — what a starter village takes from the database it is made
// from (LLM-1489). The file goes into a public repository, so every table and
// every column is named here, and ExportStarterVillage refuses a database that has
// one that is not. A migration that adds a column adds it here too, and decides.

// starterTable is one table of the copy. Each of its columns is in exactly one of
// copy, set and leave.
type starterTable struct {
	name string
	copy string            // columns taken as they are
	set  map[string]string // columns given another value: a SQL expression over the row t
	// leave are columns that get their default: runtime state, history, and who
	// did what when.
	leave string
	where string // which rows; empty is all of them
	order string
}

// The words in braces stand for the ids that are in the copy (starterScope).
var starterTables = []starterTable{
	{
		name:  "tileset_pack",
		copy:  "id name url pack_group pack_source",
		leave: "created_at",
		where: `t.id IN (SELECT pack_id FROM public.asset WHERE id IN {assets}) OR t.id IN (SELECT pack_id FROM public.npc_sprite WHERE id IN {sprites})`,
		order: "t.id",
	},
	{name: "refresh_attribute", copy: "name display_label sort_order", order: "t.name"},
	{
		name: "item_kind",
		copy: "name display_label category sort_order capabilities hours_per_unit consume_dwell_narration " +
			"display_label_singular display_label_plural durability_uses description wear_minutes carry_max of_village",
		// Goods of other villages (LLM-1683) are for those who know these villages.
		leave: "origin origin_key origin_village told_by",
		where: "t.origin IS NULL",
		order: "t.name",
	},
	{
		name:  "item_satisfies",
		copy:  "item_kind attribute amount dwell_amount dwell_period_minutes dwell_total_ticks",
		where: "t.item_kind NOT IN (SELECT name FROM public.item_kind WHERE origin IS NOT NULL)",
		order: "t.item_kind, t.attribute",
	},
	{
		name: "item_recipe",
		copy: "output_item output_qty rate_qty rate_per_hours inputs wholesale_price retail_price " +
			"boost_inputs speed_inputs",
		leave: "created_at updated_at boost_state",
		order: "t.output_item",
	},
	{
		name:  "attribute_definition",
		copy:  "slug display_name description scope",
		leave: "created_at updated_at",
		order: "t.slug",
	},
	{name: "standing_rank", copy: "id name at_standing up_text down_text prose", order: "t.at_standing, t.id"},
	{
		name: "story_mission",
		copy: "id chapter seq title offer_text done_text already_text trigger_kind trigger_args " +
			"standing_reward next_mission_id is_start part_of_day",
		order: "t.chapter, t.seq, t.id",
	},
	{
		name: "asset",
		copy: "id name category category_group default_state anchor_x anchor_y layer interior fits_slot source_file rotation_algo " +
			"transition_spread_seconds is_obstacle is_passage z_index footprint_left footprint_right footprint_top " +
			"footprint_bottom door_offset_x door_offset_y visible_when_inside stand_offset_x stand_offset_y " +
			"occupied_min_count occupied_night_only render_scale",
		// Some rows still name a pack that is gone.
		set:   map[string]string{"pack_id": `(SELECT p.id FROM public.tileset_pack p WHERE p.id = t.pack_id)`},
		leave: "created_at",
		where: "t.id IN {assets}",
		order: "t.name, t.id",
	},
	{
		name:  "asset_state",
		copy:  "id state sheet src_x src_y src_w src_h frame_count frame_rate asset_id",
		leave: "created_at",
		where: "t.asset_id IN {assets}",
		order: "t.id",
	},
	{
		name:  "asset_state_tag",
		copy:  "state_id tag",
		where: "t.state_id IN (SELECT id FROM public.asset_state WHERE asset_id IN {assets})",
		order: "t.state_id, t.tag",
	},
	{
		name:  "asset_state_light",
		copy:  "state_id color radius energy offset_x offset_y flicker_amplitude flicker_period_ms pair_offset_x",
		where: "t.state_id IN (SELECT id FROM public.asset_state WHERE asset_id IN {assets})",
		order: "t.state_id",
	},
	{
		name:  "asset_slot",
		copy:  "id slot_name offset_x offset_y asset_id",
		where: "t.asset_id IN {assets}",
		order: "t.id",
	},
	{
		name: "asset_refresh_default",
		copy: "id asset_id attribute amount available_quantity max_quantity refresh_mode refresh_period_hours " +
			"dwell_amount dwell_period_minutes gather_item",
		where: "t.asset_id IN {assets}",
		order: "t.id",
	},
	{
		name:  "npc_sprite",
		copy:  "id name sheet frame_width frame_height behaviors render_scale rig layers anchor_y",
		set:   map[string]string{"pack_id": `(SELECT p.id FROM public.tileset_pack p WHERE p.id = t.pack_id)`},
		where: "t.id IN {sprites}",
		order: "t.name, t.id",
	},
	{
		name:  "npc_sprite_animation",
		copy:  "sprite_id direction animation row_index frame_count frame_rate",
		where: "t.sprite_id IN {sprites}",
		order: "t.sprite_id, t.direction, t.animation",
	},
	{
		// Only what the engine's own list of settings names. A key that is not on
		// it may be private, and ExportStarterVillage reports it by name.
		name:  "setting",
		copy:  "key value",
		leave: "description is_public",
		where: "t.key IN {settings}",
		order: "t.key",
	},
	{
		name: "world_state",
		copy: "id town_chest_coins",
		// The engine compares last_transition_at with the last dawn or dusk. The old
		// date makes it set the phase, the lamps and the lit windows at its first
		// start. With the column's default, now(), it would wait for the next one.
		set: map[string]string{"phase": "'day'", "last_transition_at": "'1970-01-01 00:00:00+00'"},
		leave: "last_rotation_at weather atmosphere last_needs_tick_at input_shortages " +
			"last_carter_at omens snow_cover_x100 sightings_since durable_log_seq market_prices carts last_cider_trader_at save_number town_wood town_share watch_day",
		order: "t.id",
	},
	{
		// data is written by starterTerrain. The corner of a starter village is the one that
		// the columns have by default (starterScope).
		name:  "village_terrain",
		copy:  "id width height",
		set:   map[string]string{"data": "NULL"},
		leave: "corner_x corner_y updated_by updated_at",
		order: "t.id",
	},
	{
		name:  "structure",
		copy:  "id display_name tags leads_to_realm",
		leave: "snapshot_gen",
		where: "t.id IN {structures}",
		order: "t.id",
	},
	{
		name:  "structure_room",
		copy:  "id structure_id name kind",
		leave: "created_at snapshot_gen",
		where: "t.structure_id IN {structures}",
		order: "t.id",
	},
	{
		// The villagers start the village at home, or at work if they have no home.
		// Whoever is inside has the door's tile for a position.
		// It is a tile counted from world (0,0), as the column is since LLM-1526. The starter.sql of
		// before that has the old numbers; its starter-migrations.txt does not name
		// LLM-1526, so a new install converts them. A new export names it.
		name: "actor",
		copy: "id display_name sprite_id coins llm_memory_agent role schedule_start_minute schedule_end_minute wearing",
		set: map[string]string{
			"current_x":           `COALESCE((SELECT floor(h.x / 32) + COALESCE(a.door_offset_x, 0) FROM public.village_object h JOIN public.asset a ON a.id = h.asset_id WHERE h.id::text = {start}), t.current_x)`,
			"current_y":           `COALESCE((SELECT floor(h.y / 32) + COALESCE(a.door_offset_y, 0) FROM public.village_object h JOIN public.asset a ON a.id = h.asset_id WHERE h.id::text = {start}), t.current_y)`,
			"inside_structure_id": `{start}`,
			"home_structure_id":   `CASE WHEN t.home_structure_id IN {structures} THEN t.home_structure_id END`,
			"work_structure_id":   `CASE WHEN t.work_structure_id IN {structures} THEN t.work_structure_id END`,
		},
		leave: "facing current_huddle_id last_agent_tick_at login_username created_at last_seen_at break_until sleeping_until " +
			"inside_room_id snapshot_gen move_attempt_counter sim_state admin move_destination production_item " +
			"production_batch_qty production_remaining_seconds estate_rate_assessed_at town_repair_object_id " +
			"town_repair_bounty town_repair_started_at town_repair_until livestock_yield closed_until " +
			"lantern_lit_until lantern_candle_left_seconds standing standing_rank_seen farm_tools_worn_qty " +
			"farm_tools_worn_at estate_rate_paid_coins estate_rate_paid_by estate_rate_paid_at wright_job_kind " +
			"wright_job_order_id room_square_x room_square_y room_square_structure_id room_square_room room_chore " +
			"production_total_seconds production_inputs presence away_since away_coins " +
			"guest_village_id guest_village guest_home_id guest_trip " +
			"guest_since guest_leaves_on guest_shop guest_visits guest_session",
		where: "t.id IN {actors}",
		order: "t.display_name, t.id",
	},
	{
		name:  "actor_attribute",
		copy:  "actor_id slug params",
		leave: "created_at snapshot_gen",
		where: "t.actor_id IN {actors}",
		order: "t.actor_id, t.slug",
	},
	{
		name:  "actor_need",
		copy:  "actor_id key",
		set:   map[string]string{"value": "0"},
		leave: "snapshot_gen",
		where: "t.actor_id IN {actors}",
		order: "t.actor_id, t.key",
	},
	{
		name: "village_object",
		copy: "id x y attached_to loiter_offset_x loiter_offset_y entry_policy available_quantity owner_actor_id",
		set: map[string]string{
			// The engine does not load a NULL here. The live values are the names of
			// the people who placed things.
			"placed_by": "''",
			// A sign that leads to another village has its name from that village.
			"display_name": `CASE WHEN t.leads_to <> '{}' THEN '' ELSE t.display_name END`,
			"asset_id":     `{asset}`,
			// What is broken is whole again, and another asset shows its own first state.
			"current_state": `CASE WHEN {asset} <> t.asset_id THEN (SELECT a.default_state FROM public.asset a WHERE a.id = {asset})
			                       ELSE COALESCE({mended}, t.current_state) END`,
			"tags": "array_remove(t.tags, 'minor-work')",
		},
		leave: "owner created_at content_generation snapshot_gen wear hearth_lit_until equipment_use damaged_at " +
			"use_since_repair expires_at leads_to home_wood",
		where: "t.id IN {objects}",
		order: "t.id",
	},
	{
		// What everybody has, like new and bought of nobody. The goods on a shelf go into the pack
		// of whose they are, because a new village starts with everybody at his place.
		name:  "thing",
		copy:  "id kind qty actor_id",
		set:   map[string]string{"place": "'pack'"},
		leave: "wear_left in_use bought_from bought_at object_id",
		where: "t.actor_id IN {actors} AND t.place IN ('pack', 'shelf')" +
			" AND t.kind NOT IN (SELECT name FROM public.item_kind WHERE origin IS NOT NULL)",
		order: "t.id",
	},
	{
		// Which things can be looked at. Their words stay on our server: game_text is
		// left out, and a starter village writes its own.
		name:  "object_look",
		copy:  "object_id picture text_group text_index",
		where: "t.object_id IN {objects}",
		order: "t.object_id",
	},
	{
		// Everything starts full.
		name: "object_refresh",
		copy: "id object_id attribute amount max_quantity refresh_mode refresh_period_hours dwell_amount " +
			"dwell_period_minutes gather_item",
		set:   map[string]string{"available_quantity": "COALESCE(t.max_quantity, t.available_quantity)"},
		leave: "last_refresh_at snapshot_gen",
		where: "t.object_id IN {objects}",
		order: "t.id",
	},
}

// starterLeftOut are the tables with nothing for a starter village: players and
// logins, what villagers remember of each other, and what has happened. The
// dropped_asset tables are in our village and not in schema.sql: a migration made each
// one to keep what it dropped, and its down does nothing without it. llm1564_ground is
// the ground from before the village got its woods, for the down as well.
const starterLeftOut = `
	user user_profile pc_story_mission client_event game_text
	visitor recurring_visitor recurring_visitor_acquaintance
	actor_relationship actor_narrative_state npc_acquaintance actor_known_place actor_contact actor_sighting
	actor_dwell_credit actor_interaction_cooldown actor_journey actor_visit kept_good actor_seen_ground room_access change_notice door_note known_village
	agent_action_log pay_ledger labor_contract wage_debt player_letter attention_seen court_case court_visibility_request
	scene scenes scene_huddle scene_huddle_ref scene_quote huddle_member
	narration_pool_expansion messenger_messages migrations_applied
	llm1556_removed llm1556_ground llm1557_removed llm1557_ground llm1563_stand llm1564_ground
	village_terrain_growth llm1713_changed llm1623_ground llm1561_removed llm1561_ground llm1561b_ground llm1528_removed llm1528_ground llm1584_moved llm1584_ground llm1586_moved
	llm1295_dropped_asset llm1299_dropped_asset llm1309_dropped_asset
	zchat_action zchat_invite zchat_message zchat_presence zchat_private_message zchat_room zchat_squelch
	zchat_trivia_game zchat_trivia_player zchat_trivia_question zchat_trivia_team`

// starterSettingsLeftOut are engine settings that belong to one server.
var starterSettingsLeftOut = map[string]bool{
	"agent_ticks_paused":     true, // a pause for maintenance
	"coordinator_address":    true, // which other villages it can reach
	"court_request_mail_to":  true, // an agent of the server's own memory-api
	"privacy_policy":         true, // it names the owner
	"test_games":             true, // players of this server, by name
	"village_id":             true, // which village this is: each has its own
	"village_month_override": true, // a test aid
	"village_name":           true, // the installer asks for it
	"world_timezone":         true, // where the server is
}
