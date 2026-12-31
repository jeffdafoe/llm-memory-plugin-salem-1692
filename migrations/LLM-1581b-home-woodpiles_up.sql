-- LLM-1581: every home in the village has a woodpile at its wall, and the town's pile gets a
-- name, so that people can go there.
--
--   * THE HOMES. A pile shows the wood of the house where its owner lives (tag 'home-wood',
--     sim/home_wood.go), so each belongs to somebody of the house: one who has turns of their
--     own, or else one of the people who are only scenery. The three kinds of LLM-1529; they
--     are solid, and people walk round them. A place is so many tiles from the house. A pile
--     whose ground is taken when this runs is left out, with a notice: a house without a pile
--     to look at has its wood all the same.
--   * THE TOWN'S PILE (LLM-1580) becomes "Town Woodpile", with a place to stand before it.
--
-- While home_wood_enabled is off, the piles at the homes look full.
--
-- Only where the homes stand: a new village has none of them. ENGINE-OWNED. Apply with the
-- engine STOPPED (stop -> migrate -> start). A rerun puts no second pile anywhere, and gives
-- back one that was left out if its ground is free now.

BEGIN;

LOCK TABLE village_object IN SHARE ROW EXCLUSIVE MODE;

CREATE TEMP TABLE llm1581_pile (id uuid PRIMARY KEY, home uuid, asset_id uuid, dx integer, dy integer) ON COMMIT DROP;
DO $$
DECLARE
    p record;
    bad integer;
BEGIN
    INSERT INTO llm1581_pile VALUES
        ('15810000-0000-4000-8000-000000000001', 'e0fcdc80-4595-5f05-928a-eb6235c4f662', 'c56d393e-2702-5b6f-8a8e-dad039277714', -5, -2),   -- Winslade Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000002', '2315e78e-45f6-5156-a9fc-b5bf0891e015', '2ff1789a-056e-59d0-ae42-dbb05de88544', 5, -2),   -- Garrick Residence, Woodpile (Axe); west of the house it would shut the ox cart's way north
        ('15810000-0000-4000-8000-000000000003', 'f408836e-a2e2-4f7f-8528-ec40be681a17', 'c56d393e-2702-5b6f-8a8e-dad039277714', -6, 0),   -- Cole Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000004', '019d9dd2-846d-7648-90ed-0744921c130f', 'c56d393e-2702-5b6f-8a8e-dad039277714', 4, 0),   -- Colby Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000005', '019d9dd2-cb59-7887-ac76-1f24b3f24baa', '428e05f7-6b48-5930-907c-16a688a4b55c', 6, -2),   -- Walker Residence, Woodpile (Basket)
        ('15810000-0000-4000-8000-000000000006', '019da653-985d-7d6b-886f-6520b275655e', 'c56d393e-2702-5b6f-8a8e-dad039277714', -4, 0),   -- Fox Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000007', '019d98b0-a5e5-7117-8a8e-9551e152eb33', 'c56d393e-2702-5b6f-8a8e-dad039277714', -4, 0),   -- Thorne Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000008', 'e9ef7763-c980-4174-bab3-b85b92d1fcac', 'c56d393e-2702-5b6f-8a8e-dad039277714', -5, 1),   -- Malcolm Reid, the cottage, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000009', '019d9dd1-f7f4-7a51-be78-eaf1393863f7', 'c56d393e-2702-5b6f-8a8e-dad039277714', 6, 0),   -- Scott Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000010', '019dbcdb-4004-7991-9387-5b4cbf026eb0', 'c56d393e-2702-5b6f-8a8e-dad039277714', -4, -2),   -- Ward Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000011', '019d9dd1-b776-7869-a6ff-d319f72d2278', '2ff1789a-056e-59d0-ae42-dbb05de88544', 4, 0),   -- Warren Residence, Woodpile (Axe)
        ('15810000-0000-4000-8000-000000000012', '019d9dd3-9a1a-7314-a4f8-417bdb148d0a', 'c56d393e-2702-5b6f-8a8e-dad039277714', 6, 0),   -- James Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000013', '019d9dd2-4562-7403-8b2c-177bedbcaa8f', 'c56d393e-2702-5b6f-8a8e-dad039277714', -4, 0),   -- Marsh Residence, Woodpile (Saw)
        ('15810000-0000-4000-8000-000000000014', '019d9dd1-4246-7e87-bb4f-9755d3165aa2', '428e05f7-6b48-5930-907c-16a688a4b55c', -4, 0);   -- Ellis Residence, Woodpile (Basket)

    FOR p IN
        SELECT m.id, m.asset_id, h.id AS home, h.display_name AS called, floor(h.x / 32)::integer + m.dx AS x, floor(h.y / 32)::integer + m.dy AS y,
               a.footprint_left AS l, a.footprint_right AS r, a.footprint_top AS t, a.footprint_bottom AS b,
               (SELECT w.id::text FROM actor w WHERE w.home_structure_id::text = h.id::text ORDER BY w.llm_memory_agent IS NULL, w.id LIMIT 1) AS owner
          FROM llm1581_pile m JOIN village_object h ON h.id = m.home JOIN asset a ON a.id = m.asset_id
         WHERE NOT EXISTS (SELECT 1 FROM village_object WHERE id = m.id)
         ORDER BY m.id
    LOOP
        CONTINUE WHEN p.owner IS NULL; -- nobody lives there
        -- The ground of the pile and the row before it: nothing solid, no door and not the
        -- tile before one, and nowhere that people wait.
        SELECT count(*) INTO bad
          FROM village_object o JOIN asset a ON a.id = o.asset_id
         CROSS JOIN LATERAL (VALUES
               (a.is_obstacle, -a.footprint_left, a.footprint_right, -a.footprint_top, a.footprint_bottom),
               (a.door_offset_x IS NOT NULL, a.door_offset_x, a.door_offset_x, a.door_offset_y, a.door_offset_y + 1),
               (o.loiter_offset_x IS NOT NULL, o.loiter_offset_x, o.loiter_offset_x, o.loiter_offset_y, o.loiter_offset_y)) g (holds, l, r, t, b)
         WHERE g.holds AND o.attached_to IS NULL
           AND floor(o.x / 32) + g.l <= p.x + p.r AND floor(o.x / 32) + g.r >= p.x - p.l
           AND floor(o.y / 32) + g.t <= p.y + p.b + 1 AND floor(o.y / 32) + g.b >= p.y - p.t;
        IF bad > 0 THEN
            RAISE NOTICE 'LLM-1581: no woodpile at %: % thing(s) stand there', p.called, bad;
            CONTINUE;
        END IF;
        -- snapshot_gen is that of the last checkpoint, so the next one keeps the row.
        INSERT INTO village_object (id, x, y, placed_by, current_state, display_name, asset_id, owner_actor_id, entry_policy, tags, snapshot_gen)
        VALUES (p.id, p.x * 32 + 16, p.y * 32 + 16, 'home', 'default', '', p.asset_id, p.owner, 'closed', ARRAY['home-wood'], (SELECT last_value FROM village_object_snapshot_gen_seq));
        -- Whoever stands there steps out before it.
        UPDATE actor SET current_x = p.x, current_y = p.y + p.b + 1
         WHERE inside_structure_id IS NULL AND floor(current_x) BETWEEN p.x - p.l AND p.x + p.r AND floor(current_y) BETWEEN p.y - p.t AND p.y + p.b;
    END LOOP;
END $$;

-- The town's pile, and the tile before its middle to stand on, if that is still free: somebody
-- may have built there. Without it the engine takes the place that every such thing has.
DO $$
DECLARE
    town CONSTANT uuid := '15800000-0000-4000-8000-0000000000a1';
    bad integer;
BEGIN
    SELECT count(*) INTO bad
      FROM village_object p JOIN village_object o ON o.id <> p.id AND o.attached_to IS NULL JOIN asset a ON a.id = o.asset_id
     WHERE p.id = town AND a.is_obstacle
       AND floor(p.x / 32) BETWEEN floor(o.x / 32) - a.footprint_left AND floor(o.x / 32) + a.footprint_right
       AND floor(p.y / 32) + 1 BETWEEN floor(o.y / 32) - a.footprint_top AND floor(o.y / 32) + a.footprint_bottom;
    IF bad > 0 THEN
        RAISE NOTICE 'LLM-1581: % thing(s) stand before the town''s woodpile; it gets no place of its own to stand', bad;
    END IF;
    UPDATE village_object
       SET display_name = 'Town Woodpile', loiter_offset_x = CASE WHEN bad = 0 THEN 0 END, loiter_offset_y = CASE WHEN bad = 0 THEN 1 END
     WHERE id = town AND display_name = '';
END $$;

COMMIT;
