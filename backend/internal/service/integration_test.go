//go:build integration

// Integration tests against a real PostgreSQL. They recreate the public
// schema of TEST_DATABASE_URL, so never point them at a real database.
//
//	TEST_DATABASE_URL=postgres://crm:crm@localhost:5432/crm_test?sslmode=disable go test -tags integration ./...
package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/na06081997-star/CRM_Project/backend/internal/config"
	"github.com/na06081997-star/CRM_Project/backend/internal/db"
	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/notify"
	"github.com/na06081997-star/CRM_Project/backend/internal/storage"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

type recNotifier struct {
	mu   sync.Mutex
	sent []notify.Message
}

func (r *recNotifier) Send(_ context.Context, m notify.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, m)
	return nil
}

func setup(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	svc, st, _ := setupCounted(t)
	return svc, st
}

// setupCounted also returns a counter of the SQL statements sent, to pin the
// number of round trips of a use case (no query per row in a loop).
func setupCounted(t *testing.T) (*Service, *store.Store, *queryCounter) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pcfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	counter := &queryCounter{}
	pcfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Asia/Jerusalem")
	cfg := &config.Config{Location: loc, ReminderLead: time.Hour}
	files, _ := storage.NewS3("", "", "", "", "")
	st := store.New(pool)
	svc := New(cfg, st, nil, &recNotifier{}, files)
	if err := svc.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	return svc, st, counter
}

func actor(t *testing.T, st *store.Store, email string) Actor {
	u, err := st.UserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return Actor{User: u}
}

func hall(t *testing.T, st *store.Store) domain.Room {
	rooms, err := st.ListRooms(context.Background(), store.RoomFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rooms {
		if r.Name == "לובי" {
			return r
		}
	}
	t.Fatal("hall not seeded")
	return domain.Room{}
}

func TestBookingConflictsAndSeries(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	room := hall(t, st)
	start := time.Now().AddDate(0, 2, 0).Truncate(time.Hour)

	res, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "סדרה", Type: domain.BookingRental,
		StartsAt: start, EndsAt: start.Add(2 * time.Hour), RepeatWeeks: 3})
	if err != nil || len(res.Created) != 3 {
		t.Fatalf("series: %v %+v", err, res)
	}
	if res.Created[0].SeriesID == nil || res.Created[0].Price == 0 {
		t.Fatalf("series id / auto price missing: %+v", res.Created[0])
	}

	// Overlap with the second occurrence.
	_, err = svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "x", Type: domain.BookingInternal,
		StartsAt: start.AddDate(0, 0, 7).Add(time.Hour), EndsAt: start.AddDate(0, 0, 7).Add(3 * time.Hour)})
	var ce *domain.ConflictError
	if !errors.As(err, &ce) || len(ce.Conflicts) != 1 {
		t.Fatalf("expected one conflict, got %v", err)
	}

	// Inside the 30 min buffer after the first one.
	_, err = svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "x", Type: domain.BookingInternal,
		StartsAt: start.Add(2*time.Hour + 10*time.Minute), EndsAt: start.Add(3 * time.Hour)})
	if !errors.As(err, &ce) || ce.Conflicts[0].Reason != domain.ConflictBuffer {
		t.Fatalf("expected buffer conflict, got %v", err)
	}

	// Cancelling the series frees the slot.
	if err := svc.CancelBooking(ctx, admin, res.Created[0].ID, "series"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "after cancel", Type: domain.BookingInternal,
		StartsAt: start.AddDate(0, 0, 7), EndsAt: start.AddDate(0, 0, 7).Add(time.Hour)}); err != nil {
		t.Fatalf("slot should be free after cancel: %v", err)
	}
}

// The database constraint must hold even when two writers race.
func TestConcurrentBookingsNeverOverlap(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	room := hall(t, st)
	start := time.Now().AddDate(0, 3, 0).Truncate(time.Hour)

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "race", Type: domain.BookingInternal,
				StartsAt: start, EndsAt: start.Add(time.Hour)})
			if err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("exactly one concurrent booking must succeed, got %d", ok)
	}
}

func TestRequestApprovalFlowAndPayments(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	user := actor(t, st, "dana@example.com")
	room := hall(t, st)
	// The demo seed books weeks -3..+6 around today: stay past it so the slot is free whatever the date.
	start := time.Now().AddDate(0, 3, 0)
	start = time.Date(start.Year(), start.Month(), start.Day(), 18, 0, 0, 0, svc.loc)
	// The demo data has weekly evening activities: take the first free evening.
	for {
		c, err := svc.CheckConflicts(ctx, room.ID, start, start.Add(3*time.Hour), uuid.Nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(c) == 0 {
			break
		}
		start = start.AddDate(0, 0, 1)
	}

	req, err := svc.SubmitRequest(ctx, user, RequestInput{RoomID: room.ID, Title: "אירוסין", StartsAt: start, EndsAt: start.Add(3 * time.Hour), Attendees: 50})
	if err != nil {
		t.Fatal(err)
	}
	if req.QuotedPrice != 3*room.HourlyRate {
		t.Errorf("quote = %v", req.QuotedPrice)
	}
	// A second request for the same slot is accepted (not yet booked)…
	other, err := svc.SubmitRequest(ctx, actor(t, st, "uri@example.com"), RequestInput{RoomID: room.ID, Title: "כפול", StartsAt: start, EndsAt: start.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	// Users cannot review.
	if _, err := svc.ReviewRequest(ctx, user, req.ID, ReviewDecision{Approve: true}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("user review must be forbidden, got %v", err)
	}
	price := 1200.0
	approved, err := svc.ReviewRequest(ctx, admin, req.ID, ReviewDecision{Approve: true, FinalPrice: &price})
	if err != nil || approved.Status != domain.RequestApproved || approved.BookingID == nil {
		t.Fatalf("approve: %v %+v", err, approved)
	}
	// …but cannot be approved once the slot is taken.
	if _, err := svc.ReviewRequest(ctx, admin, other.ID, ReviewDecision{Approve: true}); err == nil {
		t.Fatal("approving an overlapping request must fail")
	}

	b, _ := st.BookingByID(ctx, *approved.BookingID)
	if b.Price != 1200 || b.Status != domain.StatusConfirmed {
		t.Fatalf("booking %+v", b)
	}
	if _, err := svc.RecordPayment(ctx, admin, PaymentInput{BookingID: b.ID, Amount: 1500, Method: domain.PayCash}); err == nil {
		t.Fatal("overpayment must be rejected")
	}
	if _, err := svc.RecordPayment(ctx, admin, PaymentInput{BookingID: b.ID, Amount: 700, Method: domain.PayCheck}); err == nil {
		t.Fatal("check without number must be rejected")
	}
	if _, err := svc.RecordPayment(ctx, admin, PaymentInput{BookingID: b.ID, Amount: 700, Method: domain.PayCheck, Reference: "77"}); err != nil {
		t.Fatal(err)
	}
	b, _ = st.BookingByID(ctx, b.ID)
	if b.Balance() != 500 {
		t.Fatalf("balance = %v", b.Balance())
	}
	entries, _ := st.ListAudit(ctx, store.AuditFilter{Entity: "payment"})
	if len(entries) != 1 {
		t.Fatalf("payment must be audited, got %d entries", len(entries))
	}
}

func TestStaffTaskPermissions(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	avi := actor(t, st, "avi@matnas.local")
	samir := actor(t, st, "samir@matnas.local")
	tasks, err := svc.ListTasks(ctx, avi, store.TaskFilter{})
	if err != nil || len(tasks) == 0 {
		t.Fatalf("avi should see own tasks: %v", err)
	}
	for _, tk := range tasks {
		if tk.AssigneeID == nil || *tk.AssigneeID != avi.User.ID {
			t.Fatal("staff must only see their own tasks")
		}
	}
	if _, err := svc.UpdateTaskStatus(ctx, samir, tasks[0].ID, domain.TaskDone, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("another worker must not complete it: %v", err)
	}
	done, err := svc.UpdateTaskStatus(ctx, avi, tasks[0].ID, domain.TaskDone, "בוצע")
	if err != nil || done.CompletedAt == nil || done.CompletionNote != "בוצע" {
		t.Fatalf("complete: %v %+v", err, done)
	}
}

func TestSignageAndDashboard(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	view, err := svc.Signage(ctx, "lobby")
	if err != nil || view.Screen == nil || len(view.Rooms) == 0 {
		t.Fatalf("signage: %v %+v", err, view)
	}
	if _, err := svc.Signage(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown screen should 404: %v", err)
	}
	d, err := svc.Dashboard(ctx, actor(t, st, "shiri@matnas.local"), nil)
	if err != nil || len(d.Week) != 7 || d.PendingRequests != 4 {
		t.Fatalf("dashboard: %v %+v", err, d)
	}
	if _, err := svc.Dashboard(ctx, actor(t, st, "dana@example.com"), nil); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("portal users must not see the dashboard")
	}
}

func TestCoordinatorVisibilityAndActivityRoute(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	yoav := actor(t, st, "yosef@matnas.local")
	rotem := actor(t, st, "michael@matnas.local")
	admin := actor(t, st, "shiri@matnas.local")
	now := time.Now()

	// Coordinators cannot open the admin views.
	if _, err := svc.Dashboard(ctx, yoav, nil); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("coordinator must not see the dashboard")
	}
	// Payments: only those of bookings the coordinator runs (none in the seed).
	if pays, err := svc.ListPayments(ctx, yoav, store.PaymentFilter{}); err != nil || len(pays) != 0 {
		t.Fatalf("coordinator must only see own payments: %v %d", err, len(pays))
	}
	if all, _ := svc.ListPayments(ctx, admin, store.PaymentFilter{}); len(all) == 0 {
		t.Fatal("seed should contain payments")
	}
	if bal, err := svc.Balances(ctx, yoav, nil); err != nil || len(bal) != 0 {
		t.Fatalf("coordinator balances: %v %d", err, len(bal))
	}
	// Bookings list is forced to their own, without money.
	list, err := svc.ListBookings(ctx, yoav, store.BookingFilter{From: now.AddDate(0, 0, -7), To: now.AddDate(0, 0, 14)})
	if err != nil || len(list) == 0 {
		t.Fatalf("own bookings: %v", err)
	}
	for _, b := range list {
		if b.CoordinatorID == nil || *b.CoordinatorID != yoav.User.ID || b.InternalNotes != "" {
			t.Fatalf("leaked booking %+v", b)
		}
	}
	// Availability shows everything, but others' bookings are anonymised.
	blocks, err := svc.Availability(ctx, yoav, now.AddDate(0, 0, -7), now.AddDate(0, 0, 14), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var mine, others int
	for _, b := range blocks {
		if b.Mine {
			mine++
			continue
		}
		others++
		if b.Type == domain.BookingRental && b.Title != "שכירות" && !strings.HasPrefix(b.Title, "שכירות · רכז") {
			t.Fatalf("rental title leaked: %q", b.Title)
		}
	}
	if mine == 0 || others == 0 {
		t.Fatalf("expected own and foreign blocks, got %d/%d", mine, others)
	}

	// Activity-route request: no charge, only own requests visible.
	start := time.Date(now.Year(), now.Month(), now.Day(), 10, 0, 0, 0, svc.loc).AddDate(0, 3, 0)
	room := hall(t, st)
	req, err := svc.SubmitRequest(ctx, yoav, RequestInput{RoomID: room.ID, Title: "ערב הורים", Route: "activity", StartsAt: start, EndsAt: start.Add(2 * time.Hour), TablesCount: 10, ChairsCount: 100})
	if err != nil || req.QuotedPrice != 0 || req.Route != "activity" {
		t.Fatalf("activity request: %v %+v", err, req)
	}
	if _, err := svc.SubmitRequest(ctx, actor(t, st, "dana@example.com"), RequestInput{RoomID: room.ID, Title: "x", Route: "activity", StartsAt: start, EndsAt: start.Add(time.Hour)}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("portal users cannot use the coordinator route")
	}
	others2, _ := svc.ListRequests(ctx, rotem, store.RequestFilter{})
	for _, r := range others2 {
		if r.UserID != rotem.User.ID {
			t.Fatal("coordinator sees another coordinator's request")
		}
	}
	approved, err := svc.ReviewRequest(ctx, admin, req.ID, ReviewDecision{Approve: true})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.BookingByID(ctx, *approved.BookingID)
	if b.Type != domain.BookingActivity || b.CoordinatorID == nil || *b.CoordinatorID != yoav.User.ID || b.ChairsCount != 100 {
		t.Fatalf("approved activity booking %+v", b)
	}

	// Cancellation: owner asks, room stays blocked until the manager approves.
	if err := svc.RequestCancellation(ctx, rotem, b.ID, "x"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("only the owner may request cancellation")
	}
	if err := svc.RequestCancellation(ctx, yoav, b.ID, "ביטול האירוע"); err != nil {
		t.Fatal(err)
	}
	if c, _ := svc.CheckConflicts(ctx, room.ID, start, start.Add(time.Hour), uuid.Nil); len(c) == 0 {
		t.Fatal("room must stay blocked while cancellation is pending")
	}
	if err := svc.ResolveCancellation(ctx, yoav, b.ID, true, "", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("coordinator cannot approve own cancellation")
	}
	if err := svc.ResolveCancellation(ctx, admin, b.ID, true, "", ""); err != nil {
		t.Fatal(err)
	}
	if c, _ := svc.CheckConflicts(ctx, room.ID, start, start.Add(time.Hour), uuid.Nil); len(c) != 0 {
		t.Fatal("room must be free after approved cancellation")
	}
}

func TestOrganizationBranding(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	org, err := svc.Organization(ctx)
	if err != nil || org.ShortName != "מעלה רמות" || org.MarkURL == "" {
		t.Fatalf("demo organization not seeded: %v %+v", err, org)
	}
	org.Name, org.BrandColor = "מתנ״ס חדש", "#1d4ed8"
	if _, err := svc.SaveOrganization(ctx, actor(t, st, "shiri@matnas.local"), org); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("a manager must not rebrand the system: %v", err)
	}
	owner := actor(t, st, "matanya@matnas.local")
	bad := org
	bad.LogoURL, bad.BrandColor = "javascript:alert(1)", "red"
	var ve *domain.ValidationError
	if _, err := svc.SaveOrganization(ctx, owner, bad); !errors.As(err, &ve) || ve.Fields["logoUrl"] == "" || ve.Fields["brandColor"] == "" {
		t.Fatalf("expected validation errors, got %v", err)
	}
	saved, err := svc.SaveOrganization(ctx, owner, org)
	if err != nil || saved.Name != "מתנ״ס חדש" || saved.BrandColor != "#1d4ed8" {
		t.Fatalf("save: %v %+v", err, saved)
	}
	if _, err := svc.Upload(ctx, actor(t, st, "yosef@matnas.local"), "organization", OrganizationEntityID, "x.png", "image/png", nil, 10); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("coordinators must not upload client logos: %v", err)
	}
}
