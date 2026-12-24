-- LLM-1575 down: the frames of the tall pines (144x256) and hemlocks (144x208), for the
-- sheets of the client before it.

BEGIN;

DO $$
BEGIN
    CREATE TEMP TABLE frame (asset_id uuid PRIMARY KEY, sheet text NOT NULL, w integer NOT NULL, h integer NOT NULL) ON COMMIT DROP;
    INSERT INTO frame VALUES
        ('947edda8-5601-4b7d-b81c-be28234a48e6', 'res://assets/trees/white-pine-1.png', 144, 256),  -- White Pine
        ('019e5f00-c401-7a10-9e00-000001525002', 'res://assets/trees/white-pine-2.png', 144, 256),  -- White Pine 2
        ('019e5f00-c401-7a10-9e00-000001525003', 'res://assets/trees/white-pine-3.png', 144, 256),  -- White Pine 3
        ('019e5f00-c401-7a10-9e00-000001525004', 'res://assets/trees/white-pine-4.png', 144, 256),  -- White Pine (Storm-battered)
        ('d910f138-8137-4be4-a765-c7ca3c541c99', 'res://assets/trees/hemlock-1.png', 144, 208),  -- Hemlock
        ('019e5f00-c401-7a10-9e00-000001525012', 'res://assets/trees/hemlock-2.png', 144, 208),  -- Hemlock 2
        ('019e5f00-c401-7a10-9e00-000001525013', 'res://assets/trees/hemlock-3.png', 144, 208);  -- Hemlock 3

    UPDATE asset_state s
       SET src_x = 0, src_y = CASE s.state WHEN 'default' THEN 0 ELSE f.h END, src_w = f.w, src_h = f.h
      FROM frame f
     WHERE s.asset_id = f.asset_id AND s.sheet = f.sheet AND s.state IN ('default', 'winter-snowy');

    -- Each tree that is there has exactly its two looks, on its own sheet.
    IF EXISTS (SELECT 1 FROM frame f JOIN asset a ON a.id = f.asset_id
                WHERE (SELECT count(*) FROM asset_state s
                        WHERE s.asset_id = f.asset_id AND s.sheet = f.sheet AND s.src_w = f.w AND s.src_h = f.h
                          AND (s.state, s.src_y) IN (('default', 0), ('winter-snowy', f.h))) <> 2
                   OR (SELECT count(*) FROM asset_state s WHERE s.asset_id = f.asset_id) <> 2) THEN
        RAISE EXCEPTION 'LLM-1575 down: a pine or hemlock does not have exactly its two looks';
    END IF;
END $$;

COMMIT;
