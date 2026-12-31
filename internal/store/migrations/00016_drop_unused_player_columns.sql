-- Nothing has read these since 00009 and 00012, which kept them only so the
-- version before each could keep running during its deploy.

-- +goose Up
ALTER TABLE players
    DROP COLUMN shared,
    DROP COLUMN number;

-- +goose Down
ALTER TABLE players
    ADD COLUMN number text NOT NULL DEFAULT '' CHECK (number ~ '^[0-9]{0,2}$'),
    ADD COLUMN shared boolean NOT NULL DEFAULT false;
