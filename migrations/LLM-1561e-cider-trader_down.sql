-- LLM-1561, part 5, down: no trader for the cider mill.

ALTER TABLE world_state DROP COLUMN IF EXISTS last_cider_trader_at;
