-- Players a user follows besides their own, which they always follow. A
-- follow outlives the player being unshared: queries hide it until the
-- player is shared again.

-- +goose Up
CREATE TABLE follows (
    user_id bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    player_id bigint NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, player_id)
);

CREATE INDEX follows_player_id_idx ON follows (player_id);

-- +goose Down
DROP TABLE follows;
