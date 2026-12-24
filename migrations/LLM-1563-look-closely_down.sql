-- Undo LLM-1563. THE WORDS GO WITH game_text: they are in no file of this
-- repository, so save the table first if they are wanted again.
--
-- The graves' standing places go back to the default where the up set them and
-- nobody has moved them since.

BEGIN;

DO $$
BEGIN
    -- A second run finds nothing to put back.
    IF to_regclass('public.llm1563_stand') IS NULL THEN
        RETURN;
    END IF;
    UPDATE village_object o SET loiter_offset_x = NULL, loiter_offset_y = NULL
      FROM llm1563_stand s
     WHERE s.object_id = o.id AND o.loiter_offset_x = 0 AND o.loiter_offset_y = s.stand_y;
END $$;

DROP TABLE IF EXISTS llm1563_stand;
DROP TABLE IF EXISTS object_look;
DROP TABLE IF EXISTS game_text;

COMMIT;
