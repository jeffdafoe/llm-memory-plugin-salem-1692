-- LLM-1525: the three maples get new pictures.
--
-- Maple Tree, 2 and 3 were drawn by tools/landscape-art/build.py. They are
-- sugar maples from large paintings now: client/assets/trees/sugar-maple-1..3.png,
-- made by tools/landscape-art/broadleaves.py, beside the new oaks, ashes and
-- evergreens. This file sorts after LLM-1525c-oak-ash.
--
-- Only the pictures change: each of the eight looks points at its place on the
-- new sheet (112x128 frames; the five still looks lie side by side in the fourth
-- row, so their src_x is not 0). Names, anchors, tags, shade and the 24 placed
-- trees stay as they are.
--
-- maple-1..3.png stay in the client: the starter village (starter.sql) draws them.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start.
-- Convergent; a no-op without the maples.

BEGIN;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1525d_asset (asset_id uuid PRIMARY KEY, kind text NOT NULL, sheet text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525d_asset
    SELECT v.* FROM (VALUES
        ('2d91c8a9-6501-4e16-873a-4d18bdc6f63e'::uuid, 'sugar-maple', 'res://assets/trees/sugar-maple-1.png'),
        ('a0882055-bfb9-4b12-8f63-88ea73dd6e3c'::uuid, 'sugar-maple', 'res://assets/trees/sugar-maple-2.png'),
        ('f0f99142-2e0d-4a72-89de-838db17082b1'::uuid, 'sugar-maple', 'res://assets/trees/sugar-maple-3.png')
    ) AS v(asset_id, kind, sheet)
     WHERE EXISTS (SELECT 1 FROM asset WHERE id = v.asset_id);

    -- Where each look lies on a sheet: src_x, src_y, src_w, src_h, frames, fps.
    CREATE TEMP TABLE llm1525d_look (kind text NOT NULL, state text NOT NULL, src_x integer NOT NULL, src_y integer NOT NULL, src_w integer NOT NULL,
                                 src_h integer NOT NULL, frame_count integer NOT NULL, frame_rate double precision NOT NULL,
                                 PRIMARY KEY (kind, state)) ON COMMIT DROP;
    INSERT INTO llm1525d_look VALUES
        ('sugar-maple', 'default',             0,   0, 112, 128, 36, 6),
        ('sugar-maple', 'autumn-clean',        0, 128, 112, 128, 36, 6),
        ('sugar-maple', 'autumn-leaves',       0, 256, 112, 128, 36, 6),
        ('sugar-maple', 'autumn-bare',         0, 384, 112, 128,  1, 0),
        ('sugar-maple', 'winter-clean',      112, 384, 112, 128,  1, 0),
        ('sugar-maple', 'winter-leaves',     224, 384, 112, 128,  1, 0),
        ('sugar-maple', 'winter-snowy-top',  336, 384, 112, 128,  1, 0),
        ('sugar-maple', 'winter-snowy',      448, 384, 112, 128,  1, 0);
    CREATE TEMP TABLE llm1525d_want ON COMMIT DROP AS
    SELECT v.asset_id, l.state::varchar(30) AS state, v.sheet::varchar(200) AS sheet, l.src_x, l.src_y, l.src_w, l.src_h, l.frame_count, l.frame_rate
      FROM llm1525d_asset v JOIN llm1525d_look l ON l.kind = v.kind;

    UPDATE asset_state s
       SET sheet = w.sheet, src_x = w.src_x, src_y = w.src_y, src_w = w.src_w, src_h = w.src_h,
           frame_count = w.frame_count, frame_rate = w.frame_rate
      FROM llm1525d_want w
     WHERE s.asset_id = w.asset_id AND s.state = w.state;

    -- Every look of every tree, exactly, and only those.
    SELECT count(*) INTO bad FROM (
        (SELECT * FROM llm1525d_want
         EXCEPT
         SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525d_asset v ON v.asset_id = s.asset_id)
        UNION ALL
        (SELECT s.asset_id, s.state, s.sheet, s.src_x, s.src_y, s.src_w, s.src_h, s.frame_count, s.frame_rate
           FROM asset_state s JOIN llm1525d_asset v ON v.asset_id = s.asset_id
         EXCEPT
         SELECT * FROM llm1525d_want)
    ) diff;
    IF bad > 0 THEN
        RAISE EXCEPTION 'LLM-1525d: % state rows differ from the authored values', bad;
    END IF;
END $$;

COMMIT;
