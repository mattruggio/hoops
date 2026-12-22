-- Usernames and player names follow one rule, so that username/player is a
-- clean, unique name for each player: up to 30 letters and numbers, with
-- single hyphens or underscores between them. Existing player names are
-- converted: accents and apostrophes go, and anything else that is not
-- allowed becomes a hyphen.

-- +goose Up
ALTER TABLE users DROP CONSTRAINT users_username_check;

ALTER TABLE users ADD CONSTRAINT users_username_check
    CHECK (char_length(username) <= 30 AND username ~ '^[A-Za-z0-9]+([-_][A-Za-z0-9]+)*$');

ALTER TABLE players DROP CONSTRAINT players_name_check;

DROP INDEX players_user_id_name_key;

UPDATE players SET name = regexp_replace(normalize(name, NFD), '[\u0300-\u036f''\u2019]', '', 'g')
WHERE name !~ '^[A-Za-z0-9]+([-_][A-Za-z0-9]+)*$';

UPDATE players SET name = regexp_replace(name, '[^A-Za-z0-9]+', '-', 'g')
WHERE name !~ '^[A-Za-z0-9]+([-_][A-Za-z0-9]+)*$';

UPDATE players SET name = btrim(left(btrim(name, '-_'), 30), '-_');

UPDATE players SET name = 'player-' || id WHERE name = '';

UPDATE players p SET name = btrim(left(p.name, 29 - length(p.id::text)), '-_') || '-' || p.id
FROM (SELECT id, row_number() OVER (PARTITION BY user_id, lower(name) ORDER BY id) AS n FROM players) d
WHERE d.id = p.id AND d.n > 1;

ALTER TABLE players ADD CONSTRAINT players_name_check
    CHECK (char_length(name) <= 30 AND name ~ '^[A-Za-z0-9]+([-_][A-Za-z0-9]+)*$');

CREATE UNIQUE INDEX players_user_id_name_key ON players (user_id, lower(name));

-- +goose Down
ALTER TABLE players DROP CONSTRAINT players_name_check;

ALTER TABLE players ADD CONSTRAINT players_name_check CHECK (char_length(name) BETWEEN 1 AND 40);

-- Usernames with underscores may exist by now, so their rule stays.
