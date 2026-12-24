-- LLM-1536: the wages of finished jobs that the employer could not pay.
--
-- WHY. A finished job pays all or nothing. When the employer was short, nothing kept what
-- he still owed, so nobody could pay it later. The engine now keeps the debt, and a villager
-- can pay it in full or in part. The checkpoint writes it in the same transaction as the
-- purses, and replaces the whole table each time. The table is nearly always empty.
--
-- labor_id is the number of the job. employer_id and worker_id are soft refs (text, no FK),
-- as in labor_contract: the debt of somebody who is gone is dropped at the next start.
-- coins and goods are what is STILL owed, not the wage as it was agreed. goods has the shape
-- of labor_contract.reward_items: [{"kind": ..., "qty": ...}].
-- No CHECK on the amounts: a refused value would stop the checkpoint of the whole village.
-- The engine owns the rules, and drops a row that it cannot use, with a log line.
--
-- court_case.settled_wages: the unpaid wages that a pay ruling settled, [{labor_id, owed, since}],
-- so that its texts say after a restart too that the rest of such a wage is still owed.
-- '[]' for every other ruling and every older case.
--
-- Starts empty. Jobs that went unpaid before this do not become debts (decided 2026-12-24).
--
-- ENGINE-OWNED TABLE. Apply with the engine STOPPED (stop -> migrate -> start, the
-- standard deploy order). Additive: the old binary knows neither the table nor the column.

BEGIN;

CREATE TABLE IF NOT EXISTS public.wage_debt (
    labor_id    bigint      PRIMARY KEY,
    employer_id text        NOT NULL,
    worker_id   text        NOT NULL,
    coins       integer     NOT NULL,
    goods       jsonb       NOT NULL DEFAULT '[]'::jsonb,
    since       timestamptz NOT NULL CHECK (isfinite(since))
);

ALTER TABLE public.court_case ADD COLUMN IF NOT EXISTS settled_wages jsonb NOT NULL DEFAULT '[]'::jsonb;

COMMIT;
