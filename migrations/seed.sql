-- Rows that a new database needs before the engine can start (LLM-1470).
-- deploy.yml loads this file right after schema.sql, only on a new database and
-- in the same transaction. Name the schema in every statement: schema.sql leaves
-- the search_path empty.

-- The one row of the world's own state. The engine refuses to start without it.
INSERT INTO public.world_state (id, phase) VALUES (1, 'day');
