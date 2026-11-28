-- LLM-966: a second paper-doll rig, 'salem_base' — our own character art
-- (tools/char-art), drawn beside the Mana Seed 'farmer_base' — and John Ellis
-- as the first villager dressed on it.
--
-- (1) npc_sprite.rig may be 'salem_base'. The client's table for it is
--     client/scripts/salem_rig.gd (generated from the pack); its sheets are
--     packed into the client under res://assets/characters/ and loaded from
--     the package, never fetched. A salem_base row's layers name those
--     res:// sheets; its cell is 128 px, drawn at render_scale 1, the feet on
--     row 88 (anchor_y 0.6875 — the client takes the anchor from the rig).
--     A layer's sheet is the one for the wearer's figure (the _curved sheet
--     for the curved figure); the body layer's sheet decides the figure.
--
-- (2) JOHN ELLIS, the tavern keeper, gets a new sprite row in the pieces
--     painted so far: linen shirt, grey-blue waistcoat, tan breeches,
--     blue-grey stockings, dark brown shoes (his boots are not painted yet),
--     brown hair: his Mana Seed outfit's colours, ramp for ramp, except the
--     shirt (undyed linen, as on the rig's reference figure) and shoes,
--     both drawn in the four-colour family. His old
--     row is left as it is, so the down migration can put him back. actor is
--     engine-owned, but deploy.sh runs stop -> migrate -> start; on a fresh
--     replay there is no John Ellis and the switch matches zero rows.
--
-- Rerun-safe: the constraint is dropped and re-added, the insert is
-- ON CONFLICT guarded, and the switch only moves John off his old sprite.

BEGIN;

ALTER TABLE public.npc_sprite DROP CONSTRAINT IF EXISTS npc_sprite_rig_check;
ALTER TABLE public.npc_sprite ADD CONSTRAINT npc_sprite_rig_check
    CHECK (rig IS NULL OR rig IN ('farmer_base', 'salem_base'));

INSERT INTO public.npc_sprite (id, name, sheet, frame_width, frame_height, pack_id, behaviors, render_scale, anchor_y, rig, layers)
VALUES ('966f0c01-0000-4000-8000-000000000001', 'John Ellis (salem)',
        'res://assets/characters/layers/body.png',
        128, 128, NULL, '[]', 1.0, 0.6875, 'salem_base',
        '[
          {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 1}},
          {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 2}},
          {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 37}},
          {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 28}},
          {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
          {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 3}},
          {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 37}}
        ]')
ON CONFLICT (id) DO NOTHING;

UPDATE public.actor
   SET sprite_id = '966f0c01-0000-4000-8000-000000000001'
 WHERE id = '019da6b2-7074-7b19-ab19-89b6fc3a29a1'
   AND sprite_id = '6a957824-f788-5600-befe-c9b3be254b97';

COMMIT;
