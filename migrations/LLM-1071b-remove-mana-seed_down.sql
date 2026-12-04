-- LLM-971 down: the pack rows and the farmer_base rig value back, so that the
-- downs of earlier migrations that name them still run. The deleted sprites do
-- not come back: their art is off the server for good (LLM-962). Nor do the
-- painted assets' old pack ids, which were wrong. So this does not undo the
-- migrations before it that moved people off those sprites (LLM-966, LLM-1067,
-- LLM-1071): going back past them means restoring a dump from before the deploy.

BEGIN;

INSERT INTO public.tileset_pack (id, name, url, pack_group, pack_source) VALUES
    ('11111111-2222-3333-4444-555555555555', 'Mana Seed NPC Pack #1', 'https://seliel-the-shaper.itch.io/', NULL, NULL),
    ('mana-seed', 'Mana Seed', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-camp', 'Traveler''s Camp', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-candles', 'Animated Candles', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-crops', 'Farming Crops', 'https://seliel-the-shaper.itch.io/farming-crops', NULL, NULL),
    ('mana-seed-farmer', 'Farmer Sprite System', 'https://seliel-the-shaper.itch.io/mana-seed', NULL, NULL),
    ('mana-seed-fences', 'Fences & Walls', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-fishing', 'Fishing Gear', 'https://seliel-the-shaper.itch.io/mana-seed', NULL, NULL),
    ('mana-seed-fruit-trees', 'Growable Fruit Trees', 'https://seliel-the-shaper.itch.io/growable-fruit-trees', NULL, NULL),
    ('mana-seed-furnishings', 'Cozy Furnishings', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-halftimber', 'Half-Timber Home', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-livestock', 'Animated Livestock', 'https://seliel-the-shaper.itch.io/animated-livestock', NULL, NULL),
    ('mana-seed-npc', 'NPC Pack #1', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-npc-1', 'Mana Seed NPC Pack #1', 'https://seliel-the-shaper.itch.io/', NULL, NULL),
    ('mana-seed-npc-2', 'Mana Seed NPC Pack #2', NULL, NULL, NULL),
    ('mana-seed-stonework', 'Stonework Home', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-thatch', 'Thatch Roof Home', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('mana-seed-timber', 'Timber Roof Home', 'https://seliel-the-shaper.itch.io/mana-seed', 'mana-seed', 'https://seliel-the-shaper.itch.io'),
    ('seliel-village', 'Pixelart Village Top-Down', 'https://seliel-the-shaper.itch.io/rpg-starter-pack', 'mana-seed', 'https://seliel-the-shaper.itch.io')
ON CONFLICT (id) DO NOTHING;

ALTER TABLE public.npc_sprite DROP CONSTRAINT IF EXISTS npc_sprite_rig_check;
ALTER TABLE public.npc_sprite ADD CONSTRAINT npc_sprite_rig_check
    CHECK (rig IS NULL OR rig IN ('farmer_base', 'salem_base'));

COMMIT;
