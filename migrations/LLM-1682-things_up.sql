-- LLM-1682: every good is a row of the table thing, wherever it is.
--
-- WHY. Goods were kept in three forms, each a count for each kind with what differs between
-- units beside it: actor_inventory (packs), village_object.store (shelves, jsonb) and
-- actor_away_item (with somebody in another village). None of them can hold two units of one
-- kind that are not the same, such as flour of two sellers.
--
-- thing: some units of one kind that nobody can tell apart. 60 nails are one row, a worn axe is
-- one row.
--   id          goes up in the order in which the things of a kind came. The engine keeps that
--               order (sim/goods.go), and gives the numbers (sim/things.go).
--   wear_left   uses left on a tool or worked minutes left on a garment, NULL when it is like
--               new. A thing with wear is one unit.
--   in_use      the one tool or garment of its kind that he uses. The engine holds that there is
--               one at most. A unique index cannot: it is checked at each row, so a save in which
--               one unit takes the place of another could fail, and every later one with it.
--   actor_id    whose it is, wherever it lies.
--   place       pack: with him, or left at home when he is in another village.
--               shelf: in his shop object_id while he is out.
--               journey: with him in another village.
--
-- The pack of a traveler (visitor.plan) stays jsonb and gets the same list, under "goods".
--
-- No good, no wear and no seller may get lost: the counts, the wear and the sellers of each kind
-- are compared before anything is dropped, and a difference stops the migration.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard deploy
-- order).

BEGIN;

CREATE TABLE IF NOT EXISTS public.thing (
    id          bigint      PRIMARY KEY CHECK (id > 0),
    kind        varchar(32) NOT NULL REFERENCES public.item_kind(name) ON UPDATE CASCADE,
    qty         integer     NOT NULL CHECK (qty > 0),
    wear_left   integer     CHECK (wear_left > 0),
    in_use      boolean     NOT NULL DEFAULT false,
    bought_from text,
    bought_at   timestamptz,
    actor_id    uuid        NOT NULL REFERENCES public.actor(id) ON DELETE CASCADE,
    place       varchar(8)  NOT NULL DEFAULT 'pack' CHECK (place IN ('pack', 'shelf', 'journey')),
    object_id   uuid        REFERENCES public.village_object(id) ON DELETE CASCADE,
    CONSTRAINT thing_on_a_shelf_has_a_shop CHECK ((place = 'shelf') = (object_id IS NOT NULL))
) WITH (fillfactor = 50); -- as the other tables that each save writes (LLM-1042)

CREATE INDEX IF NOT EXISTS idx_thing_actor ON public.thing (actor_id);
CREATE INDEX IF NOT EXISTS idx_thing_object ON public.thing (object_id) WHERE object_id IS NOT NULL;

-- The things that one row of before becomes, in the order of the engine's list.
CREATE FUNCTION pg_temp.things_of(qty integer, wear integer, spares integer[])
RETURNS TABLE (n bigint, units integer, wear_left integer, in_use boolean) LANGUAGE sql AS $$
    SELECT 0::bigint, qty - cardinality(spares) - (wear > 0)::integer, NULL::integer, false
     WHERE qty > cardinality(spares) + (wear > 0)::integer
    UNION ALL SELECT s.n, 1, s.wear_left, false FROM unnest(spares) WITH ORDINALITY s(wear_left, n)
    UNION ALL SELECT cardinality(spares) + 1, 1, wear, true WHERE wear > 0
$$;

-- A row has wear for no more units than it has. NULL and 0 are both "like new".
CREATE FUNCTION pg_temp.spares_that_fit(qty integer, wear integer, spares integer[])
RETURNS integer[] LANGUAGE sql AS $$
    SELECT COALESCE((array_agg(s.left_ ORDER BY s.n))[1:GREATEST(qty - (wear > 0)::integer, 0)], '{}')
      FROM unnest(spares) WITH ORDINALITY s(left_, n) WHERE s.left_ > 0
$$;

DO $$
DECLARE
    problem text;
BEGIN
    IF to_regclass('public.actor_inventory') IS NULL THEN
        RETURN; -- it has run already
    END IF;

    -- What cannot be, and what the engine of before makes of it at its next start: goods on the
    -- shelf of somebody who is not there are gone, and wear for more units than there are is no
    -- wear. The same happens here, and is said.
    SELECT string_agg(what, E'\n') INTO problem FROM (
        SELECT 'the shelf of ' || o.id || ' has goods of ' || COALESCE(o.store->>'owner', 'nobody') || ', who is not there: ' || (o.store->'goods') AS what
          FROM public.village_object o
         WHERE o.store->'goods' <> '{}' AND NOT EXISTS (SELECT 1 FROM public.actor a WHERE a.id::text = o.store->>'owner')
        UNION ALL
        SELECT actor_id || ' has ' || quantity || ' ' || item_kind || ' with the wear ' || concat_ws(' ', uses_left, worn_minutes_left, worn_spares)
          FROM public.actor_inventory
         WHERE uses_left > 0 AND worn_minutes_left > 0 OR 0 >= ANY (worn_spares)
            OR quantity < COALESCE(cardinality(worn_spares), 0) + (COALESCE(uses_left, worn_minutes_left, 0) > 0)::integer
        UNION ALL
        SELECT 'the traveler ' || v.actor_id || ' has ' || COALESCE(v.plan->'inventory'->>w.key, '0') || ' ' || w.key || ' with the wear ' || w.value
          FROM public.visitor v, jsonb_each(v.plan->'worn_spares') w
         WHERE COALESCE((v.plan->'inventory'->>w.key)::integer, 0) < jsonb_array_length(w.value) + COALESCE(v.plan->'garment_wear' ? w.key, false)::integer
    ) odd;
    IF problem IS NOT NULL THEN
        RAISE WARNING E'LLM-1682: rows that are not kept as they are:\n%', problem;
    END IF;

    CREATE TEMP TABLE goods_before ON COMMIT DROP AS
    SELECT place, actor_id, object_id, kind, qty, wear, pg_temp.spares_that_fit(qty, wear, spares) AS spares,
           NULLIF(seller, '') AS seller, CASE WHEN seller <> '' THEN at END AS at
      FROM (
        SELECT 'pack' AS place, actor_id, NULL::uuid AS object_id, item_kind AS kind, quantity::integer AS qty,
               GREATEST(uses_left, worn_minutes_left, 0) AS wear, worn_spares AS spares, bought_from AS seller, bought_at AS at
          FROM public.actor_inventory
        UNION ALL
        SELECT 'journey', actor_id, NULL, item_kind, quantity, 0, worn, bought_from, bought_at
          FROM public.actor_away_item
        UNION ALL
        -- The time of the year 1 is how the engine wrote that it knows none.
        SELECT 'shelf', a.id, o.id, g.key, (g.value->>'qty')::integer,
               GREATEST((g.value->>'tool_left')::integer, (g.value->>'garment_left')::integer, 0),
               ARRAY(SELECT s.v::integer FROM jsonb_array_elements_text(COALESCE(g.value->'spares', '[]')) WITH ORDINALITY s(v, n) ORDER BY s.n),
               g.value->'bought'->>'Seller', NULLIF((g.value->'bought'->>'At')::timestamptz, '0001-01-01T00:00:00Z'::timestamptz)
          FROM public.village_object o
          JOIN public.actor a ON a.id::text = o.store->>'owner', jsonb_each(o.store->'goods') g
         WHERE o.store IS NOT NULL
      ) x
     WHERE qty > 0;

    INSERT INTO public.thing (id, kind, qty, wear_left, in_use, bought_from, bought_at, actor_id, place, object_id)
    SELECT row_number() OVER (ORDER BY b.actor_id, b.place, b.object_id, b.kind, t.n),
           b.kind, t.units, t.wear_left, t.in_use, b.seller, b.at, b.actor_id, b.place, b.object_id
      FROM goods_before b, pg_temp.things_of(b.qty, b.wear, b.spares) t;

    CREATE TEMP TABLE goods_after ON COMMIT DROP AS
    SELECT place::text, actor_id, object_id, kind, sum(qty)::integer AS qty, COALESCE(max(wear_left) FILTER (WHERE in_use), 0) AS wear,
           COALESCE(array_agg(wear_left ORDER BY id) FILTER (WHERE wear_left IS NOT NULL AND NOT in_use), '{}') AS spares,
           min(bought_from) AS seller, min(bought_at) AS at
      FROM public.thing GROUP BY 1, 2, 3, 4;

    SELECT string_agg(d::text, E'\n') INTO problem FROM (
        (SELECT 'before' AS side, * FROM (TABLE goods_before EXCEPT TABLE goods_after) x)
        UNION ALL
        (SELECT 'after', * FROM (TABLE goods_after EXCEPT TABLE goods_before) x)
        LIMIT 20) d;
    IF problem IS NOT NULL OR (SELECT count(*) FROM goods_before) <> (SELECT count(*) FROM goods_after) THEN
        RAISE EXCEPTION E'LLM-1682: the goods are not the same after the move:\n%', problem;
    END IF;

    CREATE TEMP TABLE travelers_before ON COMMIT DROP AS
    SELECT actor_id, kind, qty, wear, pg_temp.spares_that_fit(qty, wear, spares) AS spares
      FROM (SELECT v.actor_id::text AS actor_id, i.key AS kind, i.value::integer AS qty,
                   GREATEST((v.plan->'garment_wear'->>i.key)::integer, 0) AS wear,
                   ARRAY(SELECT s.w::integer FROM jsonb_array_elements_text(COALESCE(v.plan->'worn_spares'->i.key, '[]')) WITH ORDINALITY s(w, n) ORDER BY s.n) AS spares
              FROM public.visitor v, jsonb_each_text(v.plan->'inventory') i) y
     WHERE qty > 0;

    UPDATE public.visitor v
       SET plan = (v.plan - '{inventory,garment_wear,worn_spares}'::text[]) || COALESCE((
            SELECT jsonb_build_object('goods', jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
                       'kind', g.kind, 'qty', t.units, 'wear_left', t.wear_left, 'in_use', NULLIF(t.in_use, false))) ORDER BY g.kind, t.n))
              FROM travelers_before g, pg_temp.things_of(g.qty, g.wear, g.spares) t
             WHERE g.actor_id = v.actor_id
            HAVING count(*) > 0), '{}')
     WHERE v.plan ?| '{inventory,garment_wear,worn_spares}'::text[];

    CREATE TEMP TABLE travelers_after ON COMMIT DROP AS
    SELECT v.actor_id::text, g->>'kind' AS kind, sum((g->>'qty')::integer)::integer AS qty,
           COALESCE(max((g->>'wear_left')::integer) FILTER (WHERE g ? 'in_use'), 0) AS wear,
           COALESCE(array_agg((g->>'wear_left')::integer ORDER BY n) FILTER (WHERE g ? 'wear_left' AND NOT g ? 'in_use'), '{}') AS spares
      FROM public.visitor v, jsonb_array_elements(v.plan->'goods') WITH ORDINALITY x(g, n)
     GROUP BY 1, 2;
    SELECT string_agg(d::text, E'\n') INTO problem FROM (
        (TABLE travelers_before EXCEPT TABLE travelers_after) UNION ALL (TABLE travelers_after EXCEPT TABLE travelers_before)) d;
    IF problem IS NOT NULL THEN
        RAISE EXCEPTION E'LLM-1682: the goods of the travelers are not the same after the move:\n%', problem;
    END IF;

    DROP TABLE public.actor_inventory;
    DROP TABLE public.actor_away_item;
    DROP SEQUENCE IF EXISTS public.actor_inventory_snapshot_gen_seq;
    ALTER TABLE public.village_object DROP COLUMN IF EXISTS store;
END $$;

DROP FUNCTION pg_temp.things_of(integer, integer, integer[]);
DROP FUNCTION pg_temp.spares_that_fit(integer, integer, integer[]);

COMMIT;
