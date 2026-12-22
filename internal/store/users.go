package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type User struct {
	ID             int64
	Username       string
	PasswordDigest string
	TimeZone       string
	AvatarVersion  string // empty without an avatar
	Staff          bool   // may read contact messages
	Requests       int    // follow requests waiting for an answer
}

// Location is the user's time zone, or UTC if this build does not know it.
func (u *User) Location() *time.Location { return location(u.TimeZone) }

func location(zone string) *time.Location {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}
	return loc
}

const userColumns = `u.id, u.username, u.password_digest, u.time_zone, u.avatar_version, u.staff,
	(SELECT count(*) FROM follows f JOIN players p ON p.id = f.player_id WHERE p.user_id = u.id AND f.approved_at IS NULL) AS requests`

func (s *Store) CreateUser(ctx context.Context, username, digest, timeZone string) (User, error) {
	u, err := one[User](ctx, s, `
		INSERT INTO users AS u (username, password_digest, time_zone)
		VALUES ($1, $2, $3) RETURNING `+userColumns, username, digest, timeZone)
	return u, usernameErr(err)
}

func (s *Store) UserByUsername(ctx context.Context, username string) (User, error) {
	return one[User](ctx, s, `SELECT `+userColumns+` FROM users u WHERE lower(u.username) = lower($1)`, username)
}

func (s *Store) UpdateProfile(ctx context.Context, userID int64, username, timeZone string) error {
	return usernameErr(s.change(ctx, `UPDATE users SET username = $2, time_zone = $3 WHERE id = $1`, userID, username, timeZone))
}

// UpdatePassword also signs the user out everywhere but the session with
// keepToken.
func (s *Store) UpdatePassword(ctx context.Context, userID int64, digest string, keepToken []byte) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET password_digest = $2 WHERE id = $1`, userID, digest); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`, userID, keepToken)
		return err
	})
}

// DeleteUser removes the account with its sessions, players, and shots.
func (s *Store) DeleteUser(ctx context.Context, userID int64) error {
	return s.change(ctx, `DELETE FROM users WHERE id = $1`, userID)
}

// SetAvatar saves the image; nil removes it.
func (s *Store) SetAvatar(ctx context.Context, userID int64, image []byte, version string) error {
	return s.change(ctx, `UPDATE users SET avatar = $2, avatar_version = $3 WHERE id = $1`, userID, image, version)
}

func (s *Store) Avatar(ctx context.Context, userID int64) ([]byte, error) {
	row, err := one[struct{ Avatar []byte }](ctx, s, `SELECT avatar FROM users WHERE id = $1 AND avatar IS NOT NULL`, userID)
	return row.Avatar, err
}

func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND expires_at < now()`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expiresAt)
		return err
	})
}

func (s *Store) UserBySession(ctx context.Context, tokenHash []byte) (User, error) {
	return one[User](ctx, s, `
		SELECT `+userColumns+` FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash)
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}
