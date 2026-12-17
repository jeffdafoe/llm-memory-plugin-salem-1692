-- LLM-1373: the notices that a villager has not been told yet.
--
-- WHY. A change that the engine makes outside a villager's own turn (an order that
-- lapsed, a job that was not paid) waits in his notice inbox until a turn has shown it.
-- A sleeper waits for hours. The inbox was in memory only, so every restart emptied it.
-- The checkpoint now writes it, in the same transaction as purses and packs, and
-- replaces the whole table each time. The table is nearly always empty.
--
-- A table of its own, not a column on actor: a traveler has no row in actor.
-- actor_id is a soft ref (text, no FK), as in labor_contract: the rows of somebody who
-- is gone are dropped at the next start.
-- position keeps the order of the inbox.
-- data is json, not jsonb, because jsonb refuses some text that json takes (a zero
-- byte), and one refused value would stop the checkpoint of the whole village.
-- kind has no CHECK for the same reason. The engine owns the list, and drops a row that
-- it cannot read, with a log line.
-- The CHECK on occurred_at keeps out 'infinity', which no engine writes and which the
-- start could not read.
--
-- ENGINE-OWNED TABLE. Apply with the engine STOPPED (stop -> migrate -> start, the
-- standard deploy order). Additive: the old binary does not know the table.

BEGIN;

CREATE TABLE IF NOT EXISTS public.change_notice (
    position    integer     PRIMARY KEY,
    actor_id    text        NOT NULL,
    kind        text        NOT NULL,
    occurred_at timestamptz NOT NULL CHECK (isfinite(occurred_at)),
    asleep      boolean     NOT NULL,
    data        json        NOT NULL
);

COMMIT;
