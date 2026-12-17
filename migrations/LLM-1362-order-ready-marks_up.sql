-- LLM-1362: pay_ledger.goods_ready_at / word_given_at / agreed_expires_at — when the
-- seller came to hold all the goods of a made-to-order order, when a messenger told its
-- buyer, and the deadline the order was placed with.
--
-- WHY. A finished order gets one full shop day before it lapses, counted from the
-- moment it was finished, and the buyer's order line changes when word reaches them.
-- All must outlast a restart: without goods_ready_at every boot would take the order
-- for newly finished and move its deadline again, and without word_given_at the buyer
-- would forget that the goods wait for them. agreed_expires_at is what the buyer's line
-- shows until word comes, so that a deadline that moved does not give it away.
--
-- NULL on every existing row: not finished as far as the record knows, no word given,
-- and expires_at still the deadline it was placed with. The
-- engine marks a finished order itself at its next boot or order sweep.
--
-- ENGINE-OWNED TABLE (pay_ledger). Apply with the engine STOPPED (stop -> migrate ->
-- start, the standard deploy order). Additive: the old binary ignores the columns.

BEGIN;

ALTER TABLE pay_ledger ADD COLUMN IF NOT EXISTS goods_ready_at timestamp with time zone;
ALTER TABLE pay_ledger ADD COLUMN IF NOT EXISTS word_given_at timestamp with time zone;
ALTER TABLE pay_ledger ADD COLUMN IF NOT EXISTS agreed_expires_at timestamp with time zone;

COMMIT;
