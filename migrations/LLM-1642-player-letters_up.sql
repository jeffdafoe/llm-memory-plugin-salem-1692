-- LLM-1642: the players' letters, and what each player has seen on the list "For your
-- attention".
--
-- WHY. Something that happens to a player while he is not in the game (a ruling, an order
-- that lapsed) was told to nobody. It is now a letter that waits for him. The checkpoint
-- writes it in the same transaction as the coins and the orders it tells of, and the engine
-- reads it back at the next start.
--
-- player_letter: position keeps the order of letters that were sent at the same moment.
-- read_at is empty until he has read it. kept: he keeps it, and it never goes by itself.
-- attention_seen: item is the id of a thing on a line of the list: a letter, or the code of
-- a village that asks to join. While a line has an id that is not here, it is new for him.
--
-- actor_id is a soft ref (text, no FK), as in labor_contract: the rows of somebody who is
-- gone are dropped at the next start. No CHECK on kind or lengths: a refused value would
-- stop the checkpoint of the whole village. The engine owns the rules.
--
-- ENGINE-OWNED TABLES. Apply with the engine STOPPED (stop -> migrate -> start, the
-- standard deploy order). Additive: the old binary does not know the tables, and leaves
-- them as they are.

BEGIN;

CREATE TABLE IF NOT EXISTS public.player_letter (
    actor_id text        NOT NULL,
    id       text        NOT NULL,
    position integer     NOT NULL,
    kind     text        NOT NULL,
    title    text        NOT NULL,
    body     text        NOT NULL,
    sent_at  timestamptz NOT NULL CHECK (isfinite(sent_at)),
    read_at  timestamptz CHECK (isfinite(read_at)),
    kept     boolean     NOT NULL DEFAULT false,
    PRIMARY KEY (actor_id, id)
);

CREATE TABLE IF NOT EXISTS public.attention_seen (
    actor_id text        NOT NULL,
    kind     text        NOT NULL,
    item     text        NOT NULL,
    seen_at  timestamptz NOT NULL CHECK (isfinite(seen_at)),
    PRIMARY KEY (actor_id, kind, item)
);

COMMIT;
