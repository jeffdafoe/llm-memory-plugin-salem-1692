-- Deletes everything that the village keeps about one player (LLM-1036). delete-player.sh runs it
-- while the engine is stopped, because the engine writes what it has in memory back.
--
-- psql variable: login, the account that the player logs in with. It is all or nothing: the last
-- part searches the whole database for him, and when it finds something, nothing is deleted.
--
-- What stays: what a villager has said of him, and what is in a villager's memory of his days.

BEGIN;

CREATE TEMP TABLE gone ON COMMIT DROP AS
    -- No two people have the same name (actor_person_name_excl), so where a row has only that, it is he.
    SELECT id, id::text AS tid, display_name AS name, login_username AS login, presence, guest_village_id
      FROM public.actor WHERE login_username = :'login';

DO $$
BEGIN
    IF (SELECT count(*) FROM gone) <> 1 THEN
        RAISE EXCEPTION 'No player logs in with this name.';
    ELSIF (SELECT guest_village_id IS NOT NULL FROM gone) THEN
        RAISE EXCEPTION 'He is a guest from another village, which has his data. Send him home first.';
    ELSIF (SELECT presence <> 'here' FROM gone) THEN
        RAISE EXCEPTION 'He is on a journey to another village. Call him home first.';
    END IF;
END $$;

-- What he and somebody else have in common goes as a whole.
CREATE TEMP TABLE gone_case ON COMMIT DROP AS
    SELECT c.id FROM public.court_case c, gone g
     WHERE position(g.tid IN to_jsonb(c)::text) > 0 OR (c.filed_by_actor_id IS NULL AND c.filed_by_name = g.name);
DELETE FROM public.court_visibility_request WHERE case_id IN (SELECT id FROM gone_case);
DELETE FROM public.court_case WHERE id IN (SELECT id FROM gone_case);

CREATE TEMP TABLE gone_order ON COMMIT DROP AS
    SELECT l.id FROM public.pay_ledger l, gone g
     WHERE g.tid IN (l.buyer_id, l.seller_id) OR g.tid = ANY (l.consumer_actor_ids);
-- A villager who is just working on an order of his puts it down.
UPDATE public.actor SET wright_job_kind = DEFAULT, wright_job_order_id = DEFAULT
 WHERE wright_job_order_id IN (SELECT id FROM gone_order);
DELETE FROM public.pay_ledger WHERE id IN (SELECT id FROM gone_order);

UPDATE public.actor SET estate_rate_paid_by = NULL FROM gone g WHERE estate_rate_paid_by IN (g.tid, g.name);
DELETE FROM public.labor_contract USING gone g WHERE g.tid IN (worker_id, employer_id);
DELETE FROM public.wage_debt USING gone g WHERE g.tid IN (worker_id, employer_id);
DELETE FROM public.door_note USING gone g WHERE g.tid IN (recipient_actor_id, author_actor_id);
DELETE FROM public.actor_contact USING gone g WHERE g.tid IN (actor_id, peer_id);
DELETE FROM public.actor_sighting USING gone g WHERE g.tid IN (actor_id, seen_id);
DELETE FROM public.recurring_visitor_acquaintance USING gone g WHERE pc_actor_id = g.tid;
UPDATE public.actor_visit SET met = array_remove(met, g.id) FROM gone g WHERE g.id = ANY (met);
DELETE FROM public.npc_acquaintance USING gone g WHERE other_name = g.name;

-- His own.
DELETE FROM public.player_letter USING gone g WHERE actor_id = g.tid;
DELETE FROM public.attention_seen USING gone g WHERE actor_id = g.tid;
DELETE FROM public.change_notice USING gone g WHERE actor_id = g.tid OR position(g.tid IN data::text) > 0;
DELETE FROM public.pc_story_mission USING gone g WHERE actor_id = g.tid;
DELETE FROM public.client_event USING gone g WHERE actor_id = g.tid OR username = g.login;
DELETE FROM public.huddle_member USING gone g WHERE actor_id = g.tid;

-- His tent (sim.TentAssetID) goes, and what is fixed to it. A house stays, without an owner.
CREATE TEMP TABLE gone_tent ON COMMIT DROP AS
    SELECT o.id FROM public.village_object o, gone g
     WHERE o.owner_actor_id = g.tid AND o.asset_id = '019e5f00-c401-7a10-9e00-000000798001';
DELETE FROM public.village_object WHERE attached_to IN (SELECT id FROM gone_tent);
DELETE FROM public.village_object WHERE id IN (SELECT id FROM gone_tent);
UPDATE public.village_object SET owner_actor_id = NULL FROM gone g WHERE owner_actor_id = g.tid;
-- An admin's name is on what he has placed and painted.
UPDATE public.village_object SET placed_by = '' FROM gone g WHERE placed_by IN (g.login, g.tid);
UPDATE public.village_object SET owner = '' FROM gone g WHERE owner IN (g.login, g.tid);
UPDATE public.village_terrain SET updated_by = NULL FROM gone g WHERE updated_by IN (g.login, g.tid);
UPDATE public.village_terrain_growth SET grown_by = '' FROM gone g WHERE grown_by IN (g.login, g.tid);

-- With the character go, by their foreign keys: his needs, goods, places and visits, what he and
-- the villagers think of each other, and all that he has said and done (agent_action_log).
DELETE FROM public.actor USING gone g WHERE actor.id = g.id;

-- Everywhere else, his id becomes the id of nobody in JSON, for example where a villager has sold
-- him something. Then it may be nowhere.
DO $$
DECLARE
    him  text := (SELECT tid FROM gone);
    c    record;
    left_over boolean;
BEGIN
    FOR c IN
        SELECT k.table_name AS t, k.column_name AS f, k.udt_name AS type
          FROM information_schema.columns k
          JOIN information_schema.tables b USING (table_schema, table_name)
         WHERE k.table_schema = 'public' AND b.table_type = 'BASE TABLE'
           AND k.udt_name IN ('uuid', '_uuid', 'text', '_text', 'varchar', '_varchar', 'bpchar', 'json', 'jsonb')
    LOOP
        IF c.type IN ('json', 'jsonb') THEN
            EXECUTE format('UPDATE public.%I SET %I = replace(%I::text, $1, %L)::%s WHERE position($1 IN %I::text) > 0',
                c.t, c.f, c.f, '00000000-0000-0000-0000-000000000000', c.type, c.f) USING him;
        END IF;
        EXECUTE format('SELECT EXISTS (SELECT FROM public.%I WHERE position($1 IN %I::text) > 0)', c.t, c.f)
            INTO left_over USING him;
        IF left_over THEN
            RAISE EXCEPTION 'He is still in %.%, so nothing is deleted. This script does not know that place yet.', c.t, c.f;
        END IF;
    END LOOP;
END $$;

COMMIT;
