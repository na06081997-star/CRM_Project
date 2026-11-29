package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/na06081997-star/CRM_Project/backend/internal/domain"
	"github.com/na06081997-star/CRM_Project/backend/internal/realtime"
	"github.com/na06081997-star/CRM_Project/backend/internal/store"
)

type PaymentInput struct {
	BookingID uuid.UUID            `json:"bookingId"`
	Amount    float64              `json:"amount"`
	Method    domain.PaymentMethod `json:"method"`
	Reference string               `json:"reference"`
	PaidAt    *time.Time           `json:"paidAt"`
	Notes     string               `json:"notes"`
}

func (s *Service) ListPayments(ctx context.Context, actor Actor, f store.PaymentFilter) ([]domain.Payment, error) {
	if !actor.Can(domain.ActViewPayments) {
		if !actor.Can(domain.ActSubmitRequest) {
			return nil, domain.ErrForbidden
		}
		me := actor.User.ID // own payments only
		f.OwnerUserID, f.CustomerID = &me, nil
	}
	return s.store.ListPayments(ctx, f)
}

func (s *Service) PaymentSummary(ctx context.Context, actor Actor) (store.PaymentSummary, error) {
	if err := actor.Require(domain.ActViewPayments); err != nil {
		return store.PaymentSummary{}, err
	}
	now := s.now().In(s.loc)
	return s.store.PaymentSummary(ctx, time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, s.loc))
}

// Billing lists charged bookings by payment state (paid / partial / unpaid / open).
func (s *Service) Billing(ctx context.Context, actor Actor, f store.BookingFilter) ([]domain.Booking, error) {
	if err := actor.Require(domain.ActViewPayments); err != nil {
		return nil, err
	}
	switch f.Payment {
	case "", "all":
		f.Payment = "any"
	case "paid", "partial", "unpaid", "open":
	default:
		v := domain.NewValidation()
		v.Add("payment", "סינון לא תקין")
		return nil, v
	}
	return s.store.ListBookings(ctx, f)
}

// Balances lists bookings that still have money due.
func (s *Service) Balances(ctx context.Context, actor Actor, customerID *uuid.UUID) ([]domain.Booking, error) {
	f := store.BookingFilter{OnlyWithBalance: true, CustomerID: customerID}
	if !actor.Can(domain.ActViewPayments) {
		if !actor.Can(domain.ActSubmitRequest) {
			return nil, domain.ErrForbidden
		}
		me := actor.User.ID
		f.OwnerUserID, f.CustomerID = &me, nil
	}
	list, err := s.store.ListBookings(ctx, f)
	if err == nil && !actor.Can(domain.ActManageBookings) {
		for i := range list {
			list[i].InternalNotes = ""
		}
	}
	return list, err
}

func (s *Service) RecordPayment(ctx context.Context, actor Actor, in PaymentInput) (domain.Payment, error) {
	if err := actor.Require(domain.ActManagePayments); err != nil {
		return domain.Payment{}, err
	}
	v := domain.NewValidation()
	if in.Amount <= 0 {
		v.Add("amount", "הסכום חייב להיות חיובי")
	}
	if !in.Method.Valid() {
		v.Add("method", "יש לבחור אמצעי תשלום")
	}
	if in.Method == domain.PayCheck && strings.TrimSpace(in.Reference) == "" {
		v.Add("reference", "יש להזין מספר צ׳ק")
	}
	if err := v.OrNil(); err != nil {
		return domain.Payment{}, err
	}

	var p domain.Payment
	var booking domain.Booking
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		b, err := tx.BookingByID(ctx, in.BookingID)
		booking = b
		if err != nil {
			return err
		}
		if b.Status == domain.StatusCancelled || b.Status == domain.StatusRejected {
			v.Add("bookingId", "לא ניתן לרשום תשלום על הזמנה מבוטלת")
			return v
		}
		if in.Amount > b.Balance()+0.001 {
			v.Add("amount", fmt.Sprintf("הסכום גבוה מהיתרה לתשלום (₪%.2f)", b.Balance()))
			return v
		}
		paidAt := s.now()
		if in.PaidAt != nil {
			paidAt = *in.PaidAt
		}
		p, err = tx.CreatePayment(ctx, domain.Payment{
			BookingID: b.ID, Amount: in.Amount, Method: in.Method, Reference: strings.TrimSpace(in.Reference),
			PaidAt: paidAt, Notes: in.Notes, RecordedBy: actor.ID(),
		})
		return err
	})
	if err != nil {
		return domain.Payment{}, err
	}
	s.audit(ctx, actor, "payment", p.ID, "create", map[string]any{"bookingId": p.BookingID, "amount": p.Amount, "method": p.Method, "reference": p.Reference})
	s.emit(ctx, EvPaymentChanged, map[string]any{"action": "created", "bookingId": p.BookingID}, realtime.TopicStaff)
	s.notifyPaymentReceived(ctx, booking, p)
	return p, nil
}

func (s *Service) DeletePayment(ctx context.Context, actor Actor, id uuid.UUID) error {
	if err := actor.Require(domain.ActManagePayments); err != nil {
		return err
	}
	p, err := s.store.DeletePayment(ctx, id)
	if err != nil {
		return err
	}
	s.audit(ctx, actor, "payment", id, "delete", map[string]any{"bookingId": p.BookingID, "amount": p.Amount, "method": p.Method})
	s.emit(ctx, EvPaymentChanged, map[string]any{"action": "deleted", "bookingId": p.BookingID}, realtime.TopicStaff)
	return nil
}
