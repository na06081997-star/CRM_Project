//go:build integration

package service

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

// queryCounter is a pgx tracer that counts the statements sent to PostgreSQL.
type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// during returns how many statements fn sent.
func (c *queryCounter) during(fn func()) int64 {
	before := c.n.Load()
	fn()
	return c.n.Load() - before
}

// addRooms creates n bookable rooms in a building of its own.
func addRooms(t *testing.T, svc *Service, st *store.Store, n int, opens, closes string) (domain.Building, []domain.Room) {
	t.Helper()
	ctx := context.Background()
	super := actor(t, st, "matanya@matnas.local")
	b, err := svc.SaveBuilding(ctx, super, domain.Building{Name: "מבנה " + uuid.NewString()[:8], OpensAt: opens, ClosesAt: closes})
	if err != nil {
		t.Fatal(err)
	}
	rooms := make([]domain.Room, n)
	for i := range rooms {
		r, err := svc.SaveRoom(ctx, super, domain.Room{BuildingID: b.ID, Name: fmt.Sprintf("חדר %d", i), Capacity: 20,
			HourlyRate: 100, MinHours: 1, BufferMinutes: 15, IsBookable: true, IsActive: true})
		if err != nil {
			t.Fatal(err)
		}
		rooms[i] = r
	}
	return b, rooms
}

func nextDayAt(svc *Service, hour int) time.Time {
	d := svc.startOfDay(svc.now()).AddDate(0, 0, 1)
	return d.Add(time.Duration(hour) * time.Hour)
}

func TestAvailabilitySearchQueriesDoNotGrowWithRooms(t *testing.T) {
	svc, st, qc := setupCounted(t)
	ctx := context.Background()
	q := AvailabilityQuery{Date: nextDayAt(svc, 0), From: "10:00", To: "12:00"}

	before := qc.during(func() {
		if _, err := svc.SearchAvailability(ctx, q); err != nil {
			t.Fatal(err)
		}
	})
	addRooms(t, svc, st, 8, "07:00", "23:00")
	after := qc.during(func() {
		if _, err := svc.SearchAvailability(ctx, q); err != nil {
			t.Fatal(err)
		}
	})
	if after != before {
		t.Fatalf("search sent %d statements with 8 more rooms, %d before: one query per room", after, before)
	}
}

func TestSlotAlternativesQueriesDoNotGrowWithRooms(t *testing.T) {
	svc, st, qc := setupCounted(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	start := svc.startOfDay(svc.now()).AddDate(0, 1, 0).Add(10 * time.Hour)
	end := start.Add(time.Hour)

	// Every room is taken at that time, so each one is checked as an alternative.
	occupy := func() {
		rooms, err := st.ListRooms(ctx, store.RoomFilter{OnlyActive: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rooms {
			if !r.IsBookable {
				continue
			}
			_, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: r.ID, Title: "תפוס", Type: domain.BookingInternal,
				Status: domain.StatusConfirmed, StartsAt: start, EndsAt: end, SkipConflicts: true})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	room := hall(t, st)
	check := func() int64 {
		return qc.during(func() {
			res, err := svc.CheckSlot(ctx, admin, SlotQuery{RoomID: room.ID, StartsAt: start, EndsAt: end})
			if err != nil || res.Free {
				t.Fatalf("slot should be taken: %v %+v", err, res)
			}
		})
	}

	occupy()
	before := check()
	addRooms(t, svc, st, 8, "07:00", "23:00")
	occupy()
	after := check()
	if after != before {
		t.Fatalf("alternatives sent %d statements with 8 more rooms, %d before: one query per room", after, before)
	}
}

func TestWeeklySeriesCostsAtMostTwoStatementsPerOccurrence(t *testing.T) {
	svc, st, qc := setupCounted(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	_, rooms := addRooms(t, svc, st, 2, "07:00", "23:00")
	start := svc.startOfDay(svc.now()).AddDate(0, 0, 7).Add(9 * time.Hour)
	price := 100.0

	series := func(room domain.Room, weeks int) int64 {
		return qc.during(func() {
			res, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: room.ID, Title: "חוג", Type: domain.BookingActivity,
				StartsAt: start, EndsAt: start.Add(time.Hour), RepeatWeeks: weeks, Price: &price})
			if err != nil || len(res.Created) != weeks {
				t.Fatalf("series of %d: %v %+v", weeks, err, res)
			}
		})
	}
	ten, thirty := series(rooms[0], 10), series(rooms[1], 30)
	if perOccurrence := float64(thirty-ten) / 20; perOccurrence > 2 {
		t.Fatalf("%.1f statements per extra occurrence (10 weeks: %d, 30 weeks: %d), want at most 2 (insert + read back)",
			perOccurrence, ten, thirty)
	}
}

func TestDueRemindersQueriesDoNotGrowWithTasks(t *testing.T) {
	svc, st, qc := setupCounted(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	worker := actor(t, st, "avi@matnas.local").User
	svc.SendDueReminders(ctx) // seeded tasks

	addTasks := func(n int) {
		for i := 0; i < n; i++ {
			if _, err := svc.SaveTask(ctx, admin, domain.Task{Title: fmt.Sprintf("ניקיון %d", i), AssigneeID: &worker.ID,
				DueAt: svc.now().Add(20 * time.Minute)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	addTasks(2)
	two := qc.during(func() { svc.SendDueReminders(ctx) })
	addTasks(8)
	eight := qc.during(func() { svc.SendDueReminders(ctx) })
	if eight != two {
		t.Fatalf("reminders sent %d statements for 8 tasks, %d for 2: queries per task", eight, two)
	}
	left, err := st.DueForReminder(ctx, svc.now().Add(time.Hour))
	if err != nil || len(left) != 0 {
		t.Fatalf("every due task should be marked reminded, %d left (%v)", len(left), err)
	}
}

func TestDashboardTopUnpaidCountsAndOpeningHours(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	building, rooms := addRooms(t, svc, st, 1, "08:00", "12:00")
	// The clock at 07:00 the next day: the 4 h building is half booked.
	morning := nextDayAt(svc, 7)
	svc.now = func() time.Time { return morning }

	start := morning.Add(time.Hour)
	for i, p := range []float64{100, 700, 300, 900, 500, 200, 800} {
		price := p
		at := start.AddDate(0, 0, 7*(i+1))
		if _, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: rooms[0].ID, Title: fmt.Sprintf("שכירות %v", p),
			Type: domain.BookingRental, Status: domain.StatusConfirmed, StartsAt: at, EndsAt: at.Add(time.Hour), Price: &price}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: rooms[0].ID, Title: "היום", Type: domain.BookingInternal,
		Status: domain.StatusConfirmed, StartsAt: start, EndsAt: start.Add(2 * time.Hour), BufferMinutes: new(int)}); err != nil {
		t.Fatal(err)
	}

	d, err := svc.Dashboard(ctx, admin, &building.ID)
	if err != nil {
		t.Fatal(err)
	}
	var got []float64
	for _, b := range d.TopUnpaid {
		got = append(got, b.Balance())
	}
	if fmt.Sprint(got) != "[900 800 700 500 300]" {
		t.Fatalf("top unpaid = %v, want the five largest balances first", got)
	}
	if d.OccupancyToday != 50 {
		t.Fatalf("occupancy today = %d%%, want 50%% of the building's 08:00–12:00 hours", d.OccupancyToday)
	}
	all, err := st.ListRequests(ctx, store.RequestFilter{Status: "pending"})
	if err != nil {
		t.Fatal(err)
	}
	if d.PendingRequests != len(all) || len(d.LatestRequests) != min(5, len(all)) {
		t.Fatalf("pending = %d (latest %d), want %d", d.PendingRequests, len(d.LatestRequests), len(all))
	}
}

func TestPaymentFiltersReadEachBookingOnce(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	_, rooms := addRooms(t, svc, st, 1, "07:00", "23:00")
	start := svc.startOfDay(svc.now()).AddDate(0, 0, 3).Add(9 * time.Hour)
	ids := map[string]uuid.UUID{}
	for i, name := range []string{"unpaid", "partial", "paid"} {
		price := 300.0
		at := start.Add(time.Duration(3*i) * time.Hour)
		res, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: rooms[0].ID, Title: name, Type: domain.BookingRental,
			Status: domain.StatusConfirmed, StartsAt: at, EndsAt: at.Add(time.Hour), Price: &price})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = res.Created[0].ID
	}
	for name, amount := range map[string]float64{"partial": 100, "paid": 300} {
		if _, err := svc.RecordPayment(ctx, admin, PaymentInput{BookingID: ids[name], Amount: amount, Method: domain.PayCash}); err != nil {
			t.Fatal(err)
		}
	}
	for filter, want := range map[string][]string{"paid": {"paid"}, "partial": {"partial"}, "unpaid": {"unpaid"}, "open": {"unpaid", "partial"}} {
		list, err := st.ListBookings(ctx, store.BookingFilter{RoomIDs: []uuid.UUID{rooms[0].ID}, Payment: filter})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, b := range list {
			got = append(got, b.Title)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("payment=%s → %v, want %v", filter, got, want)
		}
	}
	withBalance, err := st.ListBookings(ctx, store.BookingFilter{RoomIDs: []uuid.UUID{rooms[0].ID}, OnlyWithBalance: true})
	if err != nil || len(withBalance) != 2 || withBalance[1].PaidAmount != 100 {
		t.Fatalf("with balance: %v %+v", err, withBalance)
	}
}

func TestSignageServedFromCacheUntilABookingChanges(t *testing.T) {
	svc, st, qc := setupCounted(t)
	ctx := context.Background()
	admin := actor(t, st, "shiri@matnas.local")
	_, rooms := addRooms(t, svc, st, 1, "07:00", "23:00")
	clock := svc.startOfDay(svc.now()).AddDate(0, 0, 1).Add(9 * time.Hour)
	svc.now = func() time.Time { return clock }
	load := func() (SignageView, int64) {
		var v SignageView
		n := qc.during(func() {
			var err error
			if v, err = svc.Signage(ctx, ""); err != nil {
				t.Fatal(err)
			}
		})
		return v, n
	}
	countConfirmed := func(v SignageView) (n int) {
		for _, r := range v.Rooms {
			if r.Current != nil {
				n++
			}
		}
		return n
	}

	first, cold := load()
	if cold == 0 {
		t.Fatal("first load should read the database")
	}
	if _, warm := load(); warm != 0 {
		t.Fatalf("second load within seconds sent %d statements, want 0 (every screen polls)", warm)
	}

	if _, err := svc.CreateBooking(ctx, admin, BookingInput{RoomID: rooms[0].ID, Title: "עכשיו", Type: domain.BookingInternal,
		Status: domain.StatusConfirmed, StartsAt: clock.Add(-30 * time.Minute), EndsAt: clock.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	after, n := load()
	if n == 0 || countConfirmed(after) != countConfirmed(first)+1 {
		t.Fatalf("a new booking must show at once: %d statements, %d → %d rooms busy", n, countConfirmed(first), countConfirmed(after))
	}

	clock = clock.Add(time.Minute)
	if _, n := load(); n == 0 {
		t.Fatal("the cache must expire so countdowns move on")
	}
	if _, err := svc.Signage(ctx, "no-such-screen"); err == nil {
		t.Fatal("unknown screen should fail")
	}
}

func TestOldNotificationsArePurged(t *testing.T) {
	svc, st := setup(t)
	ctx := context.Background()
	user := actor(t, st, "avi@matnas.local").User
	if _, err := st.CreateNotification(ctx, domain.Notification{UserID: &user.ID, Channel: "email", Recipient: user.Email,
		Subject: "תזכורת", Status: "sent"}); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		list, err := st.ListNotifications(ctx, &user.ID, 100)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}

	svc.PurgeNotifications(ctx)
	if count() == 0 {
		t.Fatal("a fresh notification must stay")
	}
	later := time.Now().Add(NotificationRetention + time.Minute)
	svc.now = func() time.Time { return later }
	svc.PurgeNotifications(ctx)
	if n := count(); n != 0 {
		t.Fatalf("%d notifications older than %v are still stored", n, NotificationRetention)
	}
}
