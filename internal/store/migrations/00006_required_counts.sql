-- Every entry now needs both numbers, so that totals and percentages compare
-- fairly between players. Fails if an entry has only one, rather than guess
-- the other.

-- +goose Up
ALTER TABLE shot_logs
    DROP CONSTRAINT shot_logs_something_logged,
    ALTER COLUMN attempts SET NOT NULL,
    ALTER COLUMN makes SET NOT NULL;

-- +goose Down
ALTER TABLE shot_logs
    ALTER COLUMN attempts DROP NOT NULL,
    ALTER COLUMN makes DROP NOT NULL,
    ADD CONSTRAINT shot_logs_something_logged CHECK (num_nonnulls(attempts, makes) > 0);
