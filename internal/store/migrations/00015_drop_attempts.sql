-- Erases shots taken for good. Dropping the column also drops the check that
-- used it. Its replacement is NOT VALID because entries that only had shots
-- taken are kept, as days the player showed up, and now have no numbers.

-- +goose Up
ALTER TABLE shot_logs
    DROP COLUMN attempts,
    ADD CONSTRAINT shot_logs_logged_check CHECK (num_nonnulls(makes, pushups, dribble_seconds) > 0) NOT VALID;

-- +goose Down
ALTER TABLE shot_logs
    DROP CONSTRAINT shot_logs_logged_check,
    ADD COLUMN attempts integer CHECK (attempts > 0),
    ADD CONSTRAINT shot_logs_something_logged CHECK (num_nonnulls(attempts, makes, pushups, dribble_seconds) > 0) NOT VALID;
