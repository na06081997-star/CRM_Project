package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

// Switchable notifications. Login codes, invitations, password resets and
// contract signing links are part of their flows and always leave.
const (
	NRequestNew       = "request.new"
	NRequestReviewed  = "request.reviewed"
	NRequestsDigest   = "requests.digest"
	NCancelRequested  = "booking.cancel_requested"
	NCancelResolved   = "booking.cancel_resolved"
	NBookingCreated   = "booking.created"
	NBookingChanged   = "booking.changed"
	NBookingCancelled = "booking.cancelled"
	NBookingReminder  = "booking.reminder"
	NPaymentReceived  = "payment.received"
	NContractSigned   = "contract.signed"
	NContractDeclined = "contract.declined"
	NContractReminder = "contract.reminder"
	NContractExpired  = "contract.expired"
	NIssueNew         = "issue.new"
	NIssueResolved    = "issue.resolved"
	NTaskAssigned     = "task.assigned"
	NTaskReminder     = "task.reminder"
	NTaskCancelled    = "task.cancelled"
)

type notificationKind struct {
	key, group, label, audience string
	leadDays                    int // 0: no lead time
}

var notificationCatalog = []notificationKind{
	{NRequestNew, "requests", "בקשת הזמנה חדשה", "managers", 0},
	{NRequestReviewed, "requests", "בקשה אושרה או נדחתה", "booker", 0},
	{NRequestsDigest, "requests", "סיכום יומי (08:00) של בקשות שממתינות מעל 24 שעות", "managers", 0},
	{NCancelRequested, "bookings", "בקשת ביטול חדשה", "managers", 0},
	{NCancelResolved, "bookings", "החלטה על בקשת ביטול", "booker", 0},
	{NBookingCreated, "bookings", "הזמנה נקבעה על ידי המשרד", "booker", 0},
	{NBookingChanged, "bookings", "שינוי מועד או חדר של הזמנה", "booker", 0},
	{NBookingCancelled, "bookings", "הזמנה בוטלה על ידי המשרד", "booker", 0},
	{NBookingReminder, "bookings", "תזכורת לפני האירוע, כולל יתרה לתשלום", "booker", 2},
	{NPaymentReceived, "payments", "אישור קבלת תשלום ויתרה", "booker", 0},
	{NContractSigned, "contracts", "חוזה נחתם", "managers", 0},
	{NContractDeclined, "contracts", "חוזה נדחה", "managers", 0},
	{NContractReminder, "contracts", "תזכורת לחתום לפני שהקישור פג", "signer", 2},
	{NContractExpired, "contracts", "חוזה לא נחתם בזמן", "managers", 0},
	{NIssueNew, "operations", "פנייה חדשה לצוות התפעול", "managers", 0},
	{NIssueResolved, "operations", "פנייה טופלה", "reporter", 0},
	{NTaskAssigned, "operations", "משימה שובצה", "staff", 0},
	{NTaskReminder, "operations", "תזכורת לפני משימה", "staff", 0},
	{NTaskCancelled, "operations", "משימה בוטלה עם ההזמנה", "staff", 0},
}

func catalogKind(key string) (notificationKind, bool) {
	for _, k := range notificationCatalog {
		if k.key == key {
			return k, true
		}
	}
	return notificationKind{}, false
}

type NotificationSetting struct {
	Key      string `json:"key"`
	Group    string `json:"group"`
	Label    string `json:"label"`
	Audience string `json:"audience"` // managers | booker | signer | reporter | staff
	Enabled  bool   `json:"enabled"`
	LeadDays *int   `json:"leadDays,omitempty"`
}

type NotificationSettingInput struct {
	Key      string `json:"key"`
	Enabled  bool   `json:"enabled"`
	LeadDays *int   `json:"leadDays"`
}

func (s *Service) NotificationSettings(ctx context.Context, actor Actor) ([]NotificationSetting, error) {
	if err := actor.Require(domain.ActManageSettings); err != nil {
		return nil, err
	}
	prefs, err := s.notifPrefs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]NotificationSetting, len(notificationCatalog))
	for i, k := range notificationCatalog {
		p := prefs[k.key]
		out[i] = NotificationSetting{Key: k.key, Group: k.group, Label: k.label, Audience: k.audience, Enabled: p.Enabled, LeadDays: p.LeadDays}
	}
	return out, nil
}

func (s *Service) SaveNotificationSettings(ctx context.Context, actor Actor, in []NotificationSettingInput) ([]NotificationSetting, error) {
	if err := actor.Require(domain.ActManageSettings); err != nil {
		return nil, err
	}
	v := domain.NewValidation()
	prefs := make([]store.NotificationPref, 0, len(in))
	for _, n := range in {
		k, ok := catalogKind(n.Key)
		switch {
		case !ok:
			v.Add(n.Key, "התראה לא מוכרת")
		case k.leadDays == 0:
			prefs = append(prefs, store.NotificationPref{Key: n.Key, Enabled: n.Enabled})
		case n.LeadDays != nil && (*n.LeadDays < 1 || *n.LeadDays > 30):
			v.Add(n.Key, "מספר הימים חייב להיות בין 1 ל-30")
		default:
			prefs = append(prefs, store.NotificationPref{Key: n.Key, Enabled: n.Enabled, LeadDays: n.LeadDays})
		}
	}
	if err := v.OrNil(); err != nil {
		return nil, err
	}
	if err := s.store.SaveNotificationPrefs(ctx, prefs); err != nil {
		return nil, err
	}
	s.prefs.clear()
	s.audit(ctx, actor, "settings", actor.User.ID, "notifications", in)
	return s.NotificationSettings(ctx, actor)
}

// prefsCache keeps the effective switches for a short while: they are read on
// every notification. Saving clears it.
type prefsCache struct {
	mu     sync.Mutex
	loaded time.Time
	byKey  map[string]store.NotificationPref
}

const prefsTTL = 30 * time.Second

func (c *prefsCache) clear() {
	c.mu.Lock()
	c.byKey = nil
	c.mu.Unlock()
}

// notifPrefs returns every catalog key with its saved or default value.
func (s *Service) notifPrefs(ctx context.Context) (map[string]store.NotificationPref, error) {
	c := &s.prefs
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byKey != nil && time.Since(c.loaded) < prefsTTL {
		return c.byKey, nil
	}
	saved, err := s.store.NotificationPrefs(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]store.NotificationPref, len(notificationCatalog))
	for _, k := range notificationCatalog {
		p := store.NotificationPref{Key: k.key, Enabled: true}
		if k.leadDays > 0 {
			d := k.leadDays
			p.LeadDays = &d
		}
		m[k.key] = p
	}
	for _, p := range saved {
		d, ok := m[p.Key]
		if !ok {
			continue
		}
		d.Enabled = p.Enabled
		if p.LeadDays != nil && d.LeadDays != nil {
			d.LeadDays = p.LeadDays
		}
		m[p.Key] = d
	}
	c.byKey, c.loaded = m, time.Now()
	return m, nil
}

// notifyOn reports whether a notification is switched on. A failed read
// keeps notifications flowing rather than silencing them.
func (s *Service) notifyOn(ctx context.Context, key string) bool {
	prefs, err := s.notifPrefs(ctx)
	if err != nil {
		slog.Error("notification settings", "err", err)
		return true
	}
	return prefs[key].Enabled
}

// leadDays returns the configured lead time of a reminder, 0 when it is off.
func (s *Service) leadDays(ctx context.Context, key string) int {
	prefs, err := s.notifPrefs(ctx)
	if err != nil || !prefs[key].Enabled || prefs[key].LeadDays == nil {
		return 0
	}
	return *prefs[key].LeadDays
}
