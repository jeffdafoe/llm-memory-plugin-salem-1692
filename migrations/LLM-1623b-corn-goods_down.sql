-- LLM-1623 down: no corn in the village. Fails while somebody holds one of the three goods or
-- an old sale names one (the foreign keys of item_kind). The goods go, so every trade line for
-- them goes too. A price pin or a journeycake that was changed since stays as it is, and while
-- something else is still made of corn the down fails.

BEGIN;

LOCK TABLE actor_attribute, item_kind, item_recipe, item_satisfies, object_refresh, setting, village_object IN SHARE ROW EXCLUSIVE MODE;

DELETE FROM object_refresh WHERE object_id = '16230000-0000-4000-8000-0000000000c1';
DELETE FROM village_object WHERE id = '16230000-0000-4000-8000-0000000000c1';
UPDATE item_recipe SET inputs = '[{"item": "flour", "qty": 2}, {"item": "water", "qty": 2}]', updated_at = now()
 WHERE output_item = 'journeycake' AND inputs = '[{"item": "cornmeal", "qty": 2}, {"item": "water", "qty": 2}]';
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM item_recipe r, jsonb_array_elements(r.inputs) i
                WHERE i->>'item' IN ('corn', 'cornmeal', 'hasty_pudding') AND r.output_item NOT IN ('corn', 'cornmeal', 'hasty_pudding')) THEN
        RAISE EXCEPTION 'LLM-1623: something is still made of corn';
    END IF;
END $$;
UPDATE actor_attribute t
   SET params = jsonb_set(t.params, '{restock}', COALESCE((SELECT jsonb_agg(e ORDER BY n) FROM jsonb_array_elements(t.params->'restock') WITH ORDINALITY v (e, n)
                                                            WHERE e->>'item' NOT IN ('corn', 'cornmeal', 'hasty_pudding')), '[]'))
 WHERE t.params->'restock' @> '[{"item": "corn"}]' OR t.params->'restock' @> '[{"item": "cornmeal"}]' OR t.params->'restock' @> '[{"item": "hasty_pudding"}]';
UPDATE setting SET value = (value::jsonb - 'corn')::text WHERE key = 'pricing_overrides' AND btrim(value) <> '' AND value::jsonb->'corn' = '{"pin": 2}';
UPDATE setting SET value = (value::jsonb - 'cornmeal')::text WHERE key = 'pricing_overrides' AND btrim(value) <> '' AND value::jsonb->'cornmeal' = '{"pin": 5}';
DELETE FROM item_recipe WHERE output_item IN ('corn', 'cornmeal', 'hasty_pudding');
DELETE FROM item_satisfies WHERE item_kind = 'hasty_pudding';
DELETE FROM item_kind WHERE name IN ('corn', 'cornmeal', 'hasty_pudding');

COMMIT;
