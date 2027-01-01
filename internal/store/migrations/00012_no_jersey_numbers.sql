-- Jersey numbers are gone: a player can have a different one on each team. The
-- saved ones are erased, since nobody can see or change them anymore. The
-- empty column stays for now, because the previous version is still running
-- while this one deploys.

-- +goose Up
UPDATE players SET number = '' WHERE number <> '';

-- +goose Down
SELECT 1;
