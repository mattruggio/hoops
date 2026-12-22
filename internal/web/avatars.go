package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	"github.com/mattruggio/hoops/internal/avatar"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

// uploadedPhoto reads and shrinks the form's photo. problem says what is
// wrong with it, in words for the person uploading.
func uploadedPhoto(r *http.Request) (image []byte, version, problem string, err error) {
	const tooBig = "That photo is too big. Use one under 15 MB."
	file, _, err := r.FormFile("avatar")
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return nil, "", tooBig, nil
	case err != nil:
		return nil, "", "Choose a photo first.", nil
	}
	defer r.MultipartForm.RemoveAll()
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, "", "", err
	}
	image, err = avatar.Process(data)
	switch {
	case errors.Is(err, avatar.ErrFormat):
		return nil, "", "Use a JPEG, PNG, or WebP image.", nil
	case errors.Is(err, avatar.ErrTooLarge):
		return nil, "", tooBig, nil
	case err != nil:
		return nil, "", "", err
	}
	sum := sha256.Sum256(image)
	return image, hex.EncodeToString(sum[:6]), "", nil
}

func (s *Server) updateAvatar(w http.ResponseWriter, r *http.Request, u *store.User) {
	image, version, problem, err := uploadedPhoto(r)
	if problem != "" {
		s.accountErrors(w, r, u, views.Errors{"avatar": problem})
		return
	}
	if err == nil {
		err = s.db.SetAvatar(r.Context(), u.ID, image, version)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/account", views.Flash{Notice: "Looking good. Photo saved."})
}

func (s *Server) deleteAvatar(w http.ResponseWriter, r *http.Request, u *store.User) {
	if err := s.db.SetAvatar(r.Context(), u.ID, nil, ""); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/account", views.Flash{Notice: "Photo removed."})
}

func (s *Server) updatePlayerAvatar(w http.ResponseWriter, r *http.Request, u *store.User) {
	_, player, err := s.playerFromPath(r, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	image, version, problem, err := uploadedPhoto(r)
	if problem != "" {
		s.playerPage(w, r, http.StatusUnprocessableEntity, *player, views.Errors{"avatar": problem})
		return
	}
	if err == nil {
		err = s.db.SetPlayerAvatar(r.Context(), u.ID, player.ID, image, version)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, views.PlayerPath(player.ID), views.Flash{Notice: "Looking good. Photo saved."})
}

func (s *Server) deletePlayerAvatar(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, err := pathID(r)
	if err == nil {
		err = s.db.SetPlayerAvatar(r.Context(), u.ID, id, nil, "")
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, views.PlayerPath(id), views.Flash{Notice: "Photo removed."})
}

// userAvatar serves only the user's own photo. No page shows it to others.
func (s *Server) userAvatar(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.serveAvatar(w, r, func(ctx context.Context, id int64) ([]byte, error) {
		if id != u.ID {
			return nil, store.ErrNotFound
		}
		return s.db.Avatar(ctx, id)
	})
}

func (s *Server) playerAvatar(w http.ResponseWriter, r *http.Request, _ *store.User) {
	s.serveAvatar(w, r, func(ctx context.Context, id int64) ([]byte, error) {
		return s.db.PlayerAvatar(ctx, id, r.URL.Query().Get("v"))
	})
}

// serveAvatar lets browsers keep photos for good: their URLs carry a version
// that changes with the photo.
func (s *Server) serveAvatar(w http.ResponseWriter, r *http.Request, find func(context.Context, int64) ([]byte, error)) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	image, err := find(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Write(image)
}
