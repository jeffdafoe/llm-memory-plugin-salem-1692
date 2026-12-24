-- Undo LLM-1563. THE WORDS GO WITH game_text: they are in no file of this
-- repository, so save the table first if they are wanted again.
--
-- The graves' standing places go back to the default where they are still as the
-- up set them.

BEGIN;

UPDATE village_object o SET loiter_offset_x = NULL, loiter_offset_y = NULL
  FROM object_look l
 WHERE l.object_id = o.id AND l.text_group = 'burying-ground'
   AND o.loiter_offset_x = 0
   AND o.loiter_offset_y = CASE WHEN l.text_index IN (11, 14) THEN -1 ELSE 1 END;

DROP TABLE IF EXISTS object_look;
DROP TABLE IF EXISTS game_text;

COMMIT;
