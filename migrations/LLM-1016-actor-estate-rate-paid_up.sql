-- LLM-1016: actor.estate_rate_paid_coins / estate_rate_paid_by / estate_rate_paid_at
-- — the last estate-rate collection taken from a business owner's purse
-- (sim.Actor.EstateRatePaid).
--
-- WHY. The constable's rounds take the rate outside the owner's turn, and the
-- ring entry that names it leaves her prompt after 30 minutes. The purse line in
-- "## You" now states the collection for the rest of that game-day. It is
-- checkpointed with the coin it explains, so a restart cannot leave the purse
-- lighter and the explanation lost.
--
-- ENGINE-OWNED TABLE (actor). Apply with the engine STOPPED (stop -> migrate ->
-- start, the standard deploy order): the old binary's checkpoint does not write
-- these columns and the new binary's does.

BEGIN;

ALTER TABLE actor ADD COLUMN IF NOT EXISTS estate_rate_paid_coins integer;
ALTER TABLE actor ADD COLUMN IF NOT EXISTS estate_rate_paid_by text;
ALTER TABLE actor ADD COLUMN IF NOT EXISTS estate_rate_paid_at timestamp with time zone;

COMMIT;
