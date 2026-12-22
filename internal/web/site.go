package web

import (
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const (
	contactThanks = "Message sent. Thanks for reaching out!"
	// inboxLimit is how many messages staff see at once. Deleting the ones
	// that are dealt with brings up older ones.
	inboxLimit = 100
)

func (s *Server) about(w http.ResponseWriter, r *http.Request) {
	s.page(w, r, http.StatusOK, views.Page{Title: "About"}, views.About())
}

func (s *Server) privacy(w http.ResponseWriter, r *http.Request) {
	s.page(w, r, http.StatusOK, views.Page{Title: "Privacy policy"}, views.Privacy())
}

func (s *Server) contactForm(w http.ResponseWriter, r *http.Request) {
	s.contactPage(w, r, http.StatusOK, views.ContactForm{})
}

func (s *Server) contactPage(w http.ResponseWriter, r *http.Request, status int, f views.ContactForm) {
	s.page(w, r, status, views.Page{Title: "Contact us"}, views.Contact(f))
}

func (s *Server) contact(w http.ResponseWriter, r *http.Request) {
	// People never see this field, so only bots fill it in. They get the
	// usual answer and nothing is saved.
	if r.PostFormValue("website") != "" {
		redirect(w, r, "/contact", views.Flash{Notice: contactThanks})
		return
	}
	f := views.ContactForm{
		Name:    strings.TrimSpace(r.PostFormValue("name")),
		Email:   strings.TrimSpace(r.PostFormValue("email")),
		Message: strings.TrimSpace(r.PostFormValue("message")),
		Errors:  views.Errors{},
	}
	if n := utf8.RuneCountInString(f.Name); n < 1 || n > 60 || !validText(f.Name) {
		f.Errors["name"] = "Enter your name, in at most 60 characters."
	}
	if addr, err := mail.ParseAddress(f.Email); err != nil || addr.Address != f.Email || len(f.Email) > 254 || !validText(f.Email) {
		f.Errors["email"] = "Enter an email address we can reply to."
	}
	if n := utf8.RuneCountInString(f.Message); n < 1 || n > views.MessageMax || !validText(f.Message) {
		f.Errors["message"] = "Write a message of at most 5,000 characters."
	}
	if len(f.Errors) > 0 {
		s.contactPage(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	if err := s.db.CreateContactMessage(r.Context(), store.ContactMessage{Name: f.Name, Email: f.Email, Message: f.Message}); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/contact", views.Flash{Notice: contactThanks})
}

// requireStaff hides staff pages from everyone else.
func (s *Server) requireStaff(h userHandler) userHandler {
	return func(w http.ResponseWriter, r *http.Request, u *store.User) {
		if !u.Staff {
			s.notFound(w, r)
			return
		}
		h(w, r, u)
	}
}

func (s *Server) inbox(w http.ResponseWriter, r *http.Request, u *store.User) {
	messages, err := s.db.ContactMessages(r.Context(), inboxLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.page(w, r, http.StatusOK, views.Page{Title: "Messages", Nav: "account"}, views.Inbox(messages, u.Location()))
}

func (s *Server) deleteMessage(w http.ResponseWriter, r *http.Request, _ *store.User) {
	id, err := pathID(r)
	if err == nil {
		err = s.db.DeleteContactMessage(r.Context(), id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/messages", views.Flash{Notice: "Message deleted."})
}
