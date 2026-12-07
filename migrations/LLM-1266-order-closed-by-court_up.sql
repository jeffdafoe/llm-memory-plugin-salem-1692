-- LLM-1266: a court pay ruling can end open orders the payer still owes the
-- payee — the ones the magistrate names. The court's payment settles them, so
-- the engine closes each as 'closed_by_court' (no refund) instead of leaving it
-- to lapse and refund the buyer a second time.
--
--   * pay_ledger.fulfillment_status — the CHECK gains 'closed_by_court'.
--   * court_case.ended_orders — the orders a ruling ended,
--     [{order_id, goods, paid}], so the parties' standing line can name them
--     after a restart. '[]' for every other ruling and every older case.
--
-- Convergent: a rerun drops and re-adds the same constraint and finds the
-- column there.

BEGIN;

ALTER TABLE pay_ledger DROP CONSTRAINT IF EXISTS pay_ledger_fulfillment_status_check;
ALTER TABLE pay_ledger ADD CONSTRAINT pay_ledger_fulfillment_status_check
    CHECK (fulfillment_status IN ('pending', 'ready', 'delivered', 'expired', 'closed_by_court'));

ALTER TABLE court_case ADD COLUMN IF NOT EXISTS ended_orders jsonb NOT NULL DEFAULT '[]'::jsonb
    CONSTRAINT court_case_ended_orders_check CHECK (jsonb_typeof(ended_orders) = 'array');

COMMIT;
