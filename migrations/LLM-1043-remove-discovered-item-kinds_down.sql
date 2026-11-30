-- LLM-1043 down: deliberately does nothing.
--
-- The up deleted every engine-minted ('unknown') item_kind. Those rows were
-- telemetry with no definition of their own (name, a label made from the name,
-- category 'unknown'), and their names were never recorded anywhere else, so
-- there is nothing exact to restore. The engine after LLM-1043 neither mints
-- nor reads such rows, and an older engine re-mints a kind the first time an
-- NPC names it, so rolling the code back needs no rows here.
--
-- The up's pay_ledger changes ('room' rows closed or repointed to
-- nights_stay) are not reversed either: no row records which rows were
-- touched, and a guess would rewrite real nights_stay history.

BEGIN;
COMMIT;
