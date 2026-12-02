// Package domain holds the CRM entities and the pure business rules that
// operate on them (conflicts, pricing, permissions, availability, signage).
// Nothing here touches the database or the network.
package domain

import (
	"net/netip"
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleSuperAdmin  Role = "super_admin"
	RoleAdmin       Role = "admin"
	RoleCoordinator Role = "coordinator"
	RoleStaff       Role = "staff"
	RoleUser        Role = "user"
)

func (r Role) Valid() bool {
	switch r {
	case RoleSuperAdmin, RoleAdmin, RoleCoordinator, RoleStaff, RoleUser:
		return true
	}
	return false
}

type User struct {
	ID          uuid.UUID `json:"id"`
	FirebaseUID *string   `json:"-"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	FullName    string    `json:"fullName"`
	Phone       *string   `json:"phone"`
	Role        Role      `json:"role"`
	StaffKind   *string   `json:"staffKind"`
	AvatarColor string    `json:"avatarColor"`
	IsActive    bool      `json:"isActive"`
	CreatedAt   time.Time `json:"createdAt"`

	// Account access (filled for user administrators only, see service.ListUsers).
	Status            string      `json:"status"` // pending | active | disabled
	HasPassword       bool        `json:"hasPassword"`
	ActivatedAt       *time.Time  `json:"activatedAt"`
	FirstLoginAt      *time.Time  `json:"firstLoginAt"`
	LastLoginAt       *time.Time  `json:"lastLoginAt"`
	LoginHistoryKnown bool        `json:"loginHistoryKnown"`
	Invitation        *Invitation `json:"invitation,omitempty"`
	TokenVersion      int         `json:"-"`
}

// Account statuses.
const (
	AccountPending  = "pending"  // invited, has not completed a first login with code
	AccountActive   = "active"   // completed a first login (or existed before password login)
	AccountDisabled = "disabled" // turned off by an administrator (or waiting for a contract)
)

// Invitation is the state of the latest invitation e-mail of an account.
type Invitation struct {
	SentAt        *time.Time `json:"sentAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	UsedAt        *time.Time `json:"usedAt"`
	Status        string     `json:"status"` // sent | failed | expired | used | revoked
	DeliveryError *string    `json:"deliveryError"`
}

type Customer struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	ContactName *string    `json:"contactName"`
	Phone       *string    `json:"phone"`
	Email       *string    `json:"email"`
	TaxID       *string    `json:"taxId"`
	Notes       string     `json:"notes"`
	UserID      *uuid.UUID `json:"userId"`
	CreatedAt   time.Time  `json:"createdAt"`
	// Aggregates (filled by list queries)
	BookingsCount int     `json:"bookingsCount"`
	TotalBilled   float64 `json:"totalBilled"`
	TotalPaid     float64 `json:"totalPaid"`
}

// Organization is the client (the matnas) this deployment serves. The product
// brand is fixed; the client's name, logo and colour are editable.
type Organization struct {
	Name       string    `json:"name"`
	ShortName  string    `json:"shortName"`
	Subtitle   string    `json:"subtitle"`
	LogoURL    string    `json:"logoUrl"` // full logo (login, signage)
	MarkURL    string    `json:"markUrl"` // square emblem (sidebar, favicon)
	BrandColor string    `json:"brandColor"`
	Phone      string    `json:"phone"`
	Email      string    `json:"email"`
	Website    string    `json:"website"`
	Address    string    `json:"address"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type Building struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Address  string    `json:"address"`
	OpensAt  string    `json:"opensAt"`  // HH:MM
	ClosesAt string    `json:"closesAt"` // HH:MM
}

type Room struct {
	ID            uuid.UUID `json:"id"`
	BuildingID    uuid.UUID `json:"buildingId"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`
	Capacity      int       `json:"capacity"`
	Color         string    `json:"color"`
	Description   string    `json:"description"`
	Rules         string    `json:"rules"`
	Equipment     []string  `json:"equipment"`
	HourlyRate    float64   `json:"hourlyRate"`
	MinHours      float64   `json:"minHours"`
	BufferMinutes int       `json:"bufferMinutes"`
	IsBookable    bool      `json:"isBookable"`
	IsActive      bool      `json:"isActive"`
	ImageKey      *string   `json:"imageKey"`
	SortOrder     int       `json:"sortOrder"`
}

type EquipmentItem struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Label     string    `json:"label"`
	FlatPrice float64   `json:"flatPrice"`
}

type Activity struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	CoordinatorID *uuid.UUID `json:"coordinatorId"`
	DefaultRoomID *uuid.UUID `json:"defaultRoomId"`
	Color         string     `json:"color"`
	Audience      string     `json:"audience"`
	IsActive      bool       `json:"isActive"`
	SessionsCount int        `json:"sessionsCount"`
}

type BookingType string

const (
	BookingActivity    BookingType = "activity"
	BookingRental      BookingType = "rental"
	BookingInternal    BookingType = "internal"
	BookingMaintenance BookingType = "maintenance"
	BookingClosed      BookingType = "closed"
)

func (t BookingType) Valid() bool {
	switch t {
	case BookingActivity, BookingRental, BookingInternal, BookingMaintenance, BookingClosed:
		return true
	}
	return false
}

type BookingStatus string

const (
	StatusPending   BookingStatus = "pending"
	StatusConfirmed BookingStatus = "confirmed"
	StatusCancelled BookingStatus = "cancelled"
	StatusRejected  BookingStatus = "rejected"
)

// Blocks reports whether a booking in this status occupies its room.
func (s BookingStatus) Blocks() bool { return s == StatusPending || s == StatusConfirmed }

type Booking struct {
	ID            uuid.UUID     `json:"id"`
	RoomID        uuid.UUID     `json:"roomId"`
	Title         string        `json:"title"`
	Type          BookingType   `json:"type"`
	Status        BookingStatus `json:"status"`
	StartsAt      time.Time     `json:"startsAt"`
	EndsAt        time.Time     `json:"endsAt"`
	BufferMinutes int           `json:"bufferMinutes"`
	ActivityID    *uuid.UUID    `json:"activityId"`
	CoordinatorID *uuid.UUID    `json:"coordinatorId"`
	CustomerID    *uuid.UUID    `json:"customerId"`
	RequestID     *uuid.UUID    `json:"requestId"`
	SeriesID      *uuid.UUID    `json:"seriesId"`
	Attendees     int           `json:"attendees"`
	Equipment     []string      `json:"equipment"`
	TablesCount   int           `json:"tablesCount"`
	ChairsCount   int           `json:"chairsCount"`
	Price         float64       `json:"price"`
	Notes         string        `json:"notes"`
	InternalNotes string        `json:"internalNotes,omitempty"`
	CreatedBy     *uuid.UUID    `json:"createdBy"`
	CreatedAt     time.Time     `json:"createdAt"`
	// Cancellation requested by the owner (pending admin decision)
	CancelRequestedAt   *time.Time `json:"cancelRequestedAt"`
	CancelRequestedBy   *uuid.UUID `json:"cancelRequestedBy"`
	CancelRequestReason string     `json:"cancelRequestReason"`
	// Denormalised for display
	RoomName        string    `json:"roomName"`
	BuildingID      uuid.UUID `json:"buildingId"`
	CoordinatorName *string   `json:"coordinatorName"`
	CustomerName    *string   `json:"customerName"`
	PaidAmount      float64   `json:"paidAmount"`
}

func (b Booking) Balance() float64 { return round2(b.Price - b.PaidAmount) }

type RequestStatus string

const (
	RequestPending   RequestStatus = "pending"
	RequestApproved  RequestStatus = "approved"
	RequestRejected  RequestStatus = "rejected"
	RequestCancelled RequestStatus = "cancelled"
)

type BookingRequest struct {
	ID              uuid.UUID     `json:"id"`
	Number          int64         `json:"number"`
	UserID          uuid.UUID     `json:"userId"`
	ContactName     string        `json:"contactName"`
	ContactPhone    string        `json:"contactPhone"`
	CustomerID      *uuid.UUID    `json:"customerId"`
	RoomID          uuid.UUID     `json:"roomId"`
	Route           string        `json:"route"` // rental | activity
	ActivityID      *uuid.UUID    `json:"activityId"`
	TablesCount     int           `json:"tablesCount"`
	ChairsCount     int           `json:"chairsCount"`
	RepeatUntil     *time.Time    `json:"repeatUntil"` // weekly until this date (inclusive)
	Title           string        `json:"title"`
	EventKind       string        `json:"eventKind"`
	StartsAt        time.Time     `json:"startsAt"`
	EndsAt          time.Time     `json:"endsAt"`
	Attendees       int           `json:"attendees"`
	Equipment       []string      `json:"equipment"`
	Notes           string        `json:"notes"`
	Status          RequestStatus `json:"status"`
	QuotedPrice     float64       `json:"quotedPrice"`
	FinalPrice      *float64      `json:"finalPrice"`
	InternalNotes   string        `json:"internalNotes,omitempty"`
	RejectionReason string        `json:"rejectionReason"`
	ReviewedBy      *uuid.UUID    `json:"reviewedBy"`
	ReviewedAt      *time.Time    `json:"reviewedAt"`
	BookingID       *uuid.UUID    `json:"bookingId"`
	CreatedAt       time.Time     `json:"createdAt"`
	// Denormalised
	RoomName       string  `json:"roomName"`
	RequesterName  string  `json:"requesterName"`
	RequesterEmail string  `json:"requesterEmail"`
	RequesterPhone *string `json:"requesterPhone"`
	RequesterRole  Role    `json:"requesterRole"`
	ActivityName   *string `json:"activityName"`
	// State of the booking created on approval
	BookingStatus   *string `json:"bookingStatus"`
	CancelRequested bool    `json:"cancelRequested"`
	// Payment state of the approved booking (owner and managers only)
	BookingPrice  *float64   `json:"bookingPrice"`
	PaidAmount    float64    `json:"paidAmount"`
	PaymentMethod *string    `json:"paymentMethod"`
	PaidAt        *time.Time `json:"paidAt"`
	// Computed at read time for pending requests
	HasConflict bool `json:"hasConflict"`
	// Set by the approval of a weekly request
	ApprovedCount int         `json:"approvedCount,omitempty"`
	SkippedDates  []time.Time `json:"skippedDates,omitempty"`
}

type PaymentMethod string

const (
	PayBankTransfer PaymentMethod = "bank_transfer"
	PayCheck        PaymentMethod = "check"
	PayCash         PaymentMethod = "cash"
	PayCreditCard   PaymentMethod = "credit_card"
)

func (m PaymentMethod) Valid() bool {
	switch m {
	case PayBankTransfer, PayCheck, PayCash, PayCreditCard:
		return true
	}
	return false
}

type Payment struct {
	ID         uuid.UUID     `json:"id"`
	BookingID  uuid.UUID     `json:"bookingId"`
	Amount     float64       `json:"amount"`
	Method     PaymentMethod `json:"method"`
	Reference  string        `json:"reference"`
	PaidAt     time.Time     `json:"paidAt"`
	Notes      string        `json:"notes"`
	RecordedBy *uuid.UUID    `json:"recordedBy"`
	CreatedAt  time.Time     `json:"createdAt"`
	// Denormalised
	BookingTitle string  `json:"bookingTitle"`
	CustomerName *string `json:"customerName"`
}

type TaskStatus string

const (
	TaskOpen       TaskStatus = "open"
	TaskInProgress TaskStatus = "in_progress"
	TaskDone       TaskStatus = "done"
	TaskCancelled  TaskStatus = "cancelled"
)

type Task struct {
	ID             uuid.UUID  `json:"id"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Kind           string     `json:"kind"`
	Status         TaskStatus `json:"status"`
	RoomID         *uuid.UUID `json:"roomId"`
	BookingID      *uuid.UUID `json:"bookingId"`
	ScheduleID     *uuid.UUID `json:"scheduleId"`
	AssigneeID     *uuid.UUID `json:"assigneeId"`
	DueAt          time.Time  `json:"dueAt"`
	CompletedAt    *time.Time `json:"completedAt"`
	CompletionNote string     `json:"completionNote"`
	ReminderSentAt *time.Time `json:"reminderSentAt"`
	ReportedBy     *uuid.UUID `json:"reportedBy"` // set on tickets opened by a coordinator
	CreatedAt      time.Time  `json:"createdAt"`
	// Denormalised
	RoomName      *string `json:"roomName"`
	AssigneeName  *string `json:"assigneeName"`
	ReporterName  *string `json:"reporterName"`
	ReporterPhone *string `json:"reporterPhone"`
	BookingTitle  *string `json:"bookingTitle"`
}

// IsTicket reports whether the task was reported from outside the operations team.
func (t Task) IsTicket() bool { return t.ReportedBy != nil }

// Contract is an agreement sent to a coordinator. Signing it (online, or by
// uploading a signed scan) activates the coordinator's account.
type Contract struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"userId"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Method     string     `json:"method"` // digital | scan
	Status     string     `json:"status"` // pending | signed | cancelled
	Token      string     `json:"-"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	SentAt     *time.Time `json:"sentAt"`
	SignedName string     `json:"signedName"`
	SignedAt   *time.Time `json:"signedAt"`
	SignedIP   string     `json:"-"`
	CreatedAt  time.Time  `json:"createdAt"`
	// OpenSign document and the signer's link there (empty: built-in signature).
	OpenSignDocID string `json:"-"`
	OpenSignURL   string `json:"-"`
	// Provider is "opensign" or "builtin" (shown to managers).
	Provider string `json:"provider"`
	// Denormalised
	UserName  string  `json:"userName"`
	UserEmail string  `json:"userEmail"`
	UserPhone *string `json:"userPhone"`
}

const (
	ContractPending   = "pending"
	ContractSigned    = "signed"
	ContractCancelled = "cancelled"
)

type TaskSchedule struct {
	ID              uuid.UUID  `json:"id"`
	Title           string     `json:"title"`
	Kind            string     `json:"kind"`
	RoomID          *uuid.UUID `json:"roomId"`
	AssigneeID      *uuid.UUID `json:"assigneeId"`
	Weekdays        []int      `json:"weekdays"`
	TimeOfDay       string     `json:"timeOfDay"` // HH:MM
	DurationMinutes int        `json:"durationMinutes"`
	IsActive        bool       `json:"isActive"`
}

type SignageScreen struct {
	ID            uuid.UUID   `json:"id"`
	Slug          string      `json:"slug"`
	Name          string      `json:"name"`
	BuildingID    *uuid.UUID  `json:"buildingId"`
	Theme         string      `json:"theme"`
	WelcomeText   string      `json:"welcomeText"`
	RotateSeconds int         `json:"rotateSeconds"`
	RoomIDs       []uuid.UUID `json:"roomIds"`
	IsActive      bool        `json:"isActive"`
}

type Announcement struct {
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ImageKey  *string    `json:"imageKey"`
	StartsAt  time.Time  `json:"startsAt"`
	EndsAt    *time.Time `json:"endsAt"`
	Priority  int        `json:"priority"`
	ScreenID  *uuid.UUID `json:"screenId"`
	CreatedAt time.Time  `json:"createdAt"`
}

type Attachment struct {
	ID          uuid.UUID `json:"id"`
	Entity      string    `json:"entity"`
	EntityID    uuid.UUID `json:"entityId"`
	ObjectKey   string    `json:"-"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Notification struct {
	ID        uuid.UUID  `json:"id"`
	UserID    *uuid.UUID `json:"userId"`
	Channel   string     `json:"channel"`
	Recipient string     `json:"recipient"`
	Subject   string     `json:"subject"`
	Body      string     `json:"body"`
	Status    string     `json:"status"`
	Error     string     `json:"error,omitempty"`
	ReadAt    *time.Time `json:"readAt"`
	SentAt    *time.Time `json:"sentAt"`
	CreatedAt time.Time  `json:"createdAt"`
	// Link is the in-app path of what the notification is about ("/admin/bookings?…").
	Link string `json:"link"`
}

type AuditEntry struct {
	ID        int64          `json:"id"`
	ActorID   *uuid.UUID     `json:"actorId"`
	ActorName *string        `json:"actorName"`
	Entity    string         `json:"entity"`
	EntityID  *uuid.UUID     `json:"entityId"`
	Action    string         `json:"action"`
	Data      map[string]any `json:"data"`
	CreatedAt time.Time      `json:"createdAt"`
	// Set when the action came through the MCP endpoint with this token.
	MCPTokenID   *uuid.UUID `json:"mcpTokenId,omitempty"`
	MCPTokenName *string    `json:"mcpTokenName,omitempty"`
}

type MCPScope string

const (
	MCPRead MCPScope = "read"
	MCPFull MCPScope = "full"
)

// MCPToken lets an AI client act as UserID through /mcp, from AllowedIPs only.
// Only its hash is stored; Prefix identifies it in lists.
type MCPToken struct {
	ID         uuid.UUID      `json:"id"`
	Name       string         `json:"name"`
	UserID     uuid.UUID      `json:"userId"`
	UserName   string         `json:"userName"`
	UserRole   Role           `json:"userRole"`
	Scope      MCPScope       `json:"scope"`
	Prefix     string         `json:"prefix"`
	AllowedIPs []netip.Prefix `json:"allowedIps"`
	CreatedBy  *uuid.UUID     `json:"createdBy"`
	CreatedAt  time.Time      `json:"createdAt"`
	ExpiresAt  *time.Time     `json:"expiresAt"`
	LastUsedAt *time.Time     `json:"lastUsedAt"`
	LastUsedIP *string        `json:"lastUsedIp"`
	RevokedAt  *time.Time     `json:"revokedAt"`
}
