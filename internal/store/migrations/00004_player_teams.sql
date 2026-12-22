-- Teams are only names on a player's profile, with no identity of their own.

-- +goose Up
ALTER TABLE players ADD COLUMN teams text[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE players DROP COLUMN teams;
