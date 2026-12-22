package store

import (
	"context"
	"time"
)

// ShotLog is one entry: what a player did in one workout. Each number is nil
// when not logged, but never all of them.
type ShotLog struct {
	ID         int64
	PlayerID   int64
	PlayerName string
	TakenAt    time.Time
	Attempts   *int
	Makes      *int
	Pushups    *int
	// WallSitSeconds is time spent in wall sits. Its column is still called
	// dribble_seconds, the name it was first added under.
	WallSitSeconds *int
	Note           string
}

const shotColumns = `l.id, l.player_id, p.name AS player_name, l.taken_at, l.attempts, l.makes, l.pushups, l.dribble_seconds AS wall_sit_seconds, l.note`

// AllShots returns every entry of the user's players, for stats.
func (s *Store) AllShots(ctx context.Context, userID int64) ([]ShotLog, error) {
	return many[ShotLog](ctx, s, `
		SELECT `+shotColumns+` FROM shot_logs l JOIN players p ON p.id = l.player_id
		WHERE p.user_id = $1 ORDER BY l.taken_at, l.id`, userID)
}

// PlayerShots returns every entry of one player, whoever owns them. Check that
// the viewer may see the player first.
func (s *Store) PlayerShots(ctx context.Context, playerID int64) ([]ShotLog, error) {
	return many[ShotLog](ctx, s, `
		SELECT `+shotColumns+` FROM shot_logs l JOIN players p ON p.id = l.player_id
		WHERE p.id = $1 ORDER BY l.taken_at, l.id`, playerID)
}

// Shots pages through entries, newest first: those of one player the user may
// see, or with playerID 0, of all their own players.
func (s *Store) Shots(ctx context.Context, userID, playerID int64, limit, offset int) ([]ShotLog, error) {
	return many[ShotLog](ctx, s, `
		SELECT `+shotColumns+` FROM shot_logs l JOIN players p ON p.id = l.player_id
		WHERE CASE WHEN $2::bigint = 0 THEN p.user_id = $1 ELSE p.id = $2 AND `+visible+` END
		ORDER BY l.taken_at DESC, l.id DESC LIMIT $3 OFFSET $4`, userID, playerID, limit, offset)
}

func (s *Store) Shot(ctx context.Context, userID, id int64) (ShotLog, error) {
	return one[ShotLog](ctx, s, `
		SELECT `+shotColumns+` FROM shot_logs l JOIN players p ON p.id = l.player_id
		WHERE l.id = $1 AND p.user_id = $2`, id, userID)
}

func (s *Store) CreateShot(ctx context.Context, userID int64, l ShotLog) error {
	return s.change(ctx, `
		INSERT INTO shot_logs (player_id, taken_at, attempts, makes, pushups, dribble_seconds, note)
		SELECT p.id, $3, $4, $5, $6, $7, $8 FROM players p WHERE p.id = $1 AND p.user_id = $2`,
		l.PlayerID, userID, l.TakenAt, l.Attempts, l.Makes, l.Pushups, l.WallSitSeconds, l.Note)
}

// UpdateShot can also move the entry to another of the user's players.
func (s *Store) UpdateShot(ctx context.Context, userID int64, l ShotLog) error {
	return s.change(ctx, `
		UPDATE shot_logs l SET player_id = target.id, taken_at = $4, attempts = $5, makes = $6,
			pushups = $7, dribble_seconds = $8, note = $9, updated_at = now()
		FROM players owner, players target
		WHERE l.id = $1 AND owner.id = l.player_id AND owner.user_id = $2 AND target.id = $3 AND target.user_id = $2`,
		l.ID, userID, l.PlayerID, l.TakenAt, l.Attempts, l.Makes, l.Pushups, l.WallSitSeconds, l.Note)
}

func (s *Store) DeleteShot(ctx context.Context, userID, id int64) error {
	return s.change(ctx, `
		DELETE FROM shot_logs l USING players p WHERE l.id = $1 AND p.id = l.player_id AND p.user_id = $2`, id, userID)
}
