-- LLM-1051 down: a reset, not an exact restore. The mill well's thirst row
-- and the Well (Bucket) thirst default go back to no dwell (a -8 gulp only),
-- which is what the live read of the mill well showed before the up.
--
-- What it does not restore: the up did not record the asset's thirst default
-- before it replaced it (it may have been absent, or held other values). So a
-- default the up inserted stays, and a default the up replaced keeps the
-- copied amount and supply. Either way it then matches the mill well again.
--
-- It clears by value: only a row whose dwell is -1 every 2 minutes changes, so
-- a different dwell set by hand after the up is kept. Nothing records who
-- wrote a -1/2 dwell, so a hand-set -1/2 is cleared too.
--
-- It changes nothing (NOTICE) where the up would have changed nothing: the
-- object is missing, is not a Well (Bucket), or has no thirst row, or the
-- asset is missing.
--
-- Same engine-stopped rule as the up. Rerun-safe.

BEGIN;

DO $$
DECLARE
    mill_well CONSTANT uuid := '79bdbf96-b939-4216-8b99-de26e63e907b';
    bucket_well CONSTANT uuid := 'afc2110d-e882-461b-91c5-abb363a76476';
BEGIN
    IF NOT EXISTS (SELECT 1 FROM village_object WHERE id = mill_well AND asset_id = bucket_well)
       OR NOT EXISTS (SELECT 1 FROM object_refresh WHERE object_id = mill_well AND attribute = 'thirst')
       OR NOT EXISTS (SELECT 1 FROM asset WHERE id = bucket_well) THEN
        RAISE NOTICE 'LLM-1051 down: mill well % with a thirst row, as a Well (Bucket) %, is not in this database; nothing changed', mill_well, bucket_well;
        RETURN;
    END IF;

    UPDATE object_refresh
       SET dwell_amount         = NULL,
           dwell_period_minutes = NULL
     WHERE object_id = mill_well
       AND attribute = 'thirst'
       AND dwell_amount = -1
       AND dwell_period_minutes = 2;

    UPDATE asset_refresh_default
       SET dwell_amount         = NULL,
           dwell_period_minutes = NULL
     WHERE asset_id = bucket_well
       AND attribute = 'thirst'
       AND dwell_amount = -1
       AND dwell_period_minutes = 2;
END $$;

COMMIT;
