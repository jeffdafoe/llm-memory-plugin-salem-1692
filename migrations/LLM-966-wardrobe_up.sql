-- LLM-966 slice 2c: the wardrobe and every live outfit move onto our own rig,
-- 'salem_base' (tools/char-art; packed in the client since slice 2b). After
-- this no actor or visitor look draws from a Mana Seed farmer sheet.
--
-- (1) THE GOODS. Each wardrobe good keeps its item kind (engine/sim/
--     farmer_wardrobe.go farmerWardrobeItems) and is worn as the rig piece
--     painted for it, so the goods with a new piece take its period name:
--         vest -> Waistcoat         suspenders -> Belt (braces post-date 1692)
--         headscarf -> Coif         scarf -> Neckerchief
--         mantle -> Cape            mantled_cloak -> Cloak and cape
--         long_dress -> Bodice (a dress is now a skirt, free, and a bodice)
--     Three goods have no piece of their own and leave the trade (Jeff,
--     2026-11-29): what is held of the frilly dress becomes long_dress (the
--     bodice), of the knee socks stockings; nobody holds a frilly skirt. The
--     distributor's buy lines for all three are dropped. Their item_kind and
--     price-anchor rows stay, so the ledger's history still names them.
--
-- (2) THE OUTFITS. Every farmer_base sprite row anyone wears, or a visitor
--     resolves by name (engine/sim/visitor.go), is rewritten in place on the
--     rig: a player's or editor-dressed villager's row is its OutfitSpriteID,
--     which must not change, and a visitor's sprite is found by its name,
--     which is kept. Each old sheet became the rig piece slice 2b painted
--     for it:
--         long shirt -> shirt                long pants -> breeches
--         stockings, knee socks -> stockings  shoes -> shoes
--         boots -> boots                     cuffed boots -> cuffed boots
--         curly-toe shoes -> buckled shoes   suspenders -> belt
--         vest -> waistcoat                  long skirt -> skirt
--         long or frilly dress -> skirt and bodice in the dress's colour
--         cloak -> cloak_back (behind) and cloak
--         cloak with mantle -> cloak_back, cloak and cape    mantle -> cape
--         scarf -> neckerchief               gloves -> gloves
--         glasses -> spectacles              headscarf -> coif
--         cowboy, floppy, boater, straw hat -> felt, soft, low, straw hat
--         hair: dapper -> collar-length, flattop -> cropped, bushy -> bushy,
--               long-bound -> bound, bob 1 -> bob, bob 2 -> bob with fringe,
--               long-wavy -> long
--     A colour keeps its palette index where the piece keeps its ramp slot.
--     Where the slot changes (shirts, shoes, boots and gloves to c4; the
--     cloak and cape to c3) it is the new slot's ramp whose painted garment
--     averages nearest the old garment's colour, from the colours the
--     wardrobe offers for villagers and players; visitors keep the city
--     colours they were never offered (LLM-783). A villager's white shirt is
--     undyed linen (c4 25), as John Ellis's. White and pale grey hair (the
--     pack's hair 0 and 1) is our white, hair 58: our hair is painted mostly
--     in its middle steps, where those ramps are grey. The muted tan (c3 48)
--     and charcoal (c4 59) are ours too (client FarmerPalettes, LLM-966), and
--     the nearest-colour match reaches them. Iron buckles and spectacle
--     frames carry their fixed tool_metal ramp. A body that wore a curved
--     sheet, or a skirt or dress, is on the curved figure (Jeff, 2026-11-29).
--     Three looks changed by hand at designer's review: Nathaniel Cole's
--     tall grey hat is the tall felt hat; Patience Walker's pale tan dress is
--     the muted tan; Elizabeth Ellis's pale headscarf is a coif in undyed
--     linen; Constance Scott keeps a white shirt, so her tan cape's edge
--     shows against it. The conversion was rendered old-beside-new and reviewed by
--     designer and Jeff before this file was written.
--
-- John Ellis's old farmer_base row ('John Ellis', 6a957824-...) is worn by
-- nobody and is left for LLM-966-salem-base-rig's down migration.
--
-- Each outfit update matches only a row still holding exactly the layer list
-- it was converted from: a row re-dressed since (a player re-saving in the
-- creator before the deploy) is left as it is and named in a warning at the
-- end, to be converted by hand, never overwritten with the older outfit.
--
-- Checkpoint-written tables; the deploy runs migrations with the engine
-- stopped, after its final checkpoint, so nothing else writes them. Pending
-- trades live in the engine's memory and end with it; no visitor plan or
-- labor contract names a retired good (checked on the live data). Rerun-safe:
-- a converted row no longer matches its old layers, the inventory fold finds
-- nothing left to fold, and the label and buy-line updates converge.

BEGIN;

-- (1) The goods' names.
UPDATE public.item_kind AS k
   SET display_label = v.label, display_label_singular = v.singular,
       display_label_plural = v.plural, description = v.descr
  FROM (VALUES
    ('vest',          'Waistcoat',      'waistcoat',      'waistcoats',
     'A sleeveless wool waistcoat, the stout layer of the working day.'),
    ('suspenders',    'Belt',           'belt',           'belts',
     'A leather belt with an iron buckle.'),
    ('headscarf',     'Coif',           'coif',           'coifs',
     'A close linen cap tied under the chin.'),
    ('scarf',         'Neckerchief',    'neckerchief',    'neckerchiefs',
     'A square of linen folded about the neck.'),
    ('mantle',        'Cape',           'cape',           'capes',
     'A short wool cape worn over the shoulders.'),
    ('mantled_cloak', 'Cloak and cape', 'cloak and cape', 'cloaks and capes',
     'A heavy wool cloak with a short cape over the shoulders, long against the wind and the rain.'),
    ('long_dress',    'Bodice',         'bodice',         'bodices',
     'A laced bodice worn over the shift, with a skirt.')
  ) AS v(name, label, singular, plural, descr)
 WHERE k.name = v.name;

-- The goods with no piece of their own: what is held folds into the good
-- worn in its place.
CREATE TEMP TABLE llm966_fold (old_name text, new_name text) ON COMMIT DROP;
INSERT INTO llm966_fold VALUES ('frilly_dress', 'long_dress'), ('knee_socks', 'stockings');

INSERT INTO public.actor_inventory (actor_id, item_kind, quantity)
SELECT i.actor_id, f.new_name, i.quantity
  FROM public.actor_inventory i
  JOIN llm966_fold f ON f.old_name = i.item_kind
 WHERE i.quantity > 0
ON CONFLICT (actor_id, item_kind) DO UPDATE
   SET quantity = public.actor_inventory.quantity + EXCLUDED.quantity;

DELETE FROM public.actor_inventory i
 USING llm966_fold f
 WHERE i.item_kind = f.old_name;

-- A frilly skirt has nothing to fold into (the skirt is free). Nobody held
-- one when this was written; if someone does by the deploy, it is kept and
-- named.
DO $$
DECLARE
    holders text;
BEGIN
    SELECT string_agg(a.display_name || ' (' || i.quantity || ')', ', ') INTO holders
      FROM public.actor_inventory i
      JOIN public.actor a ON a.id = i.actor_id
     WHERE i.item_kind = 'frilly_skirt' AND i.quantity > 0;
    IF holders IS NOT NULL THEN
        RAISE WARNING 'LLM-966-wardrobe: frilly skirts still held, kept: %', holders;
    END IF;
END $$;

-- No one restocks them: the distributor's buy lines for the three, as
-- LLM-710 added them, are dropped (resolved from the distributor tag, as the
-- down migration puts them back). Every other entry is kept, in order.
UPDATE public.actor_attribute aa
   SET params = jsonb_set(aa.params, '{restock}',
         COALESCE((SELECT jsonb_agg(e ORDER BY ord)
                     FROM jsonb_array_elements(aa.params->'restock') WITH ORDINALITY AS t(e, ord)
                    WHERE NOT COALESCE(e->>'item' IN ('frilly_skirt', 'frilly_dress', 'knee_socks')
                                       AND e->>'source' = 'buy', false)), '[]'::jsonb))
 WHERE aa.slug = 'merchant'
   AND jsonb_typeof(aa.params->'restock') = 'array'
   AND EXISTS (SELECT 1 FROM jsonb_array_elements(aa.params->'restock') e
                WHERE e->>'item' IN ('frilly_skirt', 'frilly_dress', 'knee_socks')
                  AND e->>'source' = 'buy')
   AND aa.actor_id::text IN (SELECT vo.owner_actor_id FROM public.village_object vo
                              WHERE 'distributor' = ANY(vo.tags) AND vo.owner_actor_id IS NOT NULL);

-- (2) The outfits.

-- Abraham Warren (farmer) (worn by Abraham Warren): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 32}},
    {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 37}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 19}},
    {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 37}},
    {"sheet": "res://assets/characters/layers/hat_low.png", "ramps": {"c4": 37, "c3": 3}}
  ]'::jsonb
 WHERE id = '691f0c01-0000-4000-8000-000000000001' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 19}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"hair": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 3, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_boaterhat_00d.png"}
  ]'::jsonb;

-- Anne Walker (worn by Anne Walker): curved figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body_curved.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 1}},
    {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 32}},
    {"sheet": "res://assets/characters/layers/cape_curved.png", "ramps": {"c3": 0}},
    {"sheet": "res://assets/characters/layers/hair_bound.png", "ramps": {"hair": 58}}
  ]'::jsonb
 WHERE id = 'ac6bf420-1855-5fc6-909e-19bf26e9e109' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longskirt_00a.png"},
    {"ramps": {"c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"hair": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longbound_00.png"}
  ]'::jsonb;

-- Constable Gideon Marsh (farmer) (worn by Constable Gideon Marsh): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/cloak_back.png", "ramps": {"c3": 29}, "behind": true},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/cuffed_boots.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/cloak.png", "ramps": {"c3": 29}},
    {"sheet": "res://assets/characters/layers/cape.png", "ramps": {"c3": 29}},
    {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 3}},
    {"sheet": "res://assets/characters/layers/hat_felt.png", "ramps": {"c4": 37, "c3": 3}}
  ]'::jsonb
 WHERE id = '809f0c01-0000-4000-8000-000000000001' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakwithmantleplain_00b.png", "behind": true},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_cuffedboots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakwithmantleplain_00b.png"},
    {"ramps": {"hair": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 3, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb;

-- Constance Scott (worn by Constance Scott): curved figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body_curved.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 2}},
    {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/cape_curved.png", "ramps": {"c3": 48}},
    {"sheet": "res://assets/characters/layers/hair_bob.png", "ramps": {"hair": 58}}
  ]'::jsonb
 WHERE id = '8f422b91-9b0a-5078-8231-01fc98379090' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longskirt_00a.png"},
    {"ramps": {"c4": 27}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"hair": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bob1_00.png"}
  ]'::jsonb;

-- Elizabeth Ellis (worn by Elizabeth Ellis): curved figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body_curved.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 5}},
    {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 5}},
    {"sheet": "res://assets/characters/layers/coif.png", "ramps": {"c4": 25}}
  ]'::jsonb
 WHERE id = 'b8d9a608-5a39-5c7a-b75d-31a8bb02bf18' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 5}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longdressboobs_00a.png"},
    {"ramps": {"c4": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_headscarf_00b_e.png"}
  ]'::jsonb;

-- Ezekiel Crane (worn by Ezekiel Crane): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 5}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 32}},
    {"sheet": "res://assets/characters/layers/gloves.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/hair_cropped.png", "ramps": {"hair": 3}}
  ]'::jsonb
 WHERE id = 'd54929e0-d2c7-55bd-b507-ee05caa515e7' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 5}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 29}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"hair": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"}
  ]'::jsonb;

-- Jefferey (worn by Jefferey): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 22}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 37}}
  ]'::jsonb
 WHERE id = '963953d1-8ce6-514a-ac95-12c87c05a81a' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 22}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"hair": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"}
  ]'::jsonb;

-- Lewis Walker (worn by Lewis Walker): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 11}},
    {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 26}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 32}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 11}},
    {"sheet": "res://assets/characters/layers/gloves.png", "ramps": {"c4": 24}}
  ]'::jsonb
 WHERE id = 'ab11ce96-73b2-5b11-89e9-f7d32a4f4cd7' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 11}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 23}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 6}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 24}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"}
  ]'::jsonb;

-- Moses James (worn by Moses James): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 2}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 23}},
    {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 26}},
    {"sheet": "res://assets/characters/layers/belt.png", "ramps": {"c3": 28, "tool_metal": 1}},
    {"sheet": "res://assets/characters/layers/hair_bushy.png", "ramps": {"hair": 58}},
    {"sheet": "res://assets/characters/layers/hat_straw.png", "ramps": {"c4": 29, "c3": 26}}
  ]'::jsonb
 WHERE id = 'fa63bb9c-1b39-569f-9ee3-e5710743a88b' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 23}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 20}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 28}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_suspenders_00a.png"},
    {"ramps": {"hair": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"},
    {"ramps": {"c3": 26, "c4": 29}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_strawhat_00d.png"}
  ]'::jsonb;

-- Nathaniel Cole (worn by Nathaniel Cole): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 32}},
    {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 1}},
    {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 2}},
    {"sheet": "res://assets/characters/layers/hat_felt.png", "ramps": {"c4": 2, "c3": 32}}
  ]'::jsonb
 WHERE id = '792e31d5-885d-5d11-b498-2399556bb4a9' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"hair": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 32, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb;

-- Patience Walker (worn by Patience Walker): curved figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body_curved.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 3}},
    {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 48}},
    {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 48}},
    {"sheet": "res://assets/characters/layers/neckerchief_curved.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/hair_bound.png", "ramps": {"hair": 24}}
  ]'::jsonb
 WHERE id = 'c9d7363e-40c3-5b3c-84ce-e581ba8797b5' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirtboobs_00a.png"},
    {"ramps": {"c3": 28}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_longdressboobs_00a.png"},
    {"ramps": {"c4": 25}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 24}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longbound_00.png"}
  ]'::jsonb;

-- Silence Walker (worn by Silence Walker): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 1}},
    {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 29}},
    {"sheet": "res://assets/characters/layers/belt.png", "ramps": {"c3": 32, "tool_metal": 1}},
    {"sheet": "res://assets/characters/layers/hair_bushy.png", "ramps": {"hair": 27}}
  ]'::jsonb
 WHERE id = '4257a681-3f1b-57f1-98b9-aa6b04d6951c' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 28}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_suspenders_00a.png"},
    {"ramps": {"hair": 27}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"}
  ]'::jsonb;

-- Visitor factor (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 2}},
    {"sheet": "res://assets/characters/layers/cloak_back.png", "ramps": {"c3": 1}, "behind": true},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/cuffed_boots.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 41}},
    {"sheet": "res://assets/characters/layers/cloak.png", "ramps": {"c3": 1}},
    {"sheet": "res://assets/characters/layers/cape.png", "ramps": {"c3": 1}},
    {"sheet": "res://assets/characters/layers/gloves.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 36}},
    {"sheet": "res://assets/characters/layers/hat_felt.png", "ramps": {"c4": 3, "c3": 41}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000001' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakwithmantleplain_00b.png", "behind": true},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_cuffedboots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakwithmantleplain_00b.png"},
    {"ramps": {"hair": 36}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 41, "c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb;

-- Visitor messenger (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 3}},
    {"sheet": "res://assets/characters/layers/cloak_back.png", "ramps": {"c3": 21}, "behind": true},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 20}},
    {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 37}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/cloak.png", "ramps": {"c3": 21}},
    {"sheet": "res://assets/characters/layers/gloves.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/hair_cropped.png", "ramps": {"hair": 37}},
    {"sheet": "res://assets/characters/layers/hat_felt.png", "ramps": {"c4": 37, "c3": 33}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000006' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3, "c4": 22}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakplain_00d.png", "behind": true},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 20}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 3, "c4": 22}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakplain_00d.png"},
    {"ramps": {"hair": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"},
    {"ramps": {"c3": 33, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb;

-- Visitor musician (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 8}},
    {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 0}},
    {"sheet": "res://assets/characters/layers/buckled_shoes.png", "ramps": {"c4": 41, "tool_metal": 1}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 13}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 36}},
    {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 41}},
    {"sheet": "res://assets/characters/layers/hair_long.png", "ramps": {"hair": 34}},
    {"sheet": "res://assets/characters/layers/hat_soft.png", "ramps": {"c4": 8, "c3": 36}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000007' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_sockshigh_00a.png"},
    {"ramps": {"c3": 13}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 36}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 34}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longwavy_00.png"},
    {"ramps": {"c3": 36, "c4": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb;

-- Visitor preacher (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/shoes.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/cape.png", "ramps": {"c3": 1}},
    {"sheet": "res://assets/characters/layers/hair_bushy.png", "ramps": {"hair": 58}},
    {"sheet": "res://assets/characters/layers/hat_felt.png", "ramps": {"c4": 3, "c3": 3}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000008' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"hair": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"},
    {"ramps": {"c3": 3, "c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb;

-- Visitor scholar (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 4}},
    {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 0}},
    {"sheet": "res://assets/characters/layers/buckled_shoes.png", "ramps": {"c4": 59, "tool_metal": 1}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 1}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 42}},
    {"sheet": "res://assets/characters/layers/cape.png", "ramps": {"c3": 9}},
    {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 2}},
    {"sheet": "res://assets/characters/layers/spectacles.png", "ramps": {"tool_metal": 3}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000009' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 4}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 42}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_mantleplain_00b.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/12face/fbas_12face_glasses_00a.png"},
    {"ramps": {"hair": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"}
  ]'::jsonb;

-- Visitor surgeon (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 5}},
    {"sheet": "res://assets/characters/layers/cloak_back.png", "ramps": {"c3": 1}, "behind": true},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/cuffed_boots.png", "ramps": {"c4": 36}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/cloak.png", "ramps": {"c3": 1}},
    {"sheet": "res://assets/characters/layers/gloves.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/hair_cropped.png", "ramps": {"hair": 3}},
    {"sheet": "res://assets/characters/layers/hat_soft.png", "ramps": {"c4": 2, "c3": 3}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000010' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 5}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 42, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/00undr/fbas_00undr_cloakplain_00d.png", "behind": true},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_cuffedboots_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c3": 42, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_cloakplain_00d.png"},
    {"ramps": {"hair": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"},
    {"ramps": {"c3": 3, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb;

-- Visitor trader blue (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 1}},
    {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 0}},
    {"sheet": "res://assets/characters/layers/buckled_shoes.png", "ramps": {"c4": 59, "tool_metal": 1}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 1}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 13}},
    {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 8}},
    {"sheet": "res://assets/characters/layers/hair_bound.png", "ramps": {"hair": 31}},
    {"sheet": "res://assets/characters/layers/hat_low.png", "ramps": {"c4": 3, "c3": 13}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000002' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 1}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 13}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 8}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 31}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_longbound_00.png"},
    {"ramps": {"c3": 13, "c4": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_boaterhat_00d.png"}
  ]'::jsonb;

-- Visitor trader green (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 7}},
    {"sheet": "res://assets/characters/layers/buckled_shoes.png", "ramps": {"c4": 37, "tool_metal": 1}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 32}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 17}},
    {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 12}},
    {"sheet": "res://assets/characters/layers/hair_bushy.png", "ramps": {"hair": 29}},
    {"sheet": "res://assets/characters/layers/hat_soft.png", "ramps": {"c4": 37, "c3": 16}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000003' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 7}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 32}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 17}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 12}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 29}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bushy_00.png"},
    {"ramps": {"c3": 16, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_floppyhat_00d.png"}
  ]'::jsonb;

-- Visitor trader orange (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 31}},
    {"sheet": "res://assets/characters/layers/boots.png", "ramps": {"c4": 37}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 37}},
    {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 41}},
    {"sheet": "res://assets/characters/layers/gloves.png", "ramps": {"c4": 40}},
    {"sheet": "res://assets/characters/layers/hair.png", "ramps": {"hair": 39}},
    {"sheet": "res://assets/characters/layers/hat_felt.png", "ramps": {"c4": 37, "c3": 36}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000005' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 33}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_boots_00a.png"},
    {"ramps": {"c3": 31}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 31}, "sheet": "/tilesets/mana-seed/farmer/sheets/09hand/fbas_09hand_gloves_00a.png"},
    {"ramps": {"c3": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 41}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 39}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_dapper_00.png"},
    {"ramps": {"c3": 36, "c4": 37}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_cowboyhat_00d.png"}
  ]'::jsonb;

-- Visitor trader purple (farmer): straight figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body.png", "ramps": {"skin": 6}},
    {"sheet": "res://assets/characters/layers/stockings.png", "ramps": {"c3": 0}},
    {"sheet": "res://assets/characters/layers/buckled_shoes.png", "ramps": {"c4": 57, "tool_metal": 1}},
    {"sheet": "res://assets/characters/layers/breeches.png", "ramps": {"c3": 3}},
    {"sheet": "res://assets/characters/layers/shirt.png", "ramps": {"c4": 0}},
    {"sheet": "res://assets/characters/layers/waistcoat.png", "ramps": {"c3": 44}},
    {"sheet": "res://assets/characters/layers/neckerchief.png", "ramps": {"c4": 50}},
    {"sheet": "res://assets/characters/layers/hair_cropped.png", "ramps": {"hair": 34}},
    {"sheet": "res://assets/characters/layers/hat_low.png", "ramps": {"c4": 2, "c3": 44}}
  ]'::jsonb
 WHERE id = '783f0c01-0000-4000-8000-000000000004' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 6}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/02sock/fbas_02sock_stockings_00a.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/04lwr1/fbas_04lwr1_longpants_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 44}, "sheet": "/tilesets/mana-seed/farmer/sheets/07fot2/fbas_07fot2_curlytoeshoes_00a.png"},
    {"ramps": {"c3": 44}, "sheet": "/tilesets/mana-seed/farmer/sheets/10outr/fbas_10outr_vest_00a.png"},
    {"ramps": {"c4": 50}, "sheet": "/tilesets/mana-seed/farmer/sheets/11neck/fbas_11neck_scarf_00b.png"},
    {"ramps": {"hair": 34}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_flattop_00.png"},
    {"ramps": {"c3": 44, "c4": 2}, "sheet": "/tilesets/mana-seed/farmer/sheets/14head/fbas_14head_boaterhat_00d.png"}
  ]'::jsonb;

-- Wendy (worn by Wendy): curved figure
UPDATE public.npc_sprite
   SET sheet = 'res://assets/characters/layers/body_curved.png', frame_width = 128, frame_height = 128, pack_id = NULL,
       render_scale = 1.0, anchor_y = 0.6875, rig = 'salem_base',
       layers = '[
    {"sheet": "res://assets/characters/layers/body_curved.png", "ramps": {"skin": 0}},
    {"sheet": "res://assets/characters/layers/shoes_curved.png", "ramps": {"c4": 59}},
    {"sheet": "res://assets/characters/layers/shirt_curved.png", "ramps": {"c4": 25}},
    {"sheet": "res://assets/characters/layers/skirt_curved.png", "ramps": {"c3": 0}},
    {"sheet": "res://assets/characters/layers/bodice_curved.png", "ramps": {"c3": 0}},
    {"sheet": "res://assets/characters/layers/hair_bob_fringe.png", "ramps": {"hair": 39}}
  ]'::jsonb
 WHERE id = 'e874a43d-67ba-5bbd-9c3a-bf377ef18eba' AND rig = 'farmer_base'
   AND layers = '[
    {"ramps": {"skin": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/01body/fbas_01body_human_00.png"},
    {"ramps": {"c3": 3}, "sheet": "/tilesets/mana-seed/farmer/sheets/03fot1/fbas_03fot1_shoes_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/05shrt/fbas_05shrt_longshirt_00a.png"},
    {"ramps": {"c3": 0}, "sheet": "/tilesets/mana-seed/farmer/sheets/08lwr3/fbas_08lwr3_frillydress_00a.png"},
    {"ramps": {"hair": 39}, "sheet": "/tilesets/mana-seed/farmer/sheets/13hair/fbas_13hair_bob2_00.png"}
  ]'::jsonb;


-- What did not convert, named with ids in the deploy log:
--   * a row converted here still on the farmer base (re-dressed since the
--     conversion was generated);
--   * any row an actor wears on the farmer base;
--   * any farmer-base row named as a visitor look: the engine resolves a
--     visitor's sprite by name (engine/sim/visitor.go visitorSpriteID, any
--     row of that name), so a row by that name under another id would still
--     dress visitors in the old art.
-- The deploy goes on, since such a row still draws (the client keeps the
-- farmer base until LLM-966's cleanup slice, which needs all three empty
-- first). John Ellis's unused old row is in none of them.
DO $$
DECLARE
    left_over text;
BEGIN
    SELECT string_agg(t.name || ' ' || t.id, ', ') INTO left_over
      FROM (VALUES
        ('691f0c01-0000-4000-8000-000000000001'::uuid, 'Abraham Warren (farmer)'),
        ('ac6bf420-1855-5fc6-909e-19bf26e9e109'::uuid, 'Anne Walker'),
        ('809f0c01-0000-4000-8000-000000000001'::uuid, 'Constable Gideon Marsh (farmer)'),
        ('8f422b91-9b0a-5078-8231-01fc98379090'::uuid, 'Constance Scott'),
        ('b8d9a608-5a39-5c7a-b75d-31a8bb02bf18'::uuid, 'Elizabeth Ellis'),
        ('d54929e0-d2c7-55bd-b507-ee05caa515e7'::uuid, 'Ezekiel Crane'),
        ('963953d1-8ce6-514a-ac95-12c87c05a81a'::uuid, 'Jefferey'),
        ('ab11ce96-73b2-5b11-89e9-f7d32a4f4cd7'::uuid, 'Lewis Walker'),
        ('fa63bb9c-1b39-569f-9ee3-e5710743a88b'::uuid, 'Moses James'),
        ('792e31d5-885d-5d11-b498-2399556bb4a9'::uuid, 'Nathaniel Cole'),
        ('c9d7363e-40c3-5b3c-84ce-e581ba8797b5'::uuid, 'Patience Walker'),
        ('4257a681-3f1b-57f1-98b9-aa6b04d6951c'::uuid, 'Silence Walker'),
        ('783f0c01-0000-4000-8000-000000000001'::uuid, 'Visitor factor (farmer)'),
        ('783f0c01-0000-4000-8000-000000000006'::uuid, 'Visitor messenger (farmer)'),
        ('783f0c01-0000-4000-8000-000000000007'::uuid, 'Visitor musician (farmer)'),
        ('783f0c01-0000-4000-8000-000000000008'::uuid, 'Visitor preacher (farmer)'),
        ('783f0c01-0000-4000-8000-000000000009'::uuid, 'Visitor scholar (farmer)'),
        ('783f0c01-0000-4000-8000-000000000010'::uuid, 'Visitor surgeon (farmer)'),
        ('783f0c01-0000-4000-8000-000000000002'::uuid, 'Visitor trader blue (farmer)'),
        ('783f0c01-0000-4000-8000-000000000003'::uuid, 'Visitor trader green (farmer)'),
        ('783f0c01-0000-4000-8000-000000000005'::uuid, 'Visitor trader orange (farmer)'),
        ('783f0c01-0000-4000-8000-000000000004'::uuid, 'Visitor trader purple (farmer)'),
        ('e874a43d-67ba-5bbd-9c3a-bf377ef18eba'::uuid, 'Wendy')
      ) AS t(id, name)
      JOIN public.npc_sprite s ON s.id = t.id
     WHERE s.rig = 'farmer_base';
    IF left_over IS NOT NULL THEN
        RAISE WARNING 'LLM-966-wardrobe: changed since the conversion, not converted: %', left_over;
    END IF;
    SELECT string_agg(DISTINCT s.name || ' ' || s.id, ', ') INTO left_over
      FROM public.actor a
      JOIN public.npc_sprite s ON s.id = a.sprite_id
     WHERE s.rig = 'farmer_base';
    IF left_over IS NOT NULL THEN
        RAISE WARNING 'LLM-966-wardrobe: still worn on the farmer base: %', left_over;
    END IF;
    SELECT string_agg(s.name || ' ' || s.id, ', ') INTO left_over
      FROM public.npc_sprite s
     WHERE s.rig = 'farmer_base'
       AND s.name IN ('Visitor factor (farmer)', 'Visitor messenger (farmer)', 'Visitor musician (farmer)', 'Visitor preacher (farmer)', 'Visitor scholar (farmer)', 'Visitor surgeon (farmer)', 'Visitor trader blue (farmer)', 'Visitor trader green (farmer)', 'Visitor trader orange (farmer)', 'Visitor trader purple (farmer)');
    IF left_over IS NOT NULL THEN
        RAISE WARNING 'LLM-966-wardrobe: visitor looks still on the farmer base: %', left_over;
    END IF;
END $$;

COMMIT;
