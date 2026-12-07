-- LLM-1261 slice 3, down: the Bloomery stops smelting.
--
-- Reverses the trade LLM-1261-smelting_up.sql sets up, and loses nothing anyone
-- holds or has traded:
--   * the iron recipe goes back to no inputs at 1 a hour;
--   * Malcolm's trade list and business manner go (his merchant and
--     businessowner attributes);
--   * the pinned pit's stock row and the pit asset's default go, and nothing
--     else's;
--   * bog_ore itself, its price anchor with it, goes only when nothing still
--     names it: no one holds any (actor_inventory), no trade has recorded it
--     (pay_ledger, scene_quote), and no other source yields it (object_refresh,
--     asset_refresh_default; gather_item has no foreign key to catch that).
--     Otherwise the item stays, with every holding, and a NOTICE says so; it
--     is inert without the recipe.
--
-- Left as they are, on purpose:
--   * Malcolm's agent link, role, coins and whatever he holds. His role marks
--     that he has had his starting purse and kit, so a later up never grants
--     them again. Unlink him through the umbilical (admin/npc/set-agent) if he
--     should go quiet; a later up links him again;
--   * the placements and Malcolm himself, made live;
--   * the factor iron setting. The up cuts it from 10 to 4, but a 4 found here
--     cannot be told from an operator's own 4 set before or after, so the down
--     does not guess: put it back through the umbilical (settings/set) if
--     wanted. A later up cuts a restored 10 to 4 again.
--
-- Like the up, this must run with the engine stopped.

BEGIN;

UPDATE item_recipe
   SET inputs         = '[]'::jsonb,
       output_qty     = 1,
       rate_qty       = 1,
       rate_per_hours = 1,
       updated_at     = now()
 WHERE output_item = 'iron';

DELETE FROM actor_attribute
 WHERE actor_id = '5d6d1163-ffc7-46e2-9e1d-4a65ff0c432f'
   AND slug IN ('merchant', 'businessowner');

DELETE FROM object_refresh
 WHERE object_id = '46877000-5e16-4360-9a3f-e579b4d070a0'
   AND attribute IS NULL AND gather_item = 'bog_ore';
DELETE FROM asset_refresh_default
 WHERE asset_id = 'e36933ce-6874-42bf-8a8e-79be9432878a'
   AND attribute IS NULL AND gather_item = 'bog_ore';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM actor_inventory WHERE item_kind = 'bog_ore')
       OR EXISTS (SELECT 1 FROM pay_ledger WHERE item_kind = 'bog_ore')
       OR EXISTS (SELECT 1 FROM scene_quote WHERE item_kind = 'bog_ore')
       OR EXISTS (SELECT 1 FROM object_refresh WHERE gather_item = 'bog_ore')
       OR EXISTS (SELECT 1 FROM asset_refresh_default WHERE gather_item = 'bog_ore') THEN
        RAISE NOTICE 'LLM-1261 down: bog_ore is still held, traded, or yielded by another source; the item stays';
    ELSE
        -- item_recipe and item_satisfies cascade from item_kind.
        DELETE FROM item_kind WHERE name = 'bog_ore';
    END IF;
END
$$;

COMMIT;
