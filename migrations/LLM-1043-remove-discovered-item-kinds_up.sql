-- LLM-1043: remove every engine-minted item_kind (category 'unknown').
--
-- ZBBS-WORK-412 item discovery minted an inert kind whenever an NPC named a
-- good not in the catalog (consume / sell / pay_items goods). LLM-1043 removes
-- the mint: an unknown name is now an error the tool returns, and the checkpoint
-- no longer writes discovered kinds back. A minted row made the name valid
-- everywhere resolveItemKind runs, so the pay_with_item buy path accepted
-- offers no seller could fill (the live 'room' loop, 2026-11-25..30). This
-- migration deletes the rows the mint left. Same posture as LLM-218 ('berries')
-- and LLM-290 ('coin'), generalized to every 'unknown' row.
--
-- References. item_recipe, item_satisfies and actor_produce_state cascade on
-- delete (a minted kind has no rows there anyway). actor_inventory, pay_ledger
-- and scene_quote are RESTRICT. Rather than list them, the DO block reads every
-- non-cascading FK onto item_kind(name) from pg_constraint, so a table added
-- later is checked too.
--
-- 'room' is the one minted kind expected to carry history: the innkeepers'
-- guests offered for it. The engine persists only ACCEPTED pay_ledger rows
-- (pending offers are restart-lossy, decided 2026-05-20), and a keeper could
-- never accept a 'room' offer (no stock), so the expected count is 0 — but the
-- live count was never checked. The LLM-218 precedent handles it:
--   * a 'room' row still 'pending' (a legacy v1 row; v2 never writes one) is
--     closed as 'withdrawn' — a pending offer moved no coins.
--   * an ACCEPTED 'room' row whose fulfillment is still open ('ready' or
--     'pending') is an Order the engine would reload at boot. Repointing it to
--     nights_stay would turn it into a live room booking, and closing it raises
--     a refund question. The migration aborts: that needs a human decision.
--   * every other 'room' row is repointed to nights_stay, the item the guest
--     wanted, so history stays readable (LLM-596: one vocabulary beats a split
--     one). A repoint that collides with pay_ledger_lodging_active_once aborts
--     the migration on the unique index, which is the safe outcome.
-- Any OTHER reference to an 'unknown' kind is unexpected (every other mint site
-- rejected in the same tick) and aborts, as LLM-290 did.
--
-- Run with the engine stopped (deploy.sh: stop -> migrate -> start). A running
-- pre-LLM-1043 engine would write its discovered kinds back at the next
-- checkpoint. Rerun-safe: a second run finds no 'unknown' rows and does nothing.

BEGIN;

DO $$
DECLARE
    fk record;
    ref_count bigint;
BEGIN
    IF EXISTS (
        SELECT 1 FROM pay_ledger pl
         JOIN item_kind ik ON ik.name = pl.item_kind
        WHERE ik.name = 'room' AND ik.category = 'unknown'
          AND pl.state = 'accepted' AND pl.fulfillment_status IN ('ready', 'pending')
    ) THEN
        RAISE EXCEPTION 'LLM-1043: an accepted pay_ledger row for the minted room kind is still an open Order — settle or expire it through the engine before removing the kind';
    END IF;

    UPDATE pay_ledger
       SET state = 'withdrawn', resolved_at = now()
     WHERE item_kind = 'room'
       AND state = 'pending'
       AND EXISTS (SELECT 1 FROM item_kind WHERE name = 'room' AND category = 'unknown');

    IF EXISTS (
        SELECT 1 FROM pay_ledger pl
         JOIN item_kind ik ON ik.name = pl.item_kind
        WHERE ik.name = 'room' AND ik.category = 'unknown'
    ) THEN
        IF NOT EXISTS (SELECT 1 FROM item_kind WHERE name = 'nights_stay') THEN
            RAISE EXCEPTION 'LLM-1043: pay_ledger rows reference the minted room kind but nights_stay does not exist to repoint them to';
        END IF;
        UPDATE pay_ledger
           SET item_kind = 'nights_stay'
         WHERE item_kind = 'room';
    END IF;

    -- Every remaining reference through a non-cascading FK is unexpected.
    -- confdeltype 'c' = ON DELETE CASCADE; every other action blocks or
    -- changes a row, so it must hold no reference to a kind about to go. The
    -- count below joins one column to item_kind.name, so a FK of any other
    -- shape (several columns, or onto another key) aborts by name instead of
    -- being miscounted.
    FOR fk IN
        SELECT c.conname, c.conrelid::regclass AS tbl, a.attname AS col,
               cardinality(c.conkey) AS ncols, ra.attname AS refcol
          FROM pg_constraint c
          JOIN pg_attribute a  ON a.attrelid = c.conrelid  AND a.attnum = c.conkey[1]
          JOIN pg_attribute ra ON ra.attrelid = c.confrelid AND ra.attnum = c.confkey[1]
         WHERE c.contype = 'f'
           AND c.confrelid = 'item_kind'::regclass
           AND c.confdeltype <> 'c'
    LOOP
        IF fk.ncols <> 1 OR fk.refcol <> 'name' THEN
            RAISE EXCEPTION 'LLM-1043: foreign key % on % is not a single column onto item_kind(name) — this migration cannot check it; extend the check before removing the kinds', fk.conname, fk.tbl;
        END IF;
        EXECUTE format(
            'SELECT count(*) FROM %s t JOIN item_kind ik ON ik.name = t.%I WHERE ik.category = %L',
            fk.tbl, fk.col, 'unknown')
        INTO ref_count;
        IF ref_count > 0 THEN
            RAISE EXCEPTION 'LLM-1043: % row(s) in %.% reference an engine-minted (unknown) item kind — decide how to handle them before removing the kinds', ref_count, fk.tbl, fk.col;
        END IF;
    END LOOP;
END $$;

DELETE FROM item_kind
WHERE category = 'unknown';

COMMIT;
