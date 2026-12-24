-- LLM-1525d down: build.py's maples again, on maple-1..3.png: eight rows of
-- 80x112 frames.

BEGIN;

DO $$
DECLARE
    bad integer;
BEGIN
    CREATE TEMP TABLE llm1525d_asset (asset_id uuid PRIMARY KEY, kind text NOT NULL, sheet text NOT NULL) ON COMMIT DROP;
    INSERT INTO llm1525d_asset
    SELECT v.* FROM (VALUES
        ('2d91c8a9-6501-4e16-873a-4d18bdc6f63e'::uuid, 'sugar-maple', 'res://assets/trees/maple-1.png'),
        ('a0882055-bfb9-4b12-8f63-88ea73dd6e3c'::uuid, 'sugar-maple', 'res://assets/trees/maple-2.png'),
        ('f0f99142-2e0d-4a72-89de-838db17082b1'::uuid, 'sugar-maple', 'res://assets/trees/maple-3.png')
    ) AS v(asset_id, kind, sheet)
     WHERE EXISTS (SELECT 1 FROM asset WHERE id = v.asset_id);

    -- Where each look lies on a sheet: src_x, src_y, src_w, src_h, frames, fps.
    CREATE TEMP TABLE llm1525d_look (kind text NOT NULL, state text NOT NULL, src_x integer NOT NULL, src_y integer NOT NULL, src_w integer NOT NULL,
                                 src_h integer NOT NULL, frame_count integer NOT NULL, frame_rate double precision NOT NULL,
                                 PRIMARY KEY (kind, state)) ON COMMIT DROP;
    INSERT INTO llm1525d_look VALUES
        ('sugar-maple', 'default',          0,   0, 80, 112, 36, 6),
        ('sugar-maple', 'autumn-clean',     0, 112, 80, 112, 36, 6),
        ('sugar-maple', 'autumn-leaves',    0, 224, 80, 112, 36, 6),
        ('sugar-maple', 'autumn-bare',      0, 336, 80, 112,  1, 0),
        ('sugar-maple', 'winter-clean',     0, 448, 80, 112,  1, 0),
        ('sugar-maple', 'winter-leaves',    0, 560, 80, 112,  1, 0),
        ('sugar-maple', 'winter-snowy-top', 0, 672, 80, 112,  1, 0),
        ('sugar-maple', 'winter-snowy',     0, 784, 80, 112,  1, 0);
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
        RAISE EXCEPTION 'LLM-1525d down: % state rows differ from the authored values', bad;
    END IF;
END $$;

COMMIT;
