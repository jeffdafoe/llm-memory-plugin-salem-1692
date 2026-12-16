-- LLM-1319: what the Magistrate asks to see in later cases.
--
-- With a ruling he may say what he could not see and would like to. The court's runner
-- (engine/sim/court/requests.go) saves the request here, mails it to the agent `home`, and
-- shows it to him with its answer at every later hearing.
--
-- WHY DURABLE, AND WHY A TABLE OF ITS OWN. The mail service can be down for longer than the
-- engine runs, and he would ask for the same thing at each sitting if the request were
-- forgotten. It is not a column of court_case, because the village's world holds every
-- case, and the prompts of the villagers are made from it: they must never learn of a
-- request. Only the runner reads this table.
--
-- Nothing polls it. The runner reads it once at the start and keeps it in memory.
--
--   * case_id   - the case he ruled on. One request for each ruling. Soft reference, no
--                 FK: the case itself is saved by the next checkpoint, up to a minute later.
--   * want, why - his own words, one line each.
--   * scene_id  - the session of the hearing, to find it in memory-api.
--   * asked_at  - the time of the ruling it came with (court_case.ruled_at). A request is
--                 saved just before its ruling is applied. If that ruling was refused, the
--                 two times differ, and the request is passed over.
--   * mailed_at - NULL until the mail has gone out.
--
-- IF NOT EXISTS so a re-run is a clean no-op.
BEGIN;

CREATE TABLE IF NOT EXISTS public.court_visibility_request (
    case_id   text        PRIMARY KEY CHECK (case_id ~ '^case-[0-9a-f]{8}$'),
    want      text        NOT NULL CHECK (want <> ''),
    why       text        NOT NULL DEFAULT '',
    scene_id  text        NOT NULL DEFAULT '',
    asked_at  timestamptz NOT NULL,
    mailed_at timestamptz
);

COMMIT;
