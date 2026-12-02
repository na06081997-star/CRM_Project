// Package service orchestrates use cases: it validates input, applies the
// domain rules, persists through the store and emits realtime events.
package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/na06081997-star/CRM_Project/backend/internal/auth"
	"github.com/na06081997-star/CRM_Project/backend/internal/config"
	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/mailer"
	"github.com/na06081997-star/CRM_Project/backend/internal/notify"
	"github.com/na06081997-star/CRM_Project/backend/internal/opensign"
	"github.com/na06081997-star/CRM_Project/backend/internal/realtime"
	"github.com/na06081997-star/CRM_Project/backend/internal/storage"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

type Publisher interface {
	Publish(ctx context.Context, ev realtime.Event)
}

type Notifier interface {
	Send(ctx context.Context, m notify.Message) error
}

type Service struct {
	cfg    *config.Config
	store  *store.Store
	events Publisher
	notify Notifier
	files  storage.Store
	loc    *time.Location
	now    func() time.Time

	mail     mailer.Sender // nil: e-mail not configured (demo instances)
	sessions *auth.Local
	bg       sync.WaitGroup // background work (password-reset e-mails)

	sign     *opensign.Client // nil or disabled: built-in signature only
	signSync sync.Mutex       // one OpenSign status sync at a time

	signage signageCache
	prefs   prefsCache
}

func New(cfg *config.Config, st *store.Store, events Publisher, n Notifier, files storage.Store) *Service {
	if cfg.Auth == (config.AuthPolicy{}) {
		cfg.Auth = config.DefaultAuthPolicy()
	}
	return &Service{cfg: cfg, store: st, events: events, notify: n, files: files, loc: cfg.Location, now: time.Now,
		sessions: auth.NewLocal(cfg.JWTSecret, cfg.Auth.SessionTTL)}
}

// SetMailer enables the e-mails of the login flows (invitations, codes, resets).
func (s *Service) SetMailer(m mailer.Sender) { s.mail = m }

// SetOpenSign sends digital contracts through OpenSign when it is reachable.
func (s *Service) SetOpenSign(c *opensign.Client) { s.sign = c }

// Sessions issues and verifies session tokens.
func (s *Service) Sessions() *auth.Local { return s.sessions }

// WaitBackground blocks until background e-mails are sent (tests, shutdown).
func (s *Service) WaitBackground() { s.bg.Wait() }

func (s *Service) Store() *store.Store { return s.store }

// Actor is the authenticated caller of a use case.
type Actor struct {
	User domain.User
}

func (a Actor) ID() *uuid.UUID { id := a.User.ID; return &id }

func (a Actor) Can(act domain.Action) bool { return a.User.IsActive && domain.Can(a.User.Role, act) }

func (a Actor) Require(act domain.Action) error {
	if !a.Can(act) {
		return domain.ErrForbidden
	}
	return nil
}

// Event type names shared with the frontend.
const (
	EvBookingChanged = "booking.changed"
	EvRequestChanged = "request.changed"
	EvPaymentChanged = "payment.changed"
	EvTaskChanged    = "task.changed"
	EvSignageChanged = "signage.changed"
	EvNotification   = "notification"
	EvUserChanged    = "user.changed"
)

func (s *Service) emit(ctx context.Context, typ string, data any, topics ...string) {
	if typ == EvSignageChanged {
		s.signage.clear()
	}
	if s.events == nil {
		return
	}
	s.events.Publish(ctx, realtime.Event{Type: typ, Data: data, Topics: topics})
}

func (s *Service) audit(ctx context.Context, actor Actor, entity string, id uuid.UUID, action string, data any) {
	if err := s.store.Audit(ctx, actor.ID(), entity, &id, action, data); err != nil {
		slog.Error("audit write failed", "entity", entity, "action", action, "err", err)
	}
}

// startOfDay returns local midnight of t.
func (s *Service) startOfDay(t time.Time) time.Time {
	l := t.In(s.loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, s.loc)
}

// notifyUser sends a message to a user asynchronously and pushes it live.
func (s *Service) notifyUser(u domain.User, subject, body string) {
	s.notifyTo(notify.Recipient{UserID: &u.ID, Name: u.FullName, Email: u.Email}, subject, body)
}

// notifyIf sends a switchable notification to a user.
func (s *Service) notifyIf(ctx context.Context, key string, u domain.User, subject, body string) {
	if s.notifyOn(ctx, key) {
		s.notifyUser(u, subject, body)
	}
}

// notifyTo sends to any recipient; only account holders get the live push.
func (s *Service) notifyTo(r notify.Recipient, subject, body string) {
	s.notifyAction(r, subject, body, nil)
}

// notifyAction is notifyTo with a main button in the e-mail.
func (s *Service) notifyAction(r notify.Recipient, subject, body string, action *mailer.Action) {
	s.send(notify.Message{To: r, Subject: subject, Body: body, Action: action})
}

// Link points a notification at a screen of the CRM: the e-mail gets a button
// to it and the bell opens it.
type Link struct {
	Label string // e-mail button
	Path  string // in-app path, "/admin/bookings?tab=…"
}

// notifyLink is notifyTo pointing at a screen of the CRM.
func (s *Service) notifyLink(r notify.Recipient, subject, body string, l Link) {
	m := notify.Message{To: r, Subject: subject, Body: body, Link: l.Path}
	if l.Path != "" && s.cfg.PublicURL != "" {
		m.Action = &mailer.Action{Label: l.Label, URL: s.cfg.PublicURL + l.Path}
	}
	s.send(m)
}

// send delivers m in the background and pushes it live to account holders.
func (s *Service) send(m notify.Message) {
	r := m.To
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.notify.Send(ctx, m); err != nil {
			slog.Warn("notification failed", "to", r.UserID, "err", err)
		}
		if r.UserID != nil {
			s.emit(ctx, EvNotification, map[string]string{"subject": m.Subject, "body": m.Body, "link": m.Link}, realtime.UserTopic(r.UserID.String()))
		}
	}()
}
