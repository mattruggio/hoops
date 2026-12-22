package store

import "context"

type Player struct {
	ID            int64
	Name          string
	Number        string   // jersey number, may be empty
	Teams         []string // names in the order entered
	Shared        bool     // listed on the leaderboard
	AvatarVersion string   // empty without a photo
}

func (s *Store) Players(ctx context.Context, userID int64) ([]Player, error) {
	return many[Player](ctx, s, `SELECT id, name, number, teams, shared, avatar_version FROM players WHERE user_id = $1 ORDER BY lower(name), id`, userID)
}

func (s *Store) CreatePlayer(ctx context.Context, userID int64, p Player) (int64, error) {
	row, err := one[struct{ ID int64 }](ctx, s, `
		INSERT INTO players (user_id, name, number, teams, shared) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		userID, p.Name, p.Number, p.Teams, p.Shared)
	return row.ID, err
}

func (s *Store) UpdatePlayer(ctx context.Context, userID int64, p Player) error {
	return s.change(ctx, `UPDATE players SET name = $3, number = $4, teams = $5, shared = $6 WHERE id = $1 AND user_id = $2`,
		p.ID, userID, p.Name, p.Number, p.Teams, p.Shared)
}

func (s *Store) DeletePlayer(ctx context.Context, userID, id int64) error {
	return s.change(ctx, `DELETE FROM players WHERE id = $1 AND user_id = $2`, id, userID)
}

// SetPlayerAvatar saves the photo; nil removes it.
func (s *Store) SetPlayerAvatar(ctx context.Context, userID, id int64, image []byte, version string) error {
	return s.change(ctx, `UPDATE players SET avatar = $3, avatar_version = $4 WHERE id = $1 AND user_id = $2`, id, userID, image, version)
}

// PlayerAvatar is a player's photo, if the viewer owns the player or the
// player is shared.
func (s *Store) PlayerAvatar(ctx context.Context, viewerID, id int64) ([]byte, error) {
	row, err := one[struct{ Avatar []byte }](ctx, s, `
		SELECT avatar FROM players WHERE id = $1 AND (user_id = $2 OR shared) AND avatar IS NOT NULL`, id, viewerID)
	return row.Avatar, err
}
