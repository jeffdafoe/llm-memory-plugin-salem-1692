-- LLM-1642 down: drop the players' letters. They are gone, also the kept ones, and nobody
-- is told again. Same engine-stopped caveat as the up.

BEGIN;

DROP TABLE IF EXISTS public.attention_seen;
DROP TABLE IF EXISTS public.player_letter;

COMMIT;
