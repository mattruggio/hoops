-- A player is known to others as their name plus their owner's username, so
-- one owner cannot have two with the same name. Any that exist get a number.

-- +goose Up
UPDATE players p SET name = left(p.name, 37) || ' ' || d.n
FROM (SELECT id, row_number() OVER (PARTITION BY user_id, lower(name) ORDER BY id) AS n FROM players) d
WHERE d.id = p.id AND d.n > 1;

CREATE UNIQUE INDEX players_user_id_name_key ON players (user_id, lower(name));

-- The new index covers lookups by user_id too.
DROP INDEX players_user_id_idx;

-- +goose Down
CREATE INDEX players_user_id_idx ON players (user_id);

DROP INDEX players_user_id_name_key;
