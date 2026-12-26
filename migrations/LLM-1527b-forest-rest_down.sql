-- LLM-1527b down: numbers 1 to 49 of the forest's trees go; the first 31, the catalog and
-- the good `log` stay. Run it with the engine stopped, or its next save writes them back.
-- Going back to an older engine does not need it.

BEGIN;

DELETE FROM village_object
 WHERE id IN (SELECT ('019e5f00-c401-7a10-9e00-0000152710' || lpad(nr::text, 2, '0'))::uuid FROM generate_series(1, 49) nr);

COMMIT;
