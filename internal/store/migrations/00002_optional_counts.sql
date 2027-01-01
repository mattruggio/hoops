-- People may track shots taken, shots made, or both. NULL means the number
-- was not logged, which is different from 0. The existing checks already let
-- NULL through and still keep makes within attempts when both are there.

-- +goose Up
ALTER TABLE shot_logs
    ALTER COLUMN attempts DROP NOT NULL,
    ALTER COLUMN makes DROP NOT NULL,
    ADD CONSTRAINT shot_logs_something_logged CHECK (num_nonnulls(attempts, makes) > 0);

-- +goose Down
-- Fails, rather than losing entries, if any have only one number.
ALTER TABLE shot_logs
    DROP CONSTRAINT shot_logs_something_logged,
    ALTER COLUMN attempts SET NOT NULL,
    ALTER COLUMN makes SET NOT NULL;
