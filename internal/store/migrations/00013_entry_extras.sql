-- Extras for an entry, all optional. NULL means not logged, as with shots. An
-- entry needs any one number now, so push-ups alone count as a workout.

-- +goose Up
ALTER TABLE shot_logs
    ADD COLUMN pushups integer CHECK (pushups >= 0),
    ADD COLUMN dribble_seconds integer CHECK (dribble_seconds >= 0),
    ADD COLUMN note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    DROP CONSTRAINT shot_logs_something_logged,
    ADD CONSTRAINT shot_logs_something_logged CHECK (num_nonnulls(attempts, makes, pushups, dribble_seconds) > 0);

-- +goose Down
-- Fails, rather than losing entries, if any have no shots.
ALTER TABLE shot_logs
    DROP CONSTRAINT shot_logs_something_logged,
    ADD CONSTRAINT shot_logs_something_logged CHECK (num_nonnulls(attempts, makes) > 0),
    DROP COLUMN note,
    DROP COLUMN dribble_seconds,
    DROP COLUMN pushups;
