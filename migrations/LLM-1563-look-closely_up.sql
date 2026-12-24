-- LLM-1563: a thing in the village that a player can look at closely.
--
-- game_text holds words by group, index and language, for whatever shows them: a
-- gravestone now, a letter or a page later. object_look says which placed object
-- can be looked at, which large picture shows it (client/assets/looks/) and which
-- text is on it. A second kind of thing is two more rows and a picture.
--
-- NO WORDS ARE IN THIS FILE, on purpose: the repository is public, and what the
-- stones say is for players to find. They are set on the server, with POST
-- /api/village/umbilical/text/set. A stone without its text does not open: it is
-- a stone like any other, here and in every village that has no texts.
--
-- The 14 graves of the burying ground (LLM-1557) get their pictures here, where
-- they stand. They also get the place where a visitor stands: at the foot of the
-- grave, or at its head where the wall is right behind it. The default is a tile
-- further off, which for those two is outside the wall.
--
-- ENGINE-OWNED data, read at boot; deploy.sh runs stop -> migrate -> start.
-- A rerun does nothing: a look that an operator changed or took away stays so.
-- llm1563_stand keeps which standing places this file set, for the down.

BEGIN;

CREATE TABLE IF NOT EXISTS game_text (
    text_group text NOT NULL CHECK (text_group ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    text_index integer NOT NULL CHECK (text_index >= 0),
    language text NOT NULL DEFAULT 'en' CHECK (language ~ '^[a-z]{2}(-[A-Z]{2})?$'),
    body text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (text_group, text_index, language)
);

-- No foreign key to game_text: a text has a row for each language, and a thing
-- can be there before its words.
CREATE TABLE IF NOT EXISTS object_look (
    object_id uuid PRIMARY KEY REFERENCES village_object(id) ON DELETE CASCADE,
    picture text NOT NULL CHECK (picture ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    text_group text NOT NULL CHECK (text_group ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    text_index integer NOT NULL CHECK (text_index >= 0)
);

DO $$
BEGIN
    IF to_regclass('public.llm1563_stand') IS NOT NULL THEN
        RETURN;
    END IF;
    CREATE TABLE llm1563_stand (object_id uuid PRIMARY KEY, stand_y integer NOT NULL);

    CREATE TEMP TABLE llm1563_grave (object_id uuid PRIMARY KEY, picture text, text_index integer, stand_y integer) ON COMMIT DROP;
    INSERT INTO llm1563_grave VALUES
        ('dc12fc3b-7cd2-5de3-b174-2311001b44a1', 'grave-1', 1, 1),
        ('95a53f79-cad2-567c-b640-08a5f85d1912', 'grave-2', 2, 1),
        ('b1466f60-7df1-57ce-90f5-c252ebe25afd', 'grave-3', 3, 1),
        ('928054f0-d416-5cf5-8d07-4e510f350038', 'grave-4', 4, 1),
        ('35703eef-8ffb-5e3c-ad3f-0333f8e2466e', 'grave-5', 5, 1),
        ('ce74dd17-d9cf-5cab-bad7-2e80a56c1c61', 'grave-6', 6, 1),
        ('dded07ec-5635-5443-a1c3-3c5990eb4918', 'grave-7', 7, 1),
        ('450de215-1597-50b1-b169-3aef8e245c0d', 'grave-8', 8, 1),
        ('ad38b0bb-b707-5b15-a998-beefc5ba7ed8', 'grave-9', 9, 1),
        ('7da5e2c9-aee4-52b8-869d-def3cda6e077', 'grave-10', 10, 1),
        ('f2b74e1a-ce2b-5fb8-b7dc-30a5b85d024e', 'grave-11', 11, -1),
        ('7376bd74-36b3-5221-b779-ded86516c607', 'grave-12', 12, 1),
        ('028d9ee7-6694-5ec9-b353-2a55aa272176', 'grave-13', 13, 1),
        ('0e6ee418-7277-5609-99ee-b02161fe971d', 'grave-14', 14, -1);

    -- Only a place that nobody has set by hand.
    WITH placed AS (
        UPDATE village_object o SET loiter_offset_x = 0, loiter_offset_y = g.stand_y
          FROM llm1563_grave g
         WHERE o.id = g.object_id AND o.loiter_offset_x IS NULL AND o.loiter_offset_y IS NULL
        RETURNING o.id, g.stand_y
    )
    INSERT INTO llm1563_stand SELECT id, stand_y FROM placed;

    INSERT INTO object_look (object_id, picture, text_group, text_index)
    SELECT g.object_id, g.picture, 'burying-ground', g.text_index
      FROM llm1563_grave g JOIN village_object o ON o.id = g.object_id;
END $$;

COMMIT;
