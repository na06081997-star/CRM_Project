//go:build integration

package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/mailer"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

// outbox returns what was sent since the last call, once background
// notifications are done.
func outbox(svc *Service) []sentMsg {
	svc.WaitBackground()
	rec := svc.notify.(*recNotifier)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	out := make([]sentMsg, len(rec.sent))
	for i, m := range rec.sent {
		out[i] = sentMsg{To: m.To.Email, Subject: m.Subject, Body: m.Body, Action: m.Action, Link: m.Link}
	}
	rec.sent = nil
	return out
}

type sentMsg struct {
	To, Subject, Body, Link string
	Action                  *mailer.Action
}

func sentTo(msgs []sentMsg, email, subject string) []sentMsg {
	var out []sentMsg
	for _, m := range msgs {
		if m.To == email && strings.Contains(m.Subject, subject) {
			out = append(out, m)
		}
	}
	return out
}

func customerNamed(t *testing.T, st *store.Store, name string) domain.Customer {
	t.Helper()
	list, err := st.ListCustomers(context.Background(), name)
	if err != nil || len(list) == 0 {
		t.Fatalf("customer %s: %v", name, err)
	}
	return list[0]
}

func disable(t *testing.T, svc *Service, owner Actor, key string) {
	t.Helper()
	if _, err := svc.SaveNotificationSettings(context.Background(), owner, []NotificationSettingInput{{Key: key, Enabled: false}}); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationSettingsCatalogAndSave(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	owner := actor(t, st, "matanya@matnas.local")

	list, err := svc.NotificationSettings(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]NotificationSetting{}
	for _, n := range list {
		byKey[n.Key] = n
	}
	for _, k := range []string{NRequestNew, NCancelRequested, NBookingCreated, NBookingChanged, NBookingCancelled,
		NBookingReminder, NPaymentReceived, NContractReminder, NContractExpired, NRequestsDigest,
		NRequestReviewed, NCancelResolved, NTaskReminder, NIssueNew} {
		n, ok := byKey[k]
		if !ok || !n.Enabled || n.Label == "" || n.Group == "" || n.Audience == "" {
			t.Fatalf("%s missing or not enabled by default: %+v", k, n)
		}
	}
	if byKey[NBookingReminder].LeadDays == nil || *byKey[NBookingReminder].LeadDays != 2 {
		t.Fatalf("booking reminder lead: %+v", byKey[NBookingReminder])
	}
	if byKey[NPaymentReceived].LeadDays != nil {
		t.Fatal("only reminders take a lead time")
	}

	if _, err := svc.NotificationSettings(ctx, actor(t, st, "shiri@matnas.local")); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("admin without settings permission: %v", err)
	}

	three := 3
	if _, err := svc.SaveNotificationSettings(ctx, owner, []NotificationSettingInput{
		{Key: NBookingCreated, Enabled: false},
		{Key: NBookingReminder, Enabled: true, LeadDays: &three},
	}); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.NotificationSettings(ctx, owner)
	for _, n := range list {
		if n.Key == NBookingCreated && n.Enabled {
			t.Fatal("booking.created should be off")
		}
		if n.Key == NBookingReminder && *n.LeadDays != 3 {
			t.Fatalf("lead not saved: %+v", n)
		}
	}

	var v *domain.ValidationError
	if _, err := svc.SaveNotificationSettings(ctx, owner, []NotificationSettingInput{{Key: "nope", Enabled: true}}); !errors.As(err, &v) {
		t.Fatalf("unknown key: %v", err)
	}
	forty := 40
	if _, err := svc.SaveNotificationSettings(ctx, owner, []NotificationSettingInput{{Key: NBookingReminder, Enabled: true, LeadDays: &forty}}); !errors.As(err, &v) {
		t.Fatalf("lead out of range: %v", err)
	}
}

func TestManagersHearOfNewRequestsAndCancellationRequests(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	owner := actor(t, st, "matanya@matnas.local")
	admin := actor(t, st, "shiri@matnas.local")
	dana := actor(t, st, "dana@example.com")
	room := hall(t, st)
	outbox(svc)

	start := localAt(svc, 104, 11)
	req, err := svc.SubmitRequest(ctx, dana, RequestInput{RoomID: room.ID, Title: "יום הולדת", StartsAt: start,
		EndsAt: start.Add(2 * time.Hour), Attendees: 20, Phone: "050-7777777", Route: "rental"})
	if err != nil {
		t.Fatal(err)
	}
	sent := outbox(svc)
	for _, m := range []string{"matanya@matnas.local", "shiri@matnas.local"} {
		if got := sentTo(sent, m, "בקשה חדשה"); len(got) != 1 || !strings.Contains(got[0].Body, "יום הולדת") {
			t.Fatalf("%s should hear of the new request: %+v", m, sent)
		}
	}

	res, err := svc.ReviewRequest(ctx, admin, req.ID, ReviewDecision{Approve: true})
	if err != nil {
		t.Fatal(err)
	}
	outbox(svc)
	if err := svc.RequestCancellation(ctx, dana, *res.BookingID, "שינוי תוכניות"); err != nil {
		t.Fatal(err)
	}
	sent = outbox(svc)
	if got := sentTo(sent, "shiri@matnas.local", "בקשת ביטול"); len(got) != 1 || !strings.Contains(got[0].Body, "שינוי תוכניות") {
		t.Fatalf("managers should hear of the cancellation request: %+v", sent)
	}

	disable(t, svc, owner, NRequestNew)
	start2 := start.AddDate(0, 0, 1)
	if _, err := svc.SubmitRequest(ctx, dana, RequestInput{RoomID: room.ID, Title: "שני", StartsAt: start2,
		EndsAt: start2.Add(time.Hour), Phone: "050-7777777", Route: "rental"}); err != nil {
		t.Fatal(err)
	}
	if got := sentTo(outbox(svc), "shiri@matnas.local", "בקשה חדשה"); len(got) != 0 {
		t.Fatalf("disabled: %+v", got)
	}
}

func TestBookerHearsOfManagerChanges(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	owner := actor(t, st, "matanya@matnas.local")
	admin := actor(t, st, "shiri@matnas.local")
	golan := customerNamed(t, st, "משפחת גולן")
	room := hall(t, st)
	outbox(svc)

	start := localAt(svc, 105, 11)
	price := 500.0
	res, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "בר מצווה", Type: domain.BookingRental,
		Status: domain.StatusConfirmed, StartsAt: start, EndsAt: start.Add(3 * time.Hour), CustomerID: &golan.ID, Price: &price})
	if err != nil {
		t.Fatal(err)
	}
	b := res.Created[0]
	got := sentTo(outbox(svc), "ronit.golan@example.com", "הזמנה חדשה")
	if len(got) != 1 || !strings.Contains(got[0].Body, "בר מצווה") || !strings.Contains(got[0].Body, "500") {
		t.Fatalf("customer should get the booking confirmation: %+v", got)
	}

	if _, err := svc.MoveBooking(ctx, admin, b.ID, room.ID, start.Add(time.Hour), start.Add(4*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := sentTo(outbox(svc), "ronit.golan@example.com", "עודכנה"); len(got) != 1 {
		t.Fatalf("customer should hear the booking moved")
	}

	if _, err := svc.RecordPayment(ctx, admin, PaymentInput{BookingID: b.ID, Amount: 200, Method: domain.PayCash}); err != nil {
		t.Fatal(err)
	}
	got = sentTo(outbox(svc), "ronit.golan@example.com", "תשלום התקבל")
	if len(got) != 1 || !strings.Contains(got[0].Body, "200") || !strings.Contains(got[0].Body, "300") {
		t.Fatalf("payment receipt with the remaining balance: %+v", got)
	}

	if err := svc.CancelBooking(ctx, admin, b.ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := sentTo(outbox(svc), "ronit.golan@example.com", "בוטלה"); len(got) != 1 {
		t.Fatal("customer should hear the booking was cancelled")
	}

	disable(t, svc, owner, NBookingCreated)
	if _, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "שקט", Type: domain.BookingRental,
		Status: domain.StatusConfirmed, StartsAt: start.AddDate(0, 0, 2), EndsAt: start.AddDate(0, 0, 2).Add(time.Hour), CustomerID: &golan.ID}); err != nil {
		t.Fatal(err)
	}
	if got := sentTo(outbox(svc), "ronit.golan@example.com", "הזמנה חדשה"); len(got) != 0 {
		t.Fatalf("disabled: %+v", got)
	}
}

func TestBookingReminderMentionsBalanceOnce(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	golan := customerNamed(t, st, "משפחת גולן")
	room := hall(t, st)
	start := localAt(svc, 106, 11)
	price := 800.0
	if _, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "חתונה", Type: domain.BookingRental,
		Status: domain.StatusConfirmed, StartsAt: start, EndsAt: start.Add(2 * time.Hour), CustomerID: &golan.ID, Price: &price}); err != nil {
		t.Fatal(err)
	}
	outbox(svc)

	svc.now = func() time.Time { return start.AddDate(0, 0, -5) }
	svc.SendBookingReminders(ctx)
	if got := sentTo(outbox(svc), "ronit.golan@example.com", "תזכורת"); len(got) != 0 {
		t.Fatal("too early")
	}

	svc.now = func() time.Time { return start.AddDate(0, 0, -1) }
	svc.SendBookingReminders(ctx)
	got := sentTo(outbox(svc), "ronit.golan@example.com", "תזכורת")
	if len(got) != 1 || !strings.Contains(got[0].Body, "חתונה") || !strings.Contains(got[0].Body, "800") {
		t.Fatalf("reminder with the balance due: %+v", got)
	}
	svc.SendBookingReminders(ctx)
	if got := sentTo(outbox(svc), "ronit.golan@example.com", "תזכורת"); len(got) != 0 {
		t.Fatal("a reminder is sent once")
	}
}

func TestContractReminderAndExpiry(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	owner := actor(t, st, "matanya@matnas.local")
	if _, err := svc.CreateCoordinator(ctx, owner, CoordinatorInput{FullName: "רכזת חדשה", Email: "new.coord@example.org",
		Contract: "digital", Title: "חוזה", Body: "תנאים"}); err != nil {
		t.Fatal(err)
	}
	if got := sentTo(outbox(svc), "new.coord@example.org", "חוזה לחתימה"); len(got) != 1 || got[0].Action == nil ||
		!strings.Contains(got[0].Action.URL, "/sign/") || strings.Contains(got[0].Body, "/sign/") {
		t.Fatalf("the contract e-mail carries the link as its button: %+v", got)
	}
	sent := time.Now()

	svc.now = func() time.Time { return sent.Add(ContractLinkTTL - 36*time.Hour) }
	svc.SendContractReminders(ctx)
	got := sentTo(outbox(svc), "new.coord@example.org", "תזכורת")
	if len(got) != 1 || got[0].Action == nil || !strings.Contains(got[0].Action.URL, "/sign/") {
		t.Fatalf("signer reminder with the link: %+v", got)
	}
	svc.SendContractReminders(ctx)
	if got := sentTo(outbox(svc), "new.coord@example.org", "תזכורת"); len(got) != 0 {
		t.Fatal("reminded once")
	}

	svc.now = func() time.Time { return sent.Add(ContractLinkTTL + time.Hour) }
	svc.SendContractReminders(ctx)
	msgs := outbox(svc)
	if got := sentTo(msgs, "shiri@matnas.local", "פג תוקף"); len(got) != 1 || !strings.Contains(got[0].Body, "רכזת חדשה") {
		t.Fatalf("managers hear of the expired contract: %+v", msgs)
	}
	svc.SendContractReminders(ctx)
	if got := sentTo(outbox(svc), "shiri@matnas.local", "פג תוקף"); len(got) != 0 {
		t.Fatal("expiry notified once")
	}
}

func TestDailyDigestOfWaitingRequests(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	dana := actor(t, st, "dana@example.com")
	room := hall(t, st)
	start := localAt(svc, 107, 11)
	if _, err := svc.SubmitRequest(ctx, dana, RequestInput{RoomID: room.ID, Title: "ממתינה", StartsAt: start,
		EndsAt: start.Add(time.Hour), Phone: "050-7777777", Route: "rental"}); err != nil {
		t.Fatal(err)
	}
	outbox(svc)

	tomorrow := time.Now().In(svc.loc).AddDate(0, 0, 2)
	morning := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 9, 0, 0, 0, svc.loc)
	svc.now = func() time.Time { return morning.Add(-3 * time.Hour) }
	svc.SendRequestsDigest(ctx)
	if got := sentTo(outbox(svc), "shiri@matnas.local", "ממתינות"); len(got) != 0 {
		t.Fatal("the digest leaves at 08:00")
	}
	svc.now = func() time.Time { return morning }
	svc.SendRequestsDigest(ctx)
	got := sentTo(outbox(svc), "shiri@matnas.local", "ממתינות")
	if len(got) != 1 || !strings.Contains(got[0].Body, "ממתינה") {
		t.Fatalf("digest lists the waiting request: %+v", got)
	}
	svc.SendRequestsDigest(ctx)
	if got := sentTo(outbox(svc), "shiri@matnas.local", "ממתינות"); len(got) != 0 {
		t.Fatal("one digest per day")
	}
}

// The e-mail button and the bell lead straight to the request to handle.
func TestManagerNotificationsLinkToTheRequest(t *testing.T) {
	svc, st := setup(t)
	svc.cfg.PublicURL = "https://crm.kehila-test.co.il"
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	dana := actor(t, st, "dana@example.com")
	room := hall(t, st)
	outbox(svc)

	start := localAt(svc, 104, 11)
	req, err := svc.SubmitRequest(ctx, dana, RequestInput{RoomID: room.ID, Title: "יום הולדת", StartsAt: start,
		EndsAt: start.Add(2 * time.Hour), Attendees: 20, Phone: "050-7777777", Route: "rental"})
	if err != nil {
		t.Fatal(err)
	}
	wantReq := "/admin/bookings?tab=requests&request=" + req.ID.String()
	got := sentTo(outbox(svc), "shiri@matnas.local", "בקשה חדשה")
	if len(got) != 1 || got[0].Link != wantReq || got[0].Action == nil || got[0].Action.URL != svc.cfg.PublicURL+wantReq {
		t.Fatalf("new request should link to %s: %+v", wantReq, got)
	}

	res, err := svc.ReviewRequest(ctx, admin, req.ID, ReviewDecision{Approve: true})
	if err != nil {
		t.Fatal(err)
	}
	outbox(svc)
	if err := svc.RequestCancellation(ctx, dana, *res.BookingID, "שינוי תוכניות"); err != nil {
		t.Fatal(err)
	}
	wantCancel := "/admin/bookings?tab=cancellations&booking=" + res.BookingID.String()
	got = sentTo(outbox(svc), "shiri@matnas.local", "בקשת ביטול")
	if len(got) != 1 || got[0].Link != wantCancel || got[0].Action == nil || got[0].Action.URL != svc.cfg.PublicURL+wantCancel {
		t.Fatalf("cancellation request should link to %s: %+v", wantCancel, got)
	}

	// The bell reads the link back from the store.
	n, err := st.CreateNotification(ctx, domain.Notification{UserID: &admin.User.ID, Channel: "email", Recipient: "x", Body: "b", Status: "sent", Link: wantCancel})
	if err != nil || n.Link != wantCancel {
		t.Fatalf("link not stored: %+v %v", n, err)
	}
	list, err := st.ListNotifications(ctx, &admin.User.ID, 5)
	if err != nil || len(list) == 0 || list[0].Link != wantCancel {
		t.Fatalf("link not listed: %+v %v", list, err)
	}
}
