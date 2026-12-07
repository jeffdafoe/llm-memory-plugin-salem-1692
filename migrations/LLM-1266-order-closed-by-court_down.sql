-- LLM-1266 down: back to the four fulfillment states, and no ended_orders on a
-- case. An order the court closed reads 'expired' after this — it is ended,
-- which is the nearest of the four; its coin was settled by the court's
-- payment, and an 'expired' row is never reloaded or refunded again. The
-- `ruled` rows in agent_action_log still name the ended orders.
-- Convergent: a rerun finds no 'closed_by_court' rows and no column.

BEGIN;

ALTER TABLE pay_ledger DROP CONSTRAINT IF EXISTS pay_ledger_fulfillment_status_check;
UPDATE pay_ledger SET fulfillment_status = 'expired' WHERE fulfillment_status = 'closed_by_court';
ALTER TABLE pay_ledger ADD CONSTRAINT pay_ledger_fulfillment_status_check
    CHECK (fulfillment_status IN ('pending', 'ready', 'delivered', 'expired'));

ALTER TABLE court_case DROP COLUMN IF EXISTS ended_orders;

COMMIT;
