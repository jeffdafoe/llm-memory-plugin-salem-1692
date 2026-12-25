-- LLM-1578: pay_ledger.cart_fee, the part of a sale's price that is for the ox cart.
--
-- Wood that is more than a buyer can carry is brought to their business by the
-- lumberyard's ox cart. Such a sale is an open order like a commission, paid in full, and
-- cart_fee (more than 0) is what makes it the cart's to deliver, so it must outlive a
-- restart. 0 on every other row. What the goods themselves cost is
-- offered_amount - cart_fee; the price seed at boot reads that.
--
-- ENGINE-OWNED table; deploy.sh runs stop -> migrate -> start. Rerun-safe.

BEGIN;

ALTER TABLE pay_ledger ADD COLUMN IF NOT EXISTS cart_fee integer NOT NULL DEFAULT 0;

ALTER TABLE pay_ledger DROP CONSTRAINT IF EXISTS pay_ledger_cart_fee_check;
ALTER TABLE pay_ledger ADD CONSTRAINT pay_ledger_cart_fee_check CHECK (cart_fee >= 0 AND (cart_fee = 0 OR cart_fee <= offered_amount));

COMMIT;
