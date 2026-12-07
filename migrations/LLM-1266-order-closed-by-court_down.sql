-- LLM-1266 down: back to the four fulfillment states. An order the court closed
-- reads 'expired' after this — it is ended, which is the nearest of the four;
-- its coin was settled by the court's payment, and an 'expired' row is never
-- reloaded or refunded again. Convergent: a rerun finds no 'closed_by_court'
-- rows and re-adds the same constraint.

BEGIN;

ALTER TABLE pay_ledger DROP CONSTRAINT IF EXISTS pay_ledger_fulfillment_status_check;
UPDATE pay_ledger SET fulfillment_status = 'expired' WHERE fulfillment_status = 'closed_by_court';
ALTER TABLE pay_ledger ADD CONSTRAINT pay_ledger_fulfillment_status_check
    CHECK (fulfillment_status IN ('pending', 'ready', 'delivered', 'expired'));

COMMIT;
