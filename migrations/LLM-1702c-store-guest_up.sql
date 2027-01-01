-- LLM-1702: the guest of the Tavern's store room (engine/sim/store_guest.go).
--
-- His look, which the engine finds by its name (StoreGuestSpriteName), and how many tales he
-- has told each player. Who he is and what he says are texts of the village (game_text, group
-- store-guest), written by an operator: without them nobody comes.
--
-- Additive, so an older engine runs with it. Rerun-safe.

BEGIN;

INSERT INTO public.npc_sprite (id, name, sheet, frame_width, frame_height, pack_id, behaviors, render_scale, anchor_y, rig, layers)
VALUES ('783f0c01-0000-4000-8000-00000000000b', 'Visitor guest of the store',
 'res://assets/characters/layers/body.png', 128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
 '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 2}},
    {"sheet": "res://assets/characters/layers/cloak_back.png", "ramps": {"c3": 3}, "behind": true},
    {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 33}},
    {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/cloak.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/gloves.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/hair_long.png", "ramps": {"hair": 60}},
    {"sheet": "res://assets/characters/layers/beard_short.png", "ramps": {"hair": 60}},
    {"sheet": "res://assets/characters/layers/hat_low.png", "ramps": {"c4": 59, "c3": 33}}
  ]'::jsonb)
ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, sheet = EXCLUDED.sheet, rig = EXCLUDED.rig, layers = EXCLUDED.layers;

ALTER TABLE public.recurring_visitor_acquaintance
    ADD COLUMN IF NOT EXISTS tales_told integer NOT NULL DEFAULT 0 CHECK (tales_told >= 0),
    ADD COLUMN IF NOT EXISTS all_told boolean NOT NULL DEFAULT false;

COMMIT;
