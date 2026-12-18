-- LLM-1379 rollback: drop the remembered market prices.
--
-- Harmless to the village: in this part of LLM-1379 no prompt reads the price,
-- and the engine starts every good at its reference again. The pricing_*
-- setting rows, if any were written, are left in place; an engine without
-- LLM-1379 does not read them. Engine-STOPPED like the up (deploy.sh stop ->
-- migrate -> start).

BEGIN;

ALTER TABLE world_state DROP COLUMN IF EXISTS market_prices;

COMMIT;
