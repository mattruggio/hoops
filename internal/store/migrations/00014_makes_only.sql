-- Hoops only counts shots made now. The attempts column stays, unused, since
-- the previous version still reads it while this one starts, but its old values
-- must not limit makes any more.

-- +goose Up
ALTER TABLE shot_logs
    DROP CONSTRAINT shot_logs_check,
    ADD CONSTRAINT shot_logs_makes_check CHECK (makes >= 0);

-- +goose Down
ALTER TABLE shot_logs
    DROP CONSTRAINT shot_logs_makes_check,
    ADD CONSTRAINT shot_logs_check CHECK (makes >= 0 AND makes <= attempts) NOT VALID;
