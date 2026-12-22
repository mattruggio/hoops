-- +goose Up
ALTER TABLE players
    ADD COLUMN avatar bytea,
    ADD COLUMN avatar_version text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE players
    DROP COLUMN avatar,
    DROP COLUMN avatar_version;
