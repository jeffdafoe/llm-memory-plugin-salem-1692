-- LLM-1210: the double lamp post (Lamp Post 2) glows as two single lamps.
--
-- A state has one light row. pair_offset_x makes it two equal lights, that many
-- world pixels left and right of the light's offset; 0 (every other light)
-- stays one. Lamp Post 2's lanterns hang 32 world pixels each side of the post
-- (tools/tree-art/lamps.py), and its light values already equal Lamp Post's.
--
-- Lamp Post 2 is live-only (no migration creates it), so a fresh database gets
-- the column and no row change. ENGINE-OWNED data, read at boot; deploy.sh runs
-- stop -> migrate -> start. Convergent.

BEGIN;

ALTER TABLE asset_state_light ADD COLUMN IF NOT EXISTS pair_offset_x integer DEFAULT 0 NOT NULL;

DO $$
BEGIN
    UPDATE asset_state_light l
       SET pair_offset_x = 32
      FROM asset_state s
     WHERE s.id = l.state_id
       AND s.asset_id = '3741d509-61b5-4823-926a-da4add56fc15'
       AND s.state = 'lit';
    IF NOT FOUND AND EXISTS (SELECT 1 FROM asset WHERE id = '3741d509-61b5-4823-926a-da4add56fc15') THEN
        RAISE EXCEPTION 'LLM-1210: Lamp Post 2 has no lit light';
    END IF;
END $$;

COMMIT;
