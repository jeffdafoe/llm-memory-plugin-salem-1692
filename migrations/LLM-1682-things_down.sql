-- LLM-1682 down: the goods go back into actor_inventory, actor_away_item, village_object.store
-- and the old fields of visitor.plan. Same engine-stopped caveat as the up.
--
-- What gets lost: who the units of a kind were bought of, where they were bought of more than
-- one or some of them were not bought. The old form knows one seller for all units of a kind.
-- Bought of one seller at more than one time, the time goes. A traveler forgets all sellers, and
-- the tool that he uses is like new again: his old plan had no place for either. Every count and
-- all other wear come back.
--
-- Whether wear is uses or minutes is in item_kind: a kind with wear_minutes is a garment.
--
-- actor_inventory.quantity is a smallint. If somebody has more of a good than it holds, the down
-- stops with his id, and nothing is changed.

BEGIN;

CREATE TABLE public.actor_inventory (
    actor_id          uuid        NOT NULL,
    item_kind         varchar(32) NOT NULL,
    quantity          smallint    NOT NULL,
    snapshot_gen      bigint      NOT NULL DEFAULT 0,
    uses_left         integer,
    worn_minutes_left integer,
    worn_spares       integer[],
    bought_from       text,
    bought_at         timestamptz,
    CONSTRAINT actor_inventory_pkey PRIMARY KEY (actor_id, item_kind),
    CONSTRAINT actor_inventory_quantity_check CHECK (quantity > 0),
    CONSTRAINT actor_inventory_uses_left_positive CHECK (uses_left IS NULL OR uses_left > 0),
    CONSTRAINT actor_inventory_worn_minutes_left_positive CHECK (worn_minutes_left IS NULL OR worn_minutes_left > 0),
    CONSTRAINT actor_inventory_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES public.actor(id) ON DELETE CASCADE,
    CONSTRAINT actor_inventory_item_kind_fkey FOREIGN KEY (item_kind) REFERENCES public.item_kind(name) ON UPDATE CASCADE
) WITH (fillfactor = 50);
CREATE SEQUENCE IF NOT EXISTS public.actor_inventory_snapshot_gen_seq;

CREATE TABLE public.actor_away_item (
    actor_id    uuid        NOT NULL REFERENCES public.actor(id) ON DELETE CASCADE,
    item_kind   varchar(32) NOT NULL REFERENCES public.item_kind(name) ON UPDATE CASCADE,
    quantity    integer     NOT NULL,
    worn        integer[],
    bought_from text,
    bought_at   timestamptz,
    PRIMARY KEY (actor_id, item_kind)
);

ALTER TABLE public.village_object ADD COLUMN IF NOT EXISTS store jsonb;

DO $$
DECLARE
    too_many text;
BEGIN
    CREATE TEMP TABLE goods ON COMMIT DROP AS
    SELECT t.place, t.actor_id, t.object_id, t.kind, sum(t.qty) AS qty,
           max(t.wear_left) FILTER (WHERE t.in_use) AS wear, bool_or(k.wear_minutes > 0) AS garment,
           array_agg(t.wear_left ORDER BY t.id) FILTER (WHERE t.wear_left IS NOT NULL AND NOT t.in_use) AS spares,
           CASE WHEN count(DISTINCT COALESCE(t.bought_from, '')) = 1 THEN min(t.bought_from) END AS seller,
           CASE WHEN count(DISTINCT COALESCE(t.bought_from, '')) = 1 AND count(DISTINCT COALESCE(t.bought_at, '-infinity')) = 1
                THEN min(t.bought_at) END AS at
      FROM public.thing t JOIN public.item_kind k ON k.name = t.kind
     GROUP BY 1, 2, 3, 4;

    SELECT string_agg(actor_id || ' ' || kind, ', ') INTO too_many FROM goods WHERE place = 'pack' AND qty > 32767;
    IF too_many IS NOT NULL THEN
        RAISE EXCEPTION 'LLM-1682 down: more than actor_inventory can hold: %', too_many;
    END IF;

    -- The old form has one owner for a shelf. The engine never puts goods of two on one.
    IF EXISTS (SELECT 1 FROM goods WHERE place = 'shelf' GROUP BY object_id HAVING count(DISTINCT actor_id) > 1) THEN
        RAISE EXCEPTION 'LLM-1682 down: a shelf has goods of two owners';
    END IF;

    INSERT INTO public.actor_inventory (actor_id, item_kind, quantity, uses_left, worn_minutes_left, worn_spares, bought_from, bought_at)
    SELECT actor_id, kind, qty, CASE WHEN NOT garment THEN wear END, CASE WHEN garment THEN wear END, spares, seller, at
      FROM goods WHERE place = 'pack';

    INSERT INTO public.actor_away_item (actor_id, item_kind, quantity, worn, bought_from, bought_at)
    SELECT actor_id, kind, qty, CASE WHEN wear IS NULL THEN spares ELSE spares || wear END, seller, at
      FROM goods WHERE place = 'journey';

    UPDATE public.village_object o
       SET store = jsonb_build_object('owner', s.actor_id, 'goods', s.goods)
      FROM (SELECT object_id, actor_id, jsonb_object_agg(kind, jsonb_strip_nulls(jsonb_build_object(
                       'qty', qty,
                       'tool_left', CASE WHEN NOT garment THEN wear END,
                       'garment_left', CASE WHEN garment THEN wear END,
                       'spares', spares,
                       'bought', CASE WHEN seller IS NOT NULL THEN jsonb_build_object('Seller', seller, 'At', COALESCE(to_jsonb(at), '"0001-01-01T00:00:00Z"')) END))) AS goods
              FROM goods WHERE place = 'shelf' GROUP BY 1, 2) s
     WHERE o.id = s.object_id;
END $$;

UPDATE public.visitor v
   SET plan = (v.plan - 'goods') || (
        SELECT jsonb_strip_nulls(jsonb_build_object(
                   'inventory', jsonb_object_agg(kind, qty),
                   'garment_wear', jsonb_object_agg(kind, wear) FILTER (WHERE wear IS NOT NULL),
                   'worn_spares', jsonb_object_agg(kind, spares) FILTER (WHERE spares IS NOT NULL)))
          FROM (SELECT g->>'kind' AS kind, sum((g->>'qty')::integer) AS qty,
                       max((g->>'wear_left')::integer) FILTER (WHERE (g->>'in_use')::boolean AND k.wear_minutes > 0) AS wear,
                       jsonb_agg(g->'wear_left' ORDER BY n) FILTER (WHERE g ? 'wear_left' AND NOT COALESCE((g->>'in_use')::boolean, false)) AS spares
                  FROM jsonb_array_elements(v.plan->'goods') WITH ORDINALITY x(g, n)
                  LEFT JOIN public.item_kind k ON k.name = g->>'kind'
                 GROUP BY 1) y)
 WHERE v.plan ? 'goods';

DROP TABLE public.thing;

COMMIT;
