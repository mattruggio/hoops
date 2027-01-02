package store

import (
	"context"
	"time"
)

// FollowStatus is where a user stands with someone else's player.
type FollowStatus string

const (
	NotFollowing FollowStatus = ""
	Requested    FollowStatus = "requested"
	Approved     FollowStatus = "approved"
)

// PlayerCard is a player as other people see them. Until the owner approves
// the viewer it has only names: AvatarVersion is empty. It never has teams,
// which only the owner sees.
type PlayerCard struct {
	ID            int64
	Name          string
	AvatarVersion string
	UserID        int64 // the owner
	Username      string
	OwnerTimeZone string
	Follow        FollowStatus // the viewer's, empty for their own players
}

// Handle is the player's full name, unique across everyone: username/player.
func (p *PlayerCard) Handle() string { return p.Username + "/" + p.Name }

// OwnerLocation is the owner's time zone, which decides what counts as a day
// for badges. Otherwise a streak could look broken from another zone.
func (p *PlayerCard) OwnerLocation() *time.Location { return location(p.OwnerTimeZone) }

const (
	cardColumns = `p.id, p.name, p.user_id,
		CASE WHEN ` + visible + ` THEN p.avatar_version ELSE '' END AS avatar_version,
		 u.username, u.time_zone AS owner_time_zone,
		coalesce((SELECT CASE WHEN f.approved_at IS NULL THEN 'requested' ELSE 'approved' END
			FROM follows f WHERE f.user_id = $1 AND f.player_id = p.id), '') AS follow`

	// visible matches players user $1 may see in full: their own, and those
	// whose owner approved them. Every query for more than the name of
	// someone else's player must include it.
	visible = `(p.user_id = $1 OR EXISTS (
		SELECT FROM follows f WHERE f.user_id = $1 AND f.player_id = p.id AND f.approved_at IS NOT NULL))`
)

// VisiblePlayer finds a player whose progress the viewer may see.
func (s *Store) VisiblePlayer(ctx context.Context, viewerID, id int64) (PlayerCard, error) {
	return one[PlayerCard](ctx, s, `
		SELECT `+cardColumns+` FROM players p JOIN users u ON u.id = p.user_id
		WHERE p.id = $2 AND `+visible, viewerID, id)
}

// SearchPlayers finds anyone's players by any part of username/player.
func (s *Store) SearchPlayers(ctx context.Context, userID int64, query string, limit int) ([]PlayerCard, error) {
	return many[PlayerCard](ctx, s, `
		SELECT `+cardColumns+` FROM players p JOIN users u ON u.id = p.user_id
		WHERE strpos(lower(u.username || '/' || p.name), lower($2)) > 0
		ORDER BY lower(u.username), lower(p.name), p.id LIMIT $3`, userID, query, limit)
}

// Follows lists other people's players the user follows or asked to follow.
func (s *Store) Follows(ctx context.Context, userID int64) ([]PlayerCard, error) {
	return many[PlayerCard](ctx, s, `
		SELECT `+cardColumns+` FROM players p JOIN users u ON u.id = p.user_id
		WHERE EXISTS (SELECT FROM follows f WHERE f.user_id = $1 AND f.player_id = p.id)
		ORDER BY lower(p.name), p.id`, userID)
}

// RequestFollow asks a player's owner for approval. It answers ErrNotFound
// for the user's own players, and changes nothing if they already asked.
func (s *Store) RequestFollow(ctx context.Context, userID, playerID int64) error {
	return s.change(ctx, `
		INSERT INTO follows (user_id, player_id)
		SELECT $1, p.id FROM players p WHERE p.id = $2 AND p.user_id <> $1
		ON CONFLICT (user_id, player_id) DO UPDATE SET created_at = follows.created_at`, userID, playerID)
}

// Unfollow also takes back a request.
func (s *Store) Unfollow(ctx context.Context, userID, playerID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM follows WHERE user_id = $1 AND player_id = $2`, userID, playerID)
	return err
}

// Follower is someone who follows, or asks to follow, one of an owner's
// players.
type Follower struct {
	UserID     int64
	Username   string
	PlayerID   int64
	PlayerName string
	Approved   bool
}

const followerRows = `
	SELECT u.id AS user_id, u.username, p.id AS player_id, p.name AS player_name, f.approved_at IS NOT NULL AS approved
	FROM follows f JOIN players p ON p.id = f.player_id JOIN users u ON u.id = f.user_id
	WHERE p.user_id = $1 `

// FollowRequests lists the requests waiting for the owner, oldest first.
func (s *Store) FollowRequests(ctx context.Context, ownerID int64) ([]Follower, error) {
	return many[Follower](ctx, s, followerRows+`AND f.approved_at IS NULL ORDER BY f.created_at, u.id, p.id`, ownerID)
}

// PlayerFollowers lists who follows or asks to follow one of the owner's
// players, requests first.
func (s *Store) PlayerFollowers(ctx context.Context, ownerID, playerID int64) ([]Follower, error) {
	return many[Follower](ctx, s, followerRows+`AND p.id = $2 ORDER BY approved, lower(u.username)`, ownerID, playerID)
}

func (s *Store) ApproveFollower(ctx context.Context, ownerID, playerID, followerID int64) error {
	return s.change(ctx, `
		UPDATE follows f SET approved_at = coalesce(f.approved_at, now()) FROM players p
		WHERE p.id = f.player_id AND p.id = $2 AND p.user_id = $1 AND f.user_id = $3`, ownerID, playerID, followerID)
}

// RemoveFollower declines a request, or takes back an approval.
func (s *Store) RemoveFollower(ctx context.Context, ownerID, playerID, followerID int64) error {
	return s.change(ctx, `
		DELETE FROM follows f USING players p
		WHERE p.id = f.player_id AND p.id = $2 AND p.user_id = $1 AND f.user_id = $3`, ownerID, playerID, followerID)
}

type Leader struct {
	PlayerCard
	Total *int // of whichever number the board ranks, nil if never logged
}

// LeaderBoard is which number the players page ranks by.
type LeaderBoard string

const (
	Made        LeaderBoard = "made"
	Pushups     LeaderBoard = "pushups"
	WallSits    LeaderBoard = "wallsits"
	WorkoutTime LeaderBoard = "time"
)

var leaderColumns = map[LeaderBoard]string{
	Made:        "l.makes",
	Pushups:     "l.pushups",
	WallSits:    "l.dribble_seconds",
	WorkoutTime: "l.workout_seconds",
}

// Valid reports whether there is such a ranking.
func (b LeaderBoard) Valid() bool { return leaderColumns[b] != "" }

// Leaders lists all of the user's own players and the ones they follow,
// ranked by a total since a moment (the zero time means ever).
func (s *Store) Leaders(ctx context.Context, userID int64, board LeaderBoard, since time.Time, limit int) ([]Leader, error) {
	return many[Leader](ctx, s, `
		SELECT `+cardColumns+`, sum(`+leaderColumns[board]+`) AS total
		FROM players p
		JOIN users u ON u.id = p.user_id
		LEFT JOIN shot_logs l ON l.player_id = p.id AND l.taken_at >= $2
		WHERE `+visible+`
		GROUP BY p.id, u.id
		ORDER BY coalesce(sum(`+leaderColumns[board]+`), 0) DESC, lower(p.name), p.id
		LIMIT $3`, userID, since, limit)
}

// PlayerTotals adds up one player's entries. A number is nil if none of them
// logged it.
type PlayerTotals struct {
	PlayerID                                       int64
	Makes, Pushups, WallSitSeconds, WorkoutSeconds *int
}

// VisibleTotals adds up entries since a moment for each player the user owns
// or follows.
func (s *Store) VisibleTotals(ctx context.Context, userID int64, since time.Time) ([]PlayerTotals, error) {
	return many[PlayerTotals](ctx, s, `
		SELECT p.id AS player_id, sum(l.makes) AS makes, sum(l.pushups) AS pushups,
			sum(l.dribble_seconds) AS wall_sit_seconds, sum(l.workout_seconds) AS workout_seconds
		FROM shot_logs l JOIN players p ON p.id = l.player_id
		WHERE l.taken_at >= $2 AND `+visible+`
		GROUP BY p.id`, userID, since)
}
