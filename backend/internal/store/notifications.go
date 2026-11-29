package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
)

// NotificationPref is a saved switch; keys without a row use the catalog default.
type NotificationPref struct {
	Key      string
	Enabled  bool
	LeadDays *int
}

func (s *Store) NotificationPrefs(ctx context.Context) ([]NotificationPref, error) {
	rows, err := s.q.Query(ctx, `SELECT key, enabled, lead_days FROM notification_settings`)
	return collect(rows, err, func(r pgx.Row) (NotificationPref, error) {
		var p NotificationPref
		err := r.Scan(&p.Key, &p.Enabled, &p.LeadDays)
		return p, err
	})
}

func (s *Store) SaveNotificationPrefs(ctx context.Context, prefs []NotificationPref) error {
	keys, enabled, leads := make([]string, len(prefs)), make([]bool, len(prefs)), make([]*int, len(prefs))
	for i, p := range prefs {
		keys[i], enabled[i], leads[i] = p.Key, p.Enabled, p.LeadDays
	}
	_, err := s.q.Exec(ctx, `
		INSERT INTO notification_settings (key, enabled, lead_days)
		SELECT * FROM unnest($1::text[], $2::boolean[], $3::int[])
		ON CONFLICT (key) DO UPDATE SET enabled = EXCLUDED.enabled, lead_days = EXCLUDED.lead_days, updated_at = now()`,
		keys, enabled, leads)
	return mapErr(err)
}

// BookingsToRemind lists live bookings starting in (now, until] that were
// booked before their reminder window opened and were not reminded yet.
// Weekly series are only reminded while money is due.
func (s *Store) BookingsToRemind(ctx context.Context, now, until time.Time, lead time.Duration) ([]domain.Booking, error) {
	rows, err := s.q.Query(ctx, bookingSelect+`
		WHERE b.status IN ('pending', 'confirmed') AND b.reminder_sent_at IS NULL
		  AND b.starts_at > $1 AND b.starts_at <= $2 AND b.created_at < b.starts_at - $3::interval
		  AND (b.series_id IS NULL OR b.price > pay.paid)
		ORDER BY b.starts_at LIMIT 500`, now, until, lead)
	return collect(rows, err, scanBooking)
}

func (s *Store) MarkBookingsReminded(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.q.Exec(ctx, `UPDATE bookings SET reminder_sent_at = now() WHERE id = ANY($1)`, ids)
	return mapErr(err)
}

// ContractsToRemind lists pending, sent contracts expiring in (now, until].
func (s *Store) ContractsToRemind(ctx context.Context, now, until time.Time) ([]domain.Contract, error) {
	rows, err := s.q.Query(ctx, contractSelect+`
		WHERE c.status = 'pending' AND c.sent_at IS NOT NULL AND c.reminder_sent_at IS NULL
		  AND c.expires_at > $1 AND c.expires_at <= $2
		ORDER BY c.expires_at LIMIT 200`, now, until)
	return collect(rows, err, scanContract)
}

// ContractsExpired lists pending contracts past their expiry, not yet reported.
func (s *Store) ContractsExpired(ctx context.Context, now time.Time) ([]domain.Contract, error) {
	rows, err := s.q.Query(ctx, contractSelect+`
		WHERE c.status = 'pending' AND c.sent_at IS NOT NULL AND c.expiry_notified_at IS NULL AND c.expires_at <= $1
		ORDER BY c.expires_at LIMIT 200`, now)
	return collect(rows, err, scanContract)
}

func (s *Store) MarkContractsReminded(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.q.Exec(ctx, `UPDATE contracts SET reminder_sent_at = now() WHERE id = ANY($1)`, ids)
	return mapErr(err)
}

func (s *Store) MarkContractsExpiryNotified(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.q.Exec(ctx, `UPDATE contracts SET expiry_notified_at = now() WHERE id = ANY($1)`, ids)
	return mapErr(err)
}

// RequestsWaitingSince lists pending requests submitted before the given time.
func (s *Store) RequestsWaitingSince(ctx context.Context, before time.Time, limit int) ([]domain.BookingRequest, int, error) {
	var total int
	if err := s.q.QueryRow(ctx, `SELECT count(*) FROM booking_requests WHERE status = 'pending' AND created_at < $1`, before).Scan(&total); err != nil {
		return nil, 0, mapErr(err)
	}
	if total == 0 {
		return nil, 0, nil
	}
	rows, err := s.q.Query(ctx, requestSelect+` WHERE q.status = 'pending' AND q.created_at < $1 ORDER BY q.created_at LIMIT $2`, before, limit)
	list, err := collect(rows, err, scanRequest)
	return list, total, err
}
