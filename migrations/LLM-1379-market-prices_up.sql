-- LLM-1379: the market price of each good, remembered across restarts.
--
-- The engine works out one market price per good for the whole village from
-- supply and demand (engine pricing.go / pricing_recompute.go), every
-- pricing_recompute_interval_seconds. A price moves at most
-- pricing_max_step_pct_per_day (10%) a day, and the village restarts several
-- times a day for deploys, so a price held only in memory would be reset to its
-- reference before it could go anywhere. It rides world_state with the rest of
-- the checkpointed environment as a jsonb object keyed by good:
-- {"iron": {"price": 6.4, "rule": "market_up", "limit": "step_cap",
-- "updated_at": "..."}}. An empty object is the no-prices state; every good
-- then starts at its reference.
--
-- The pricing_* knobs are registry settings with compiled defaults; they need
-- no setting rows here, are live-tunable through the umbilical
-- (/settings/set), and persist on the next checkpoint.
--
-- ENGINE-OWNED table; deploy.sh runs stop -> migrate -> start, so this applies
-- engine-STOPPED. Rerun-safe: ADD COLUMN IF NOT EXISTS. Loud validation at the
-- end.

BEGIN;

ALTER TABLE world_state ADD COLUMN IF NOT EXISTS market_prices jsonb NOT NULL DEFAULT '{}'::jsonb;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
                    WHERE table_name = 'world_state' AND column_name = 'market_prices') THEN
        RAISE EXCEPTION 'LLM-1379: world_state.market_prices missing after ALTER';
    END IF;
END $$;

COMMIT;
