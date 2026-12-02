package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/mailer"
	"github.com/na06081997-star/CRM_Project/backend/internal/notify"
)

// bookers resolves who booked each booking: the customer's account, else the
// customer's e-mail, else the coordinator running it. Two queries in all.
func (s *Service) bookers(ctx context.Context, bs []domain.Booking) map[uuid.UUID]notify.Recipient {
	var custIDs, userIDs []uuid.UUID
	for _, b := range bs {
		if b.CustomerID != nil {
			custIDs = append(custIDs, *b.CustomerID)
		} else if b.CoordinatorID != nil {
			userIDs = append(userIDs, *b.CoordinatorID)
		}
	}
	customers := map[uuid.UUID]domain.Customer{}
	if len(custIDs) > 0 {
		var err error
		if customers, err = s.store.CustomersByIDs(ctx, custIDs); err != nil {
			slog.Error("notify: bookers", "err", err)
			return nil
		}
		for _, c := range customers {
			if c.UserID != nil {
				userIDs = append(userIDs, *c.UserID)
			}
		}
	}
	users := map[uuid.UUID]domain.User{}
	if len(userIDs) > 0 {
		var err error
		if users, err = s.store.UsersByIDs(ctx, userIDs); err != nil {
			slog.Error("notify: bookers", "err", err)
			return nil
		}
	}
	account := func(id uuid.UUID) (notify.Recipient, bool) {
		u, ok := users[id]
		if !ok || !u.IsActive {
			return notify.Recipient{}, false
		}
		return notify.Recipient{UserID: &u.ID, Name: u.FullName, Email: u.Email}, true
	}
	out := make(map[uuid.UUID]notify.Recipient, len(bs))
	for _, b := range bs {
		switch {
		case b.CustomerID != nil:
			c, ok := customers[*b.CustomerID]
			if !ok {
				continue
			}
			if c.UserID != nil {
				if r, ok := account(*c.UserID); ok {
					out[b.ID] = r
					continue
				}
			}
			if c.Email != nil && strings.TrimSpace(*c.Email) != "" {
				name := c.Name
				if c.ContactName != nil && *c.ContactName != "" {
					name = *c.ContactName
				}
				out[b.ID] = notify.Recipient{Name: name, Email: strings.TrimSpace(*c.Email)}
			}
		case b.CoordinatorID != nil:
			if r, ok := account(*b.CoordinatorID); ok {
				out[b.ID] = r
			}
		}
	}
	return out
}

// notifyBooker tells the booker of bs (one booking or one series) about it.
func (s *Service) notifyBooker(ctx context.Context, key string, bs []domain.Booking, subject string, body func(name string) string) {
	if len(bs) == 0 || !s.notifyOn(ctx, key) {
		return
	}
	if r, ok := s.bookers(ctx, bs[:1])[bs[0].ID]; ok {
		s.notifyTo(r, subject, body(r.Name))
	}
}

func (s *Service) bookingWhen(b domain.Booking) string {
	return fmt.Sprintf("%s, %s–%s", b.StartsAt.In(s.loc).Format("02/01/2006"),
		b.StartsAt.In(s.loc).Format("15:04"), b.EndsAt.In(s.loc).Format("15:04"))
}

func (s *Service) bookingDetails(b domain.Booking) string {
	return fmt.Sprintf("%s\nמקום: %s\nמועד: %s", b.Title, b.RoomName, s.bookingWhen(b))
}

func (s *Service) notifyBookingCreated(ctx context.Context, created []domain.Booking) {
	if len(created) == 0 || !created[0].Status.Blocks() {
		return
	}
	b := created[0]
	s.notifyBooker(ctx, NBookingCreated, created, "הזמנה חדשה נקבעה – "+b.Title, func(name string) string {
		msg := fmt.Sprintf("שלום %s,\nנקבעה עבורך הזמנה:\n%s", name, s.bookingDetails(b))
		if len(created) > 1 {
			msg += fmt.Sprintf("\nסדרה של %d מפגשים שבועיים.", len(created))
		}
		if b.Price > 0 {
			msg += fmt.Sprintf("\nמחיר: ₪%.2f", b.Price)
		}
		return msg
	})
}

func (s *Service) notifyBookingUpdated(ctx context.Context, before, after domain.Booking) {
	switch {
	case before.Status.Blocks() && !after.Status.Blocks():
		s.notifyBookingsCancelled(ctx, []domain.Booking{after})
	case after.Status.Blocks() && (!before.StartsAt.Equal(after.StartsAt) || !before.EndsAt.Equal(after.EndsAt) || before.RoomID != after.RoomID):
		s.notifyBooker(ctx, NBookingChanged, []domain.Booking{after}, "ההזמנה עודכנה – "+after.Title, func(name string) string {
			return fmt.Sprintf("שלום %s,\nפרטי ההזמנה שלך השתנו:\n%s\n(קודם: %s, %s)", name, s.bookingDetails(after), before.RoomName, s.bookingWhen(before))
		})
	}
}

func (s *Service) notifyBookingsCancelled(ctx context.Context, bs []domain.Booking) {
	if len(bs) == 0 {
		return
	}
	b := bs[0]
	s.notifyBooker(ctx, NBookingCancelled, bs, "ההזמנה בוטלה – "+b.Title, func(name string) string {
		msg := fmt.Sprintf("שלום %s,\nההזמנה שלך בוטלה:\n%s", name, s.bookingDetails(b))
		if len(bs) > 1 {
			msg += fmt.Sprintf("\nבוטלו %d מפגשים בסדרה.", len(bs))
		}
		return msg + "\nלשאלות אפשר לפנות למשרד."
	})
}

func (s *Service) notifyPaymentReceived(ctx context.Context, b domain.Booking, p domain.Payment) {
	left := b.Balance() - p.Amount
	s.notifyBooker(ctx, NPaymentReceived, []domain.Booking{b}, "תשלום התקבל – "+b.Title, func(name string) string {
		msg := fmt.Sprintf("שלום %s,\nהתקבל תשלום של ₪%.2f עבור:\n%s", name, p.Amount, s.bookingDetails(b))
		if left > 0.001 {
			return msg + fmt.Sprintf("\nיתרה לתשלום: ₪%.2f", left)
		}
		return msg + "\nההזמנה שולמה במלואה. תודה!"
	})
}

// SendBookingReminders reminds bookers of their event a few days ahead
// (settings), with the balance still due. Each booking is reminded once.
func (s *Service) SendBookingReminders(ctx context.Context) {
	days := s.leadDays(ctx, NBookingReminder)
	if days == 0 {
		return
	}
	lead := time.Duration(days) * 24 * time.Hour
	now := s.now()
	list, err := s.store.BookingsToRemind(ctx, now, now.Add(lead), lead)
	if err != nil || len(list) == 0 {
		if err != nil {
			slog.Error("scheduler: booking reminders", "err", err)
		}
		return
	}
	to := s.bookers(ctx, list)
	ids := make([]uuid.UUID, 0, len(list))
	for _, b := range list {
		ids = append(ids, b.ID)
		r, ok := to[b.ID]
		if !ok {
			continue
		}
		msg := fmt.Sprintf("שלום %s,\nתזכורת להזמנה שלך:\n%s", r.Name, s.bookingDetails(b))
		if bal := b.Balance(); bal > 0.001 {
			msg += fmt.Sprintf("\nיתרה לתשלום: ₪%.2f – נא להסדיר את התשלום לפני האירוע.", bal)
		}
		s.notifyTo(r, "תזכורת: "+b.Title+" ב-"+b.StartsAt.In(s.loc).Format("02/01"), msg)
	}
	if err := s.store.MarkBookingsReminded(ctx, ids); err != nil {
		slog.Error("scheduler: mark bookings reminded", "err", err)
	}
}

// SendContractReminders reminds signers before their link expires and tells
// managers about contracts that expired unsigned.
func (s *Service) SendContractReminders(ctx context.Context) {
	now := s.now()
	if days := s.leadDays(ctx, NContractReminder); days > 0 {
		list, err := s.store.ContractsToRemind(ctx, now, now.Add(time.Duration(days)*24*time.Hour))
		if err != nil {
			slog.Error("scheduler: contract reminders", "err", err)
		}
		ids := make([]uuid.UUID, len(list))
		for i, c := range list {
			ids[i] = c.ID
			uid := c.UserID
			s.notifyAction(notify.Recipient{UserID: &uid, Name: c.UserName, Email: c.UserEmail}, "תזכורת: חוזה ממתין לחתימה",
				fmt.Sprintf("שלום %s,\nהחוזה \"%s\" עדיין ממתין לחתימתך.\nהקישור בתוקף עד %s.",
					c.UserName, c.Title, c.ExpiresAt.In(s.loc).Format("02/01/2006")),
				&mailer.Action{Label: "קריאה וחתימה על ההסכם", URL: s.signURL(c.Token)})
		}
		if err := s.store.MarkContractsReminded(ctx, ids); err != nil {
			slog.Error("scheduler: mark contracts reminded", "err", err)
		}
	}
	expired, err := s.store.ContractsExpired(ctx, now)
	if err != nil {
		slog.Error("scheduler: expired contracts", "err", err)
		return
	}
	ids := make([]uuid.UUID, len(expired))
	for i, c := range expired {
		ids[i] = c.ID
		s.notifyManagers(ctx, NContractExpired, "חוזה פג תוקף",
			fmt.Sprintf("%s לא חתם/ה על \"%s\" עד %s.\nאפשר לשלוח את החוזה מחדש ממסך הרכזים.", c.UserName, c.Title, c.ExpiresAt.In(s.loc).Format("02/01/2006")))
	}
	if err := s.store.MarkContractsExpiryNotified(ctx, ids); err != nil {
		slog.Error("scheduler: mark contracts expired", "err", err)
	}
}

const digestStateKey = "notifications.requests_digest"

// SendRequestsDigest e-mails managers, once a day from 08:00, the requests
// still waiting after 24 hours.
func (s *Service) SendRequestsDigest(ctx context.Context) {
	if !s.notifyOn(ctx, NRequestsDigest) {
		return
	}
	now := s.now().In(s.loc)
	if now.Hour() < 8 {
		return
	}
	today := now.Format("2006-01-02")
	if last, _, err := s.store.State(ctx, digestStateKey); err != nil || last == today {
		return
	}
	if err := s.store.SetState(ctx, digestStateKey, today); err != nil {
		slog.Error("scheduler: requests digest", "err", err)
		return
	}
	list, total, err := s.store.RequestsWaitingSince(ctx, now.Add(-24*time.Hour), 10)
	if err != nil || total == 0 {
		if err != nil {
			slog.Error("scheduler: requests digest", "err", err)
		}
		return
	}
	lines := make([]string, len(list))
	for i, r := range list {
		lines[i] = fmt.Sprintf("• %s – %s (%s)", r.Title, r.RoomName, r.StartsAt.In(s.loc).Format("02/01 15:04"))
	}
	body := fmt.Sprintf("%d בקשות ממתינות לטיפול יותר מ-24 שעות:\n%s", total, strings.Join(lines, "\n"))
	if total > len(list) {
		body += fmt.Sprintf("\nועוד %d בקשות.", total-len(list))
	}
	s.notifyManagersLink(ctx, NRequestsDigest, fmt.Sprintf("בקשות ממתינות לטיפול (%d)", total), body+"\nלטיפול: מסך הזמנות ובקשות.",
		Link{Label: "למסך הזמנות ובקשות", Path: "/admin/bookings"})
}
