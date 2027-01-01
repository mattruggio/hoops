-- Every point in time is a timestamptz, which Postgres stores as UTC. Pages
-- convert to the signed-in user's time_zone.

-- +goose Up
CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username text NOT NULL CHECK (char_length(username) <= 30 AND username ~ '^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$'),
    password_digest text NOT NULL,
    time_zone text NOT NULL,
    avatar bytea,
    avatar_version text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Keeps the case people sign up with, but Matt and matt are the same name.
CREATE UNIQUE INDEX users_username_key ON users (lower(username));

-- Holds a hash of each session cookie's token, so a leaked table or backup
-- cannot be used to sign in.
CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);

CREATE TABLE players (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    number text NOT NULL DEFAULT '' CHECK (number ~ '^[0-9]{0,2}$'), -- text because 0 and 00 differ
    shared boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX players_user_id_idx ON players (user_id);

CREATE TABLE shot_logs (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id bigint NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    taken_at timestamptz NOT NULL,
    attempts integer NOT NULL CHECK (attempts > 0),
    makes integer NOT NULL CHECK (makes BETWEEN 0 AND attempts),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX shot_logs_player_id_taken_at_idx ON shot_logs (player_id, taken_at DESC);

-- +goose Down
DROP TABLE shot_logs;
DROP TABLE players;
DROP TABLE sessions;
DROP TABLE users;
