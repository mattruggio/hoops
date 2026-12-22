package store

import (
	"context"
	"time"
)

// PlayerCard is a player as other people see them. It leaves out teams,
// which only the owner sees.
type PlayerCard struct {
	ID            int64
	Name          string
	Number        string
	AvatarVersion string
	Shared        bool
	UserID        int64 // the owner
	Username      string
	Following     bool // by the viewer; false for their own players
}

const cardColumns = `p.id, p.name, p.number, p.avatar_version, p.shared, p.user_id, u.username,
	EXISTS (SELECT FROM follows f WHERE f.user_id = $1 AND f.player_id = p.id) AS following`

// followed matches the players user $1 follows and may see: always their
// own, and others while they are shared.
const followed = `(p.user_id = $1 OR p.shared AND EXISTS (SELECT FROM follows f WHERE f.user_id = $1 AND f.player_id = p.id))`

// PlayerCard finds a player the viewer owns or that is shared.
func (s *Store) PlayerCard(ctx context.Context, viewerID, id int64) (PlayerCard, error) {
	return one[PlayerCard](ctx, s, `
		SELECT `+cardColumns+` FROM players p JOIN users u ON u.id = p.user_id
		WHERE p.id = $2 AND (p.user_id = $1 OR p.shared)`, viewerID, id)
}

// Following lists the user's own players, then the others they follow.
func (s *Store) Following(ctx context.Context, userID int64) ([]PlayerCard, error) {
	return many[PlayerCard](ctx, s, `
		SELECT `+cardColumns+` FROM players p JOIN users u ON u.id = p.user_id
		WHERE `+followed+` ORDER BY p.user_id <> $1, lower(p.name), p.id`, userID)
}

// Discover suggests shared players the user does not follow, most recently
// active first.
func (s *Store) Discover(ctx context.Context, userID int64, limit int) ([]PlayerCard, error) {
	return many[PlayerCard](ctx, s, `
		SELECT `+cardColumns+` FROM players p JOIN users u ON u.id = p.user_id
		WHERE p.shared AND NOT `+followed+`
		ORDER BY (SELECT max(l.created_at) FROM shot_logs l WHERE l.player_id = p.id) DESC NULLS LAST, p.id DESC
		LIMIT $2`, userID, limit)
}

// SearchPlayers finds players the user may see by part of the player's name
// or their owner's username.
func (s *Store) SearchPlayers(ctx context.Context, userID int64, query string, limit int) ([]PlayerCard, error) {
	return many[PlayerCard](ctx, s, `
		SELECT `+cardColumns+` FROM players p JOIN users u ON u.id = p.user_id
		WHERE (p.shared OR p.user_id = $1)
			AND (strpos(lower(p.name), lower($2)) > 0 OR strpos(lower(u.username), lower($2)) > 0)
		ORDER BY lower(p.name), p.id LIMIT $3`, userID, query, limit)
}

// Follow answers ErrNotFound for players who are not shared, and for the
// user's own, which need no following.
func (s *Store) Follow(ctx context.Context, userID, playerID int64) error {
	return s.change(ctx, `
		INSERT INTO follows (user_id, player_id)
		SELECT $1, p.id FROM players p WHERE p.id = $2 AND p.shared AND p.user_id <> $1
		ON CONFLICT (user_id, player_id) DO UPDATE SET created_at = follows.created_at`, userID, playerID)
}

func (s *Store) Unfollow(ctx context.Context, userID, playerID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM follows WHERE user_id = $1 AND player_id = $2`, userID, playerID)
	return err
}

type Leader struct {
	PlayerID          int64
	Name              string
	Number            string
	UserID            int64
	Username          string
	UserAvatarVersion string
	AvatarVersion     string // the player's own photo
	Taken             int
	Made              int
}

// LeaderBoard is what a leaderboard ranks players by.
type LeaderBoard string

const (
	Made    LeaderBoard = "made"
	Taken   LeaderBoard = "taken"
	Percent LeaderBoard = "pct"
)

var leaderOrder = map[LeaderBoard]string{
	Made:    "made DESC, taken",
	Taken:   "taken DESC, made DESC",
	Percent: "sum(l.makes)::numeric / sum(l.attempts) DESC, taken DESC",
}

// LeaderFilter narrows a leaderboard down.
type LeaderFilter struct {
	Since      time.Time // the zero time means ever
	MinTaken   int
	FollowedBy int64 // a user's id, or 0 for every shared player
	Limit      int
}

// Leaders ranks shared players. Filtered to a user's follows, it includes
// their own players even if unshared, since only they see it.
func (s *Store) Leaders(ctx context.Context, board LeaderBoard, f LeaderFilter) ([]Leader, error) {
	return many[Leader](ctx, s, `
		SELECT p.id AS player_id, p.name, p.number, u.id AS user_id, u.username,
			u.avatar_version AS user_avatar_version, p.avatar_version,
			sum(l.attempts) AS taken, sum(l.makes) AS made
		FROM shot_logs l
		JOIN players p ON p.id = l.player_id
		JOIN users u ON u.id = p.user_id
		WHERE l.taken_at >= $2 AND CASE WHEN $1::bigint = 0 THEN p.shared ELSE `+followed+` END
		GROUP BY p.id, u.id
		HAVING sum(l.attempts) >= $3
		ORDER BY `+leaderOrder[board]+`, p.id
		LIMIT $4`, f.FollowedBy, f.Since, f.MinTaken, f.Limit)
}
