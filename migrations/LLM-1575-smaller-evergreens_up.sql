-- LLM-1575: the pines and hemlocks are smaller.
--
-- Jeff (2026-12-24): the new trees are too tall beside the houses. A white pine stood
-- seven villagers high and a hemlock five and a half; now they are four and a half and
-- four. tools/landscape-art/evergreens.py paints them smaller from the same paintings,
-- on smaller frames: a pine's 96x160, a hemlock's 104x144. This file gives the catalog
-- the new frames: the summer loop in the first row, the snowy still in the second. The
-- script's --check compares the numbers.
--
-- The sheets change in the client with this file, so the two belong to one deploy. No
-- placement moves: a tree still stands on its anchor, 0.5/0.93.
--
-- Only the trees that are there; a new install has none of them. ENGINE-OWNED catalog,
-- read at boot: deploy.sh runs stop -> migrate -> start. Convergent.

BEGIN;

DO $$
BEGIN
    CREATE TEMP TABLE frame (asset_id uuid PRIMARY KEY, sheet text NOT NULL, w integer NOT NULL, h integer NOT NULL) ON COMMIT DROP;
    INSERT INTO frame VALUES
        ('947edda8-5601-4b7d-b81c-be28234a48e6', 'res://assets/trees/white-pine-1.png', 96, 160),  -- White Pine
        ('019e5f00-c401-7a10-9e00-000001525002', 'res://assets/trees/white-pine-2.png', 96, 160),  -- White Pine 2
        ('019e5f00-c401-7a10-9e00-000001525003', 'res://assets/trees/white-pine-3.png', 96, 160),  -- White Pine 3
        ('019e5f00-c401-7a10-9e00-000001525004', 'res://assets/trees/white-pine-4.png', 96, 160),  -- White Pine (Storm-battered)
        ('d910f138-8137-4be4-a765-c7ca3c541c99', 'res://assets/trees/hemlock-1.png', 104, 144),  -- Hemlock
        ('019e5f00-c401-7a10-9e00-000001525012', 'res://assets/trees/hemlock-2.png', 104, 144),  -- Hemlock 2
        ('019e5f00-c401-7a10-9e00-000001525013', 'res://assets/trees/hemlock-3.png', 104, 144);  -- Hemlock 3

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
        RAISE EXCEPTION 'LLM-1575: a pine or hemlock does not have exactly its two looks';
    END IF;
END $$;

COMMIT;
