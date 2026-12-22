-- Following a player now takes their owner's approval, and nothing is public.
-- A row without approved_at is a request the owner has not answered.

-- +goose Up
ALTER TABLE follows ADD COLUMN approved_at timestamptz; -- existing follows were never approved, so they become requests

-- The app no longer reads players.shared. It stays for now because the
-- previous version is still running while this one deploys, and false is what
-- makes that version hide everyone.
ALTER TABLE players ALTER COLUMN shared SET DEFAULT false;

UPDATE players SET shared = false;

-- +goose Down
DELETE FROM follows WHERE approved_at IS NULL;

ALTER TABLE follows DROP COLUMN approved_at;

ALTER TABLE players ALTER COLUMN shared SET DEFAULT true;
