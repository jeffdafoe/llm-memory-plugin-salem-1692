-- LLM-1051: the mill well drinks like the town well.
--
-- The town well's thirst row (object 019d79ef-d9df-73d7-967a-dc202ceaf624) is a
-- -8 gulp plus a dwell of -1 every 2 minutes (ZBBS-172, now in the baseline).
-- The mill well (object 79bdbf96-b939-4216-8b99-de26e63e907b, asset Well
-- (Bucket) afc2110d-e882-461b-91c5-abb363a76476) has the -8 gulp and no dwell:
-- it was first meant only to supply the mill. Its rows were authored live; no
-- earlier migration writes them. Jeff (2026-11-30): it becomes a normal well.
--
-- 1. The mill well's thirst row gets dwell_amount -1, dwell_period_minutes 2.
--    Only the dwell changes; its amount (-8 in the live read) and its
--    infinite supply stay as they are.
-- 2. The Well (Bucket) asset's refresh default (asset_refresh_default, LLM-363)
--    gets the same thirst row, so a new bucket well matches the mill well. The
--    mill well's thirst row is copied as the default, the way LLM-363's
--    backfill copied rows (available seeds to max). If the asset already has a
--    thirst default, every column of it is replaced by that copy.
-- No other row changes: not the water yield row (the mill's supply), not the
-- town well, not any other well or asset.
--
-- If the object is not in this database (a fresh install, the test replay),
-- the migration changes nothing and says so in a NOTICE. If the object is
-- there but is not a Well (Bucket), or has no thirst row, the ids or the live
-- data are not what this was written against, and it aborts. If the object is
-- a Well (Bucket) but the asset row is gone (village_object.asset_id has no
-- FK), it changes nothing and says so in a NOTICE.
--
-- object_refresh is ENGINE-OWNED: the checkpoint writes it back from memory, so
-- this must run with the engine stopped (deploy.sh: stop -> migrate -> start).
-- The engine reads both tables at boot, so the change takes effect at the
-- restart. Rerun-safe: a second run sets the same values.

BEGIN;

DO $$
DECLARE
    mill_well CONSTANT uuid := '79bdbf96-b939-4216-8b99-de26e63e907b';
    bucket_well CONSTANT uuid := 'afc2110d-e882-461b-91c5-abb363a76476';
    well_asset uuid;
BEGIN
    SELECT asset_id INTO well_asset FROM village_object WHERE id = mill_well;
    IF NOT FOUND THEN
        RAISE NOTICE 'LLM-1051: mill well object % is not in this database; nothing changed', mill_well;
        RETURN;
    END IF;
    IF well_asset IS DISTINCT FROM bucket_well THEN
        RAISE EXCEPTION 'LLM-1051: object % is asset %, not Well (Bucket) % (stale id?)', mill_well, well_asset, bucket_well;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM asset WHERE id = bucket_well) THEN
        RAISE NOTICE 'LLM-1051: Well (Bucket) asset % is not in this database; nothing changed', bucket_well;
        RETURN;
    END IF;

    UPDATE object_refresh
       SET dwell_amount         = -1,
           dwell_period_minutes = 2
     WHERE object_id = mill_well
       AND attribute = 'thirst';
    IF NOT FOUND THEN
        RAISE EXCEPTION 'LLM-1051: mill well % has no thirst refresh row to give a dwell', mill_well;
    END IF;

    -- The partial unique index asset_refresh_default_attribute_key is the
    -- conflict target. On a conflict the existing default keeps its id and
    -- takes every other column of the copy.
    INSERT INTO asset_refresh_default (
        asset_id, attribute, amount, available_quantity, max_quantity,
        refresh_mode, refresh_period_hours, dwell_amount, dwell_period_minutes, gather_item)
    SELECT bucket_well, orf.attribute, orf.amount, orf.max_quantity, orf.max_quantity,
           orf.refresh_mode, orf.refresh_period_hours, orf.dwell_amount, orf.dwell_period_minutes,
           NULLIF(btrim(orf.gather_item), '')
      FROM object_refresh orf
     WHERE orf.object_id = mill_well
       AND orf.attribute = 'thirst'
    ON CONFLICT (asset_id, attribute) WHERE attribute IS NOT NULL
    DO UPDATE SET amount               = EXCLUDED.amount,
                  available_quantity   = EXCLUDED.available_quantity,
                  max_quantity         = EXCLUDED.max_quantity,
                  refresh_mode         = EXCLUDED.refresh_mode,
                  refresh_period_hours = EXCLUDED.refresh_period_hours,
                  dwell_amount         = EXCLUDED.dwell_amount,
                  dwell_period_minutes = EXCLUDED.dwell_period_minutes,
                  gather_item          = EXCLUDED.gather_item;
END $$;

COMMIT;
