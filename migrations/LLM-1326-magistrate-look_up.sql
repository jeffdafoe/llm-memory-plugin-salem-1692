-- LLM-1326: the Magistrate's own look. Until now he borrowed the traveling
-- preacher's (783f0c01-...-0008), so the two looked the same on a court day.
--
-- engine/sim/court_room.go finds the row by this id (magistrateSpriteID). He
-- has no actor row, so nothing else points at it. The gown, bands and hair_judge
-- layers are his alone (tools/char-art/target/judge.py): no wardrobe item
-- offers them, and the name is not a visitor look, so the editor does not
-- offer the row either. Rerun-safe: a row already at the id takes these values.

BEGIN;

INSERT INTO public.npc_sprite (id, name, sheet, frame_width, frame_height, behaviors, render_scale, anchor_y, rig, layers)
VALUES ('13260c01-0000-4000-8000-000000000001', 'The Magistrate', 'res://assets/characters/layers/body.png', 128, 128, '[]', 1.0, 0.6875, 'salem_base',
 '[
   {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 1}},
   {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 1}},
   {"sheet": "res://assets/characters/layers/buckled_shoes.png", "ramps": {"c4": 59, "tool_metal": 1}},
   {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 1}},
   {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
   {"sheet": "res://assets/characters/layers/gown.png", "ramps": {"c4": 59, "skin": 1}},
   {"sheet": "res://assets/characters/layers/bands.png", "ramps": {}},
   {"sheet": "res://assets/characters/layers/hair_judge.png", "ramps": {"hair": 59}}
 ]')
ON CONFLICT (id) DO UPDATE
   SET name = EXCLUDED.name, sheet = EXCLUDED.sheet, frame_width = EXCLUDED.frame_width, frame_height = EXCLUDED.frame_height,
       behaviors = EXCLUDED.behaviors, render_scale = EXCLUDED.render_scale, anchor_y = EXCLUDED.anchor_y, rig = EXCLUDED.rig, layers = EXCLUDED.layers;

COMMIT;
