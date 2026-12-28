-- LLM-1544: a guest from another village has a mark that says where he is from.
--
-- WHY. Every village starts with the same people, so Salem and Beverly both have a John
-- Ellis. A guest is a person of the other village: his name here is the full one ("John
-- Ellis of Beverly"), and his id is computed from his village and his id there, so that he
-- is the same person at each visit.
--
-- The four columns are NULL for everybody who lives here, and all set for a guest:
--   guest_village_id  the id of his village (its setting village_id)
--   guest_village     its name, as in his display_name
--   guest_home_id     his actor id at home
--   guest_trip        the id of his journey; after he has left, of the last one
-- A guest who has gone home keeps his row with presence = 'left' (LLM-1542).
--
-- actor_person_name_excl is actor_display_name_excl (LLM-586) and guests with it: no two
-- people may have one name, and a guest has neither an agent nor a login here. It is a
-- constraint of its own and not a change of that one, because a new install runs the
-- migrations by name, and LLM-586 comes after this one. The engine checks the same in
-- memory (displayNameInUse), so no save can fail on it.
--
-- ENGINE-OWNED. Apply with the engine STOPPED (stop -> migrate -> start, the standard
-- deploy order). An older engine does not know the columns and leaves them as they are. A
-- guest who is in the village then stands about as scenery, because he has no agent, and
-- the newer engine has him as a guest again. Nobody comes as a guest yet (LLM-1546).

BEGIN;

ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_village_id uuid;
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_village varchar(40);
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_home_id uuid;
ALTER TABLE public.actor ADD COLUMN IF NOT EXISTS guest_trip uuid;

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_guest_whole;
ALTER TABLE public.actor ADD CONSTRAINT actor_guest_whole CHECK (
    num_nonnulls(guest_village_id, guest_village, guest_home_id, guest_trip) IN (0, 4)
);

ALTER TABLE public.actor DROP CONSTRAINT IF EXISTS actor_person_name_excl;
ALTER TABLE public.actor ADD CONSTRAINT actor_person_name_excl
    EXCLUDE USING btree (display_name WITH =)
    WHERE (llm_memory_agent IS NOT NULL OR login_username IS NOT NULL OR guest_village_id IS NOT NULL)
    DEFERRABLE INITIALLY DEFERRED;

COMMIT;
