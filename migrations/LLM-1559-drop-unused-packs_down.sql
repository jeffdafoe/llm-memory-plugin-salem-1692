-- LLM-1559 down: the three rows again, as they were on 2026-12-27. The older downs
-- that bring back the Tiny Swords assets and sheep need theirs.
--
-- The pictures do not come back with it, and must not go back on a public server.
-- After those older downs (LLM-1071, LLM-1240, LLM-1295, LLM-1299, LLM-1309,
-- LLM-1525, LLM-1528, LLM-1556, LLM-1557, LLM-1561) the village has buildings,
-- trees and sheep with no picture. To see them on a closed copy of the village,
-- take tilesets/tiny-swords/ from the git history of the private tiles repo.

INSERT INTO tileset_pack (id, name, url)
VALUES ('mystic-woods', 'Mystic Woods', 'https://game-endeavor.itch.io/mystic-woods'),
       ('rgs-cc0', 'CC0 Top Down Tileset', 'https://rgs-dev.itch.io/cc0-top-down-tileset-template'),
       ('tiny-swords', 'Tiny Swords', 'https://pixelfrog-assets.itch.io/tiny-swords')
ON CONFLICT (id) DO NOTHING;
