-- LLM-1582 down: no hitching posts.

BEGIN;

DELETE FROM village_object WHERE asset_id = 'd199aa13-a6ec-5054-9f32-27f4fc97b115';
DELETE FROM asset_state WHERE asset_id = 'd199aa13-a6ec-5054-9f32-27f4fc97b115';
DELETE FROM asset WHERE id = 'd199aa13-a6ec-5054-9f32-27f4fc97b115';

COMMIT;
