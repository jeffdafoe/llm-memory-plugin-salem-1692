-- LLM-1261 down: deliberately a no-op.
--
-- On prod the pit was already named before this migration ran: the live fix
-- went through the umbilical on 2026-12-07, so the up wrote nothing there.
-- A name match cannot tell a name this migration gave from that earlier one.
-- Clearing it would make the pit invisible to Malcolm Reid again (see the up),
-- and he would stop digging. Rolling back this migration therefore leaves the
-- name as it is. To unname the pit, use the editor.

DO $$
BEGIN
    RAISE NOTICE 'LLM-1261: pit-name down is a no-op; the pit keeps its name';
END $$;
