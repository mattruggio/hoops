package store

import (
	"context"
	"time"
)

// ShotLog is one entry: what a player did in one workout. Each number is nil
// when not logged. Old entries may have none, if they only counted shots
// taken, which Hoops no longer tracks.
type ShotLog struct {
	ID         int64
	PlayerID   int64
	PlayerName string
	TakenAt    time.Time
	Makes      *int
	Pushups    *int
	// WallSitSeconds is time spent in wall sits. Its column is still called
	// dribble_seconds, the name it was first added under.
	WallSitSeconds *int
	WorkoutSeconds *int // how long the whole workout took
	Note           string
}

const shotColumns = `l.id, l.player_id, p.name AS player_name, l.taken_at, l.makes, l.pushups, l.dribble_seconds AS wall_sit_seconds, l.workout_seconds, l.note`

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

func (s *Store) Shot(ctx context.Context, userID, id int64) (ShotLog, error) {
	return one[ShotLog](ctx, s, `
		SELECT `+shotColumns+` FROM shot_logs l JOIN players p ON p.id = l.player_id
		WHERE l.id = $1 AND p.user_id = $2`, id, userID)
}

func (s *Store) CreateShot(ctx context.Context, userID int64, l ShotLog) error {
	return s.change(ctx, `
		INSERT INTO shot_logs (player_id, taken_at, makes, pushups, dribble_seconds, workout_seconds, note)
		SELECT p.id, $3, $4, $5, $6, $7, $8 FROM players p WHERE p.id = $1 AND p.user_id = $2`,
		l.PlayerID, userID, l.TakenAt, l.Makes, l.Pushups, l.WallSitSeconds, l.WorkoutSeconds, l.Note)
}

// UpdateShot can also move the entry to another of the user's players.
func (s *Store) UpdateShot(ctx context.Context, userID int64, l ShotLog) error {
	return s.change(ctx, `
		UPDATE shot_logs l SET player_id = target.id, taken_at = $4, makes = $5,
			pushups = $6, dribble_seconds = $7, workout_seconds = $8, note = $9, updated_at = now()
		FROM players owner, players target
		WHERE l.id = $1 AND owner.id = l.player_id AND owner.user_id = $2 AND target.id = $3 AND target.user_id = $2`,
		l.ID, userID, l.PlayerID, l.TakenAt, l.Makes, l.Pushups, l.WallSitSeconds, l.WorkoutSeconds, l.Note)
}

func (s *Store) DeleteShot(ctx context.Context, userID, id int64) error {
	return s.change(ctx, `
		DELETE FROM shot_logs l USING players p WHERE l.id = $1 AND p.id = l.player_id AND p.user_id = $2`, id, userID)
}
