-- LLM-1518: clear Master Whitcombe's false memory of Jefferey.
--
-- WHY: the visit-end fold wrote on 2026-10-09 that Jefferey came hollow-eyed to
-- Whitcombe's own door, called him by name three times and begged for stew. He had
-- overheard three lines said to John Ellis. The memory is in his prompt on every visit,
-- and the next fold carries it forward. The engine change of this ticket stops new ones.
--
-- WHAT THIS DOES: empties summary_text and last_consolidated_at of that one pair, only
-- while the text still says "my door": a traveler meets players in Salem only, so that
-- claim is false in any wording, and a visit that ends before this runs can reword the
-- rest of the story. He then knows Jefferey as a man he has met, and
-- the next fold starts clean. salient_facts is not touched.
--
-- Checkpoint-written table: deploy.sh runs stop -> migrate -> start. Do not apply it by
-- hand against a running engine. A rerun, or a database without the row, changes nothing.

BEGIN;

UPDATE recurring_visitor_acquaintance
   SET summary_text = '', last_consolidated_at = NULL
 WHERE recurring_visitor_id = 'rvis-cd04f118'
   AND pc_actor_id = 'fbe57b25-24f3-4c62-a66e-9e9d8b0bd2b1'
   AND summary_text ~* '\mmy (own )?door\M';

COMMIT;
