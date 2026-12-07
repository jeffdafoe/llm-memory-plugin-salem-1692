-- LLM-1266: an order can end because the magistrates ordered its seller to pay
-- its buyer. The court's payment takes the place of the order, so the engine
-- closes it as 'closed_by_court' (no refund) instead of leaving it to lapse and
-- refund a second time. Widen the fulfillment_status CHECK to allow it.
-- Convergent: a rerun drops and re-adds the same constraint.

BEGIN;

ALTER TABLE pay_ledger DROP CONSTRAINT IF EXISTS pay_ledger_fulfillment_status_check;
ALTER TABLE pay_ledger ADD CONSTRAINT pay_ledger_fulfillment_status_check
    CHECK (fulfillment_status IN ('pending', 'ready', 'delivered', 'expired', 'closed_by_court'));

COMMIT;
