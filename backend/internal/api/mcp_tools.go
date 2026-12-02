package api

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/service"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

type mcpTool struct {
	Name        string
	Description string
	Write       bool
	Schema      map[string]any
	Run         func(ctx context.Context, s *Server, a service.Actor, args json.RawMessage) (any, error)
}

// ── schema helpers ───────────────────────────────────────────

type props map[string]any

func object(p props, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": p, "additionalProperties": false}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func id(desc string) map[string]any {
	return map[string]any{"type": "string", "format": "uuid", "description": desc}
}
func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

const dateDesc = "date YYYY-MM-DD or ISO 8601 date-time"

// args decodes the tool arguments; unknown fields are refused so a typo
// never silently drops a value.
func args[T any](raw json.RawMessage) (T, error) {
	var v T
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return v, nil
}

func (s *Server) mcpTime(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", v, s.cfg.Location); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", v, s.cfg.Location); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("%w: bad date %q", errBadRequest, v)
}

func list(v string) []string {
	if v == "" {
		return nil
	}
	return []string{v}
}

// ── tools ────────────────────────────────────────────────────

var mcpTools = []mcpTool{
	{
		Name: "whoami", Description: "The user this token acts as, its role, permissions and the token scope.",
		Schema: object(props{}),
		Run: func(ctx context.Context, s *Server, a service.Actor, _ json.RawMessage) (any, error) {
			return map[string]any{"user": a.User, "permissions": domain.Permissions(a.User.Role)}, nil
		},
	},
	{
		Name: "dashboard", Description: "Today's dashboard: occupancy, bookings, pending requests, open tasks, balances.",
		Schema: object(props{"buildingId": id("limit to one building")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				BuildingID *uuid.UUID `json:"buildingId"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.Dashboard(ctx, a, in.BuildingID)
		},
	},
	{
		Name: "report", Description: "Activity and revenue report between two dates.",
		Schema: object(props{"from": str(dateDesc), "to": str(dateDesc)}, "from", "to"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct{ From, To string }](raw)
			if err != nil {
				return nil, err
			}
			from, err := s.mcpTime(in.From)
			if err != nil {
				return nil, err
			}
			to, err := s.mcpTime(in.To)
			if err != nil {
				return nil, err
			}
			return s.svc.Report(ctx, a, from, to)
		},
	},
	{
		Name: "list_requests", Description: "Booking requests submitted by coordinators and users, newest first.",
		Schema: object(props{"status": enum("filter by status", "pending", "approved", "rejected", "cancelled"), "limit": integer("max rows, default 100")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				Status string `json:"status"`
				Limit  int    `json:"limit"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.ListRequests(ctx, a, store.RequestFilter{Status: in.Status, Limit: min(max(in.Limit, 0), 500)})
		},
	},
	{
		Name: "analyze_requests", Description: "Analysis of booking requests: counts by status and room, pending requests oldest first with hours waiting and quoted value, and requests starting within 7 days still pending.",
		Schema: object(props{}),
		Run: func(ctx context.Context, s *Server, a service.Actor, _ json.RawMessage) (any, error) {
			all, err := s.svc.ListRequests(ctx, a, store.RequestFilter{Limit: 500})
			if err != nil {
				return nil, err
			}
			return analyzeRequests(all, time.Now()), nil
		},
	},
	{
		Name: "review_request", Write: true,
		Description: "Approve (creates the booking) or reject a pending booking request.",
		Schema: object(props{"id": id("request id"), "approve": boolean("true approves, false rejects"),
			"finalPrice": num("price to charge, defaults to the quote"), "rejectionReason": str("required when rejecting; sent to the requester"),
			"internalNotes": str("office-only note"), "coordinatorId": id("coordinator in charge of the booking")}, "id", "approve"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				ID uuid.UUID `json:"id"`
				service.ReviewDecision
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.ReviewRequest(ctx, a, in.ID, in.ReviewDecision)
		},
	},
	{
		Name: "list_bookings", Description: "Bookings in a period (calendar), with price, paid amount and balance.",
		Schema: object(props{"from": str(dateDesc), "to": str(dateDesc), "status": enum("filter", "pending", "confirmed", "cancelled"),
			"search": str("text in title or customer"), "roomId": id("one room"), "customerId": id("one customer"), "onlyWithBalance": boolean("only bookings still owing money")}, "from", "to"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				From, To, Status, Search string
				RoomID                   *uuid.UUID `json:"roomId"`
				CustomerID               *uuid.UUID `json:"customerId"`
				OnlyWithBalance          bool       `json:"onlyWithBalance"`
			}](raw)
			if err != nil {
				return nil, err
			}
			from, err := s.mcpTime(in.From)
			if err != nil {
				return nil, err
			}
			to, err := s.mcpTime(in.To)
			if err != nil {
				return nil, err
			}
			f := store.BookingFilter{From: from, To: to, Statuses: list(in.Status), Search: in.Search, CustomerID: in.CustomerID, OnlyWithBalance: in.OnlyWithBalance}
			if in.RoomID != nil {
				f.RoomIDs = []uuid.UUID{*in.RoomID}
			}
			return s.svc.ListBookings(ctx, a, f)
		},
	},
	{
		Name: "get_booking", Description: "One booking with all its details.",
		Schema: object(props{"id": id("booking id")}, "id"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				ID uuid.UUID `json:"id"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.GetBooking(ctx, a, in.ID)
		},
	},
	{
		Name: "search_availability", Description: "Rooms free on a date, optionally in an HH:MM window, with a minimum capacity.",
		Schema: object(props{"date": str("YYYY-MM-DD"), "from": str("HH:MM"), "to": str("HH:MM"), "minCapacity": integer("people"), "kind": str("room kind, e.g. event_hall")}, "date"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			if err := a.Require(domain.ActViewAvailability); err != nil {
				return nil, err
			}
			in, err := args[struct {
				Date, From, To, Kind string
				MinCapacity          int `json:"minCapacity"`
			}](raw)
			if err != nil {
				return nil, err
			}
			day, err := s.mcpTime(in.Date)
			if err != nil {
				return nil, err
			}
			return s.svc.SearchAvailability(ctx, service.AvailabilityQuery{Date: day, From: in.From, To: in.To, MinCapacity: in.MinCapacity, Kind: in.Kind})
		},
	},
	{
		Name: "create_booking", Write: true,
		Description: "Create a booking. The price is quoted automatically when omitted. Fails with the conflicts when the room is taken.",
		Schema: object(props{"roomId": id("room"), "title": str("title"), "type": enum("booking type", "activity", "rental", "internal", "maintenance", "closed"),
			"status": enum("default confirmed", "pending", "confirmed"), "startsAt": str("ISO 8601 date-time"), "endsAt": str("ISO 8601 date-time"),
			"customerId": id("customer (rentals)"), "coordinatorId": id("coordinator in charge"), "attendees": integer("people"),
			"price": num("price override"), "notes": str("notes")}, "roomId", "title", "type", "startsAt", "endsAt"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				RoomID        uuid.UUID `json:"roomId"`
				Title, Notes  string
				Type          string     `json:"type"`
				Status        string     `json:"status"`
				StartsAt      string     `json:"startsAt"`
				EndsAt        string     `json:"endsAt"`
				CustomerID    *uuid.UUID `json:"customerId"`
				CoordinatorID *uuid.UUID `json:"coordinatorId"`
				Attendees     int        `json:"attendees"`
				Price         *float64   `json:"price"`
			}](raw)
			if err != nil {
				return nil, err
			}
			start, err := s.mcpTime(in.StartsAt)
			if err != nil {
				return nil, err
			}
			end, err := s.mcpTime(in.EndsAt)
			if err != nil {
				return nil, err
			}
			status := domain.BookingStatus(in.Status)
			if status == "" {
				status = "confirmed"
			}
			return s.svc.CreateBooking(ctx, a, service.BookingInput{RoomID: in.RoomID, Title: in.Title, Type: domain.BookingType(in.Type), Status: status,
				StartsAt: start, EndsAt: end, CustomerID: in.CustomerID, CoordinatorID: in.CoordinatorID, Attendees: in.Attendees, Price: in.Price, Notes: in.Notes})
		},
	},
	{
		Name: "cancel_booking", Write: true, Description: "Cancel a booking, or the whole weekly series.",
		Schema: object(props{"id": id("booking id"), "scope": enum("default one", "one", "series")}, "id"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				ID    uuid.UUID `json:"id"`
				Scope string    `json:"scope"`
			}](raw)
			if err != nil {
				return nil, err
			}
			if err := s.svc.CancelBooking(ctx, a, in.ID, in.Scope); err != nil {
				return nil, err
			}
			return map[string]bool{"cancelled": true}, nil
		},
	},
	{
		Name: "resolve_cancellation", Write: true, Description: "Accept or refuse a coordinator's cancellation request on a booking. On a weekly series, scope series cancels this meeting and every later one.",
		Schema: object(props{"bookingId": id("booking"), "approve": boolean("true cancels the booking"), "note": str("answer sent to the requester"), "scope": enum("default one", "one", "series")}, "bookingId", "approve"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				BookingID uuid.UUID `json:"bookingId"`
				Approve   bool      `json:"approve"`
				Note      string    `json:"note"`
				Scope     string    `json:"scope"`
			}](raw)
			if err != nil {
				return nil, err
			}
			if err := s.svc.ResolveCancellation(ctx, a, in.BookingID, in.Approve, in.Note, in.Scope); err != nil {
				return nil, err
			}
			return map[string]bool{"resolved": true, "cancelled": in.Approve}, nil
		},
	},
	{
		Name: "list_users", Description: "User accounts (coordinators = role coordinator).",
		Schema: object(props{"role": enum("filter", "super_admin", "admin", "coordinator", "staff", "user"), "search": str("name, username or e-mail"), "active": boolean("only active / inactive")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				Role, Search string
				Active       *bool `json:"active"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.ListUsers(ctx, a, store.UserFilter{Role: in.Role, Search: in.Search, Active: in.Active})
		},
	},
	{
		Name: "create_coordinator", Write: true,
		Description: "Create a coordinator (rakaz) account. contract: digital = signing link e-mailed, account opens once signed; scan = signed paper uploaded later; none = active right away (invitation e-mailed).",
		Schema: object(props{"fullName": str("full name"), "email": str("e-mail"), "phone": str("phone"),
			"contract": enum("contract mode", "digital", "scan", "none")}, "fullName", "email", "contract"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[service.CoordinatorInput](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.CreateCoordinator(ctx, a, in)
		},
	},
	{
		Name: "invite_user", Write: true, Description: "Create an account of any role and e-mail its invitation.",
		Schema: object(props{"username": str("3–32 chars: a-z 0-9 . - _"), "email": str("e-mail"), "fullName": str("full name"),
			"role": enum("role", "admin", "coordinator", "staff", "user"), "phone": str("phone")}, "username", "email", "role"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[service.InviteInput](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.InviteUser(ctx, a, in)
		},
	},
	{
		Name: "send_password_reset", Write: true, Description: "E-mail a password reset link to an active user. No password is ever shown.",
		Schema: object(props{"userId": id("user")}, "userId"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				UserID uuid.UUID `json:"userId"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.SendPasswordReset(ctx, a, in.UserID)
		},
	},
	{
		Name: "resend_invitation", Write: true, Description: "Send a new invitation link to an account not activated yet.",
		Schema: object(props{"userId": id("user")}, "userId"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				UserID uuid.UUID `json:"userId"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.ResendInvitation(ctx, a, in.UserID)
		},
	},
	{
		Name: "set_user_active", Write: true, Description: "Enable or disable a user account (disabling signs it out).",
		Schema: object(props{"userId": id("user"), "active": boolean("true enables")}, "userId", "active"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				UserID uuid.UUID `json:"userId"`
				Active bool      `json:"active"`
			}](raw)
			if err != nil {
				return nil, err
			}
			if err := a.Require(domain.ActManageUsers); err != nil {
				return nil, err
			}
			u, err := s.svc.Store().UserByID(ctx, in.UserID)
			if err != nil {
				return nil, err
			}
			return s.svc.SaveUser(ctx, a, u.ID, service.UserInput{Username: u.Username, Email: u.Email, FullName: u.FullName,
				Phone: u.Phone, Role: u.Role, StaffKind: u.StaffKind, IsActive: in.Active})
		},
	},
	{
		Name: "list_contracts", Description: "Coordinator contracts and their signing state.",
		Schema: object(props{"userId": id("one coordinator")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				UserID *uuid.UUID `json:"userId"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.ListContracts(ctx, a, in.UserID)
		},
	},
	{
		Name: "list_customers", Description: "Customers (people and organisations renting rooms).",
		Schema: object(props{"search": str("name, phone or e-mail")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct{ Search string }](raw)
			if err != nil {
				return nil, err
			}
			if err := requireAny(a, domain.ActManageCustomers, domain.ActViewPayments); err != nil {
				return nil, err
			}
			return s.svc.Store().ListCustomers(ctx, in.Search)
		},
	},
	{
		Name: "create_customer", Write: true, Description: "Create a customer.",
		Schema: object(props{"name": str("name"), "kind": enum("default private", "private", "organization", "internal"),
			"contactName": str("contact person"), "phone": str("phone"), "email": str("e-mail"), "notes": str("notes")}, "name"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				Name, Kind, Notes         string
				ContactName, Phone, Email *string
			}](raw)
			if err != nil {
				return nil, err
			}
			if in.Kind == "" {
				in.Kind = "private"
			}
			return s.svc.SaveCustomer(ctx, a, uuid.Nil, store.CustomerInput{Name: in.Name, Kind: in.Kind, ContactName: in.ContactName,
				Phone: in.Phone, Email: in.Email, Notes: in.Notes})
		},
	},
	{
		Name: "list_rooms", Description: "Buildings and rooms with capacity and kind.",
		Schema: object(props{}),
		Run: func(ctx context.Context, s *Server, a service.Actor, _ json.RawMessage) (any, error) {
			if err := a.Require(domain.ActViewCalendar); err != nil {
				return nil, err
			}
			buildings, err := s.svc.Store().ListBuildings(ctx)
			if err != nil {
				return nil, err
			}
			rooms, err := s.svc.Store().ListRooms(ctx, store.RoomFilter{})
			return map[string]any{"buildings": buildings, "rooms": rooms}, err
		},
	},
	{
		Name: "list_payments", Description: "Payments received, newest first.",
		Schema: object(props{"from": str(dateDesc), "to": str(dateDesc), "bookingId": id("one booking"), "limit": integer("max rows")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				From, To  string
				BookingID *uuid.UUID `json:"bookingId"`
				Limit     int        `json:"limit"`
			}](raw)
			if err != nil {
				return nil, err
			}
			from, err := s.mcpTime(in.From)
			if err != nil {
				return nil, err
			}
			to, err := s.mcpTime(in.To)
			if err != nil {
				return nil, err
			}
			return s.svc.ListPayments(ctx, a, store.PaymentFilter{From: from, To: to, BookingID: in.BookingID, Limit: min(max(in.Limit, 0), 500)})
		},
	},
	{
		Name: "payment_summary", Description: "Totals: billed, received, outstanding.",
		Schema: object(props{}),
		Run: func(ctx context.Context, s *Server, a service.Actor, _ json.RawMessage) (any, error) {
			return s.svc.PaymentSummary(ctx, a)
		},
	},
	{
		Name: "balances", Description: "Bookings still owing money, optionally for one customer.",
		Schema: object(props{"customerId": id("customer")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				CustomerID *uuid.UUID `json:"customerId"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.Balances(ctx, a, in.CustomerID)
		},
	},
	{
		Name: "record_payment", Write: true, Description: "Record a payment received for a booking.",
		Schema: object(props{"bookingId": id("booking"), "amount": num("amount in ILS"), "method": enum("method", "bank_transfer", "check", "cash", "credit_card"),
			"reference": str("receipt / transfer reference"), "notes": str("notes")}, "bookingId", "amount", "method"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[service.PaymentInput](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.RecordPayment(ctx, a, in)
		},
	},
	{
		Name: "list_tasks", Description: "Maintenance tasks and reported issues.",
		Schema: object(props{"status": enum("filter", "open", "in_progress", "done", "cancelled")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct{ Status string }](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.ListTasks(ctx, a, store.TaskFilter{Statuses: list(in.Status)})
		},
	},
	{
		Name: "report_issue", Write: true, Description: "Report an issue (repair, supplies, cleaning) to the maintenance team.",
		Schema: object(props{"kind": enum("kind", "repair", "supplies", "cleaning", "other"), "title": str("title"),
			"description": str("details"), "roomId": id("room concerned")}, "kind", "title"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[service.IssueInput](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.ReportIssue(ctx, a, in)
		},
	},
	{
		Name: "assign_task", Write: true, Description: "Assign a task to a staff member, or unassign it (assigneeId omitted).",
		Schema: object(props{"id": id("task"), "assigneeId": id("staff user")}, "id"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				ID         uuid.UUID  `json:"id"`
				AssigneeID *uuid.UUID `json:"assigneeId"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.AssignTask(ctx, a, in.ID, in.AssigneeID)
		},
	},
	{
		Name: "update_task_status", Write: true, Description: "Move a task to another status.",
		Schema: object(props{"id": id("task"), "status": enum("new status", "open", "in_progress", "done", "cancelled"), "note": str("note")}, "id", "status"),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			in, err := args[struct {
				ID     uuid.UUID `json:"id"`
				Status string    `json:"status"`
				Note   string    `json:"note"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.UpdateTaskStatus(ctx, a, in.ID, domain.TaskStatus(in.Status), in.Note)
		},
	},
	{
		Name: "audit_log", Description: "Who did what: users and MCP tokens, newest first.",
		Schema: object(props{"source": enum("filter", "user", "mcp", "system"), "actorId": id("one user"), "entity": str("e.g. booking, user, request, mcp"),
			"limit": integer("max rows, default 100")}),
		Run: func(ctx context.Context, s *Server, a service.Actor, raw json.RawMessage) (any, error) {
			if err := a.Require(domain.ActViewAudit); err != nil {
				return nil, err
			}
			in, err := args[struct {
				Source, Entity string
				ActorID        *uuid.UUID `json:"actorId"`
				Limit          int        `json:"limit"`
			}](raw)
			if err != nil {
				return nil, err
			}
			return s.svc.Store().ListAudit(ctx, store.AuditFilter{Source: in.Source, Entity: in.Entity, ActorID: in.ActorID, Limit: in.Limit})
		},
	},
}

type pendingRequest struct {
	ID           uuid.UUID `json:"id"`
	Number       int64     `json:"number"`
	Title        string    `json:"title"`
	Room         string    `json:"room"`
	Requester    string    `json:"requester"`
	StartsAt     time.Time `json:"startsAt"`
	QuotedPrice  float64   `json:"quotedPrice"`
	HoursWaiting int       `json:"hoursWaiting"`
}

type requestAnalysis struct {
	Total            int                       `json:"total"`
	ByStatus         map[string]int            `json:"byStatus"`
	ByRoom           map[string]map[string]int `json:"byRoom"`
	PendingValue     float64                   `json:"pendingQuotedValue"`
	Pending          []pendingRequest          `json:"pendingOldestFirst"`
	StartingSoon     []pendingRequest          `json:"pendingStartingWithin7Days"`
	ApprovalRate     *float64                  `json:"approvalRate"`
	AvgHoursToReview *float64                  `json:"avgHoursToReview"`
}

func analyzeRequests(all []domain.BookingRequest, now time.Time) requestAnalysis {
	out := requestAnalysis{Total: len(all), ByStatus: map[string]int{}, ByRoom: map[string]map[string]int{},
		Pending: []pendingRequest{}, StartingSoon: []pendingRequest{}}
	var reviewed, approved int
	var reviewHours float64
	for _, r := range all {
		st := string(r.Status)
		out.ByStatus[st]++
		if out.ByRoom[r.RoomName] == nil {
			out.ByRoom[r.RoomName] = map[string]int{}
		}
		out.ByRoom[r.RoomName][st]++
		if r.ReviewedAt != nil && (r.Status == domain.RequestApproved || r.Status == domain.RequestRejected) {
			reviewed++
			reviewHours += r.ReviewedAt.Sub(r.CreatedAt).Hours()
			if r.Status == domain.RequestApproved {
				approved++
			}
		}
		if r.Status != domain.RequestPending {
			continue
		}
		p := pendingRequest{ID: r.ID, Number: r.Number, Title: r.Title, Room: r.RoomName, Requester: r.RequesterName,
			StartsAt: r.StartsAt, QuotedPrice: r.QuotedPrice, HoursWaiting: int(now.Sub(r.CreatedAt).Hours())}
		out.PendingValue += r.QuotedPrice
		out.Pending = append(out.Pending, p)
		if r.StartsAt.After(now) && r.StartsAt.Before(now.Add(7*24*time.Hour)) {
			out.StartingSoon = append(out.StartingSoon, p)
		}
	}
	sort.Slice(out.Pending, func(i, j int) bool { return out.Pending[i].HoursWaiting > out.Pending[j].HoursWaiting })
	sort.Slice(out.StartingSoon, func(i, j int) bool { return out.StartingSoon[i].StartsAt.Before(out.StartingSoon[j].StartsAt) })
	if reviewed > 0 {
		rate := float64(approved) / float64(reviewed)
		avg := reviewHours / float64(reviewed)
		out.ApprovalRate, out.AvgHoursToReview = &rate, &avg
	}
	return out
}
