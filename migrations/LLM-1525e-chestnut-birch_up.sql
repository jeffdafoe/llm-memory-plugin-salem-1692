-- LLM-1525: the chestnuts and the birches get new pictures, the last trees to.
--
-- Chestnut Tree, 2 and 3 and Birch Tree, 2 and 3 were drawn by
-- tools/landscape-art/build.py. They are American chestnuts and paper birches
-- from large paintings now: client/assets/trees/american-chestnut-1..3.png and
-- paper-birch-1..3.png, made by tools/landscape-art/broadleaves.py. This file
-- sorts after LLM-1525d-sugar-maple.
--
-- Only the pictures change: each of the eight looks points at its place on the
-- new sheet (136x144 and 96x144 frames; the five still looks lie side by side in
-- the fourth row, so their src_x is not 0). Names, anchors, tags, shade and the
-- placed trees stay as they are.
--
-- chestnut-1..3.png and birch-1..3.png stay in the client: the starter village
-- (starter.sql) draws them.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start.
-- Convergent; a no-op without these trees.

BEGIN;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1525e_asset (asset_id uuid PRIMARY KEY, kind text NOT NULL, sheet text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525e_asset
    SELECT v.* FROM (VALUES
        ('3879a83f-d32b-4b48-a108-f755c212cf0d'::uuid, 'american-chestnut', 'res://assets/trees/american-chestnut-1.png'),
        ('30af7fb9-21cc-40b6-887f-1cb97b4fab86', 'american-chestnut', 'res://assets/trees/american-chestnut-2.png'),
        ('d69cbe25-14a1-4da7-9e48-491be7bf9250', 'american-chestnut', 'res://assets/trees/american-chestnut-3.png'),
        ('1d013a1d-95c3-4d17-86e4-be18ea733528', 'paper-birch',       'res://assets/trees/paper-birch-1.png'),
        ('e5f00663-97a0-44e8-9aa5-75149dde0c5c', 'paper-birch',       'res://assets/trees/paper-birch-2.png'),
        ('9a61e677-a795-48e5-947d-e8ba52aacf5e', 'paper-birch',       'res://assets/trees/paper-birch-3.png')
    ) AS v(asset_id, kind, sheet)
     WHERE EXISTS (SELECT 1 FROM asset WHERE id = v.asset_id);

    -- Where each look lies on a sheet: src_x, src_y, src_w, src_h, frames, fps.
    CREATE TEMP TABLE llm1525e_look (kind text NOT NULL, state text NOT NULL, src_x integer NOT NULL, src_y integer NOT NULL, src_w integer NOT NULL,
                                 src_h integer NOT NULL, frame_count integer NOT NULL, frame_rate double precision NOT NULL,
                                 PRIMARY KEY (kind, state)) ON COMMIT DROP;
    INSERT INTO llm1525e_look VALUES
        ('american-chestnut', 'default',            0,   0, 136, 144, 28, 5),
        ('american-chestnut', 'autumn-clean',       0, 144, 136, 144, 28, 5),
        ('american-chestnut', 'autumn-leaves',      0, 288, 136, 144, 28, 5),
        ('american-chestnut', 'autumn-bare',        0, 432, 136, 144,  1, 0),
        ('american-chestnut', 'winter-clean',     136, 432, 136, 144,  1, 0),
        ('american-chestnut', 'winter-leaves',    272, 432, 136, 144,  1, 0),
        ('american-chestnut', 'winter-snowy-top', 408, 432, 136, 144,  1, 0),
        ('american-chestnut', 'winter-snowy',     544, 432, 136, 144,  1, 0),
        ('paper-birch',       'default',            0,   0,  96, 144, 36, 6),
        ('paper-birch',       'autumn-clean',       0, 144,  96, 144, 36, 6),
        ('paper-birch',       'autumn-leaves',      0, 288,  96, 144, 36, 6),
        ('paper-birch',       'autumn-bare',        0, 432,  96, 144,  1, 0),
        ('paper-birch',       'winter-clean',      96, 432,  96, 144,  1, 0),
        ('paper-birch',       'winter-leaves',    192, 432,  96, 144,  1, 0),
        ('paper-birch',       'winter-snowy-top', 288, 432,  96, 144,  1, 0),
        ('paper-birch',       'winter-snowy',     384, 432,  96, 144,  1, 0);
    CREATE TEMP TABLE llm1525e_want ON COMMIT DROP AS
    SELECT v.asset_id, l.state::varchar(30) AS state, v.sheet::varchar(200) AS sheet, l.src_x, l.src_y, l.src_w, l.src_h, l.frame_count, l.frame_rate
      FROM llm1525e_asset v JOIN llm1525e_look l ON l.kind = v.kind;

    UPDATE asset_state s
       SET sheet = w.sheet, src_x = w.src_x, src_y = w.src_y, src_w = w.src_w, src_h = w.src_h,
           frame_count = w.frame_count, frame_rate = w.frame_rate
      FROM llm1525e_want w
     WHERE s.asset_id = w.asset_id AND s.state = w.state;

    -- Every look of every tree, exactly, and only those.
    SELECT count(*) INTO bad FROM (
        (SELECT * FROM llm1525e_want
         EXCEPT
         SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525e_asset v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525e_asset v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT * FROM llm1525e_want)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525e: % state rows differ from the authored values', bad;
    END IF;
END $$;

COMMIT;
