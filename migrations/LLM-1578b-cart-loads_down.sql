-- LLM-1578 down: an open cart load becomes an ordinary order that the seller hands over.

BEGIN;

ALTER TABLE pay_ledger DROP CONSTRAINT IF EXISTS pay_ledger_cart_fee_check;
ALTER TABLE pay_ledger DROP COLUMN IF EXISTS cart_fee;

COMMIT;
