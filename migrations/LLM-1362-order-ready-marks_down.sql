-- LLM-1362 down: drop pay_ledger.goods_ready_at / word_given_at / agreed_expires_at.
-- Same engine-stopped caveat as the up.

BEGIN;

ALTER TABLE pay_ledger DROP COLUMN IF EXISTS agreed_expires_at;
ALTER TABLE pay_ledger DROP COLUMN IF EXISTS word_given_at;
ALTER TABLE pay_ledger DROP COLUMN IF EXISTS goods_ready_at;

COMMIT;
