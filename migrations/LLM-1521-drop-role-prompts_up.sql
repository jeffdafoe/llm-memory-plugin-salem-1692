-- LLM-1521: drop the role prompts of the first version, the columns
-- instructions, tools and behaviors of attribute_definition.
--
-- Nothing reads them. The engine loads slug and display_name
-- (loadAllAttributeDefinitionsSQL), and the text was in none of 12,211 villager
-- turns between 2026-12-18 and 2026-12-23. Seven roles still had it. It names
-- tools that villagers do not have now (serve, pay), and one text has a player's
-- name in an example. No view, index, constraint or foreign key uses the
-- columns.
--
-- description stays. Nothing loads it either, but it says what a role is.
-- npc_sprite.behaviors is another column, and the engine reads it.
--
-- The engine reads this table at start only and never writes it.

BEGIN;

ALTER TABLE public.attribute_definition
    DROP COLUMN IF EXISTS instructions,
    DROP COLUMN IF EXISTS tools,
    DROP COLUMN IF EXISTS behaviors;

COMMIT;
