-- LLM-1210 down: every state's light is one light again. Run it with the engine
-- of before LLM-1210 (the newer one reads the column).

BEGIN;

ALTER TABLE asset_state_light DROP COLUMN IF EXISTS pair_offset_x;

COMMIT;
