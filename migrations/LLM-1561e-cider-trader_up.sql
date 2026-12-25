-- LLM-1561, part 5: a trader from out of town comes to the cider mill about once a week.
-- He buys a keg for coin, and in the months without apples he brings some
-- (engine/sim/cider_trader.go).
--
-- This keeps when he last came, so that a restart does not bring him again. NULL is never.
-- How often he comes is the setting cider_trader_days (7; 0 turns him off); it needs no row.
--
-- world_state is engine-owned: stop, migrate, start. It can be rerun.

ALTER TABLE world_state ADD COLUMN IF NOT EXISTS last_cider_trader_at timestamp with time zone;
