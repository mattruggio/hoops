-- How long the workout took. It is optional, and enough for an entry on its
-- own, like the other numbers. NOT VALID because some old entries have none.

-- +goose Up
ALTER TABLE shot_logs
    ADD COLUMN workout_seconds integer CHECK (workout_seconds >= 0),
    DROP CONSTRAINT shot_logs_logged_check,
    ADD CONSTRAINT shot_logs_logged_check CHECK (num_nonnulls(makes, pushups, dribble_seconds, workout_seconds) > 0) NOT VALID;

-- +goose Down
ALTER TABLE shot_logs
    DROP CONSTRAINT shot_logs_logged_check,
    DROP COLUMN workout_seconds,
    ADD CONSTRAINT shot_logs_logged_check CHECK (num_nonnulls(makes, pushups, dribble_seconds) > 0) NOT VALID;
