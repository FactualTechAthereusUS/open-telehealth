package cases

import (
	"context"
	"testing"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/payments"

	"github.com/google/uuid"
)

// fakeGateway records the refund/cancel calls so the money math and idempotency
// key can be asserted without hitting Stripe (the payments.Gateway Strategy slot).
type fakeGateway struct {
	refundPI    string
	refundCents int
	refundKey   string
	refundCalls int
	refundErr   error
	canceledSub string
	cancelCalls int
	cancelErr   error
	createCalls  int
	createParams payments.SubscriptionParams
	createErr    error
}

func (f *fakeGateway) Refund(_ context.Context, pi string, cents int, key string) error {
	f.refundCalls++
	f.refundPI, f.refundCents, f.refundKey = pi, cents, key
	return f.refundErr
}

func (f *fakeGateway) CancelSubscription(_ context.Context, sub string) error {
	f.cancelCalls++
	f.canceledSub = sub
	return f.cancelErr
}

func (f *fakeGateway) CreateSubscription(_ context.Context, p payments.SubscriptionParams) (*payments.SubscriptionResult, error) {
	f.createCalls++
	f.createParams = p
	if f.createErr != nil {
		return nil, f.createErr
	}
	return &payments.SubscriptionResult{SubscriptionID: "sub_new", PaymentIntentID: "pi_new", Status: "active"}, nil
}

// fakeSubs is a one-subscription store standing in for subscriptions.Repository.
type fakeSubs struct {
	sub         *domain.Subscription
	getErr      error
	refundedID  uuid.UUID
	refundedC   int
	markedCalls int
}

func (f *fakeSubs) GetByCaseID(_ context.Context, _ uuid.UUID) (*domain.Subscription, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.sub, nil
}

func (f *fakeSubs) GetByStripeSubscriptionID(_ context.Context, _ string) (*domain.Subscription, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.sub, nil
}

func (f *fakeSubs) MarkRefunded(_ context.Context, id uuid.UUID, cents int) (*domain.Subscription, error) {
	f.markedCalls++
	f.refundedID, f.refundedC = id, cents
	return f.sub, nil
}

func (f *fakeSubs) SetCharged(_ context.Context, _ uuid.UUID, _, _ string) (*domain.Subscription, error) {
	return f.sub, nil
}

func strp(s string) *string { return &s }

func paidSub() *domain.Subscription {
	return &domain.Subscription{
		ID:                    uuid.New(),
		Status:                domain.SubscriptionStatusActive,
		AmountCents:           71100,
		DoctorFeeCents:        3000,
		StripePaymentIntentID: strp("pi_123"),
		StripeSubscriptionID:  strp("sub_123"),
	}
}

// A declined patient gets everything back. Our Refund Policy promises "a full
// refund of all amounts paid" and no page discloses a retained consultation fee,
// so the doctor fee must NOT be withheld -- this test is the guard on that
// promise.
func TestRefundOnReject_RefundsFullAmountIncludingDoctorFee(t *testing.T) {
	gw, subs := &fakeGateway{}, &fakeSubs{sub: paidSub()}
	s := &service{payments: gw, subs: subs}
	caseID := uuid.New()

	if err := s.refundOnReject(context.Background(), caseID); err != nil {
		t.Fatalf("refundOnReject: %v", err)
	}
	if gw.refundCents != 71100 {
		t.Errorf("refund amount = %d, want %d (full amount, doctor fee not withheld)", gw.refundCents, 71100)
	}
	if gw.refundPI != "pi_123" {
		t.Errorf("refund PI = %q, want pi_123", gw.refundPI)
	}
	if gw.refundKey != "refund_"+caseID.String() {
		t.Errorf("idempotency key = %q, want refund_%s", gw.refundKey, caseID)
	}
	if gw.canceledSub != "sub_123" {
		t.Errorf("canceled sub = %q, want sub_123", gw.canceledSub)
	}
	if subs.markedCalls != 1 || subs.refundedC != 71100 {
		t.Errorf("MarkRefunded calls=%d amount=%d, want 1 and %d", subs.markedCalls, subs.refundedC, 71100)
	}
}

func TestRefundOnReject_NoSubscriptionIsNoOp(t *testing.T) {
	gw := &fakeGateway{}
	s := &service{payments: gw, subs: &fakeSubs{getErr: domain.ErrSubscriptionNotFound}}

	if err := s.refundOnReject(context.Background(), uuid.New()); err != nil {
		t.Fatalf("refundOnReject: %v", err)
	}
	if gw.refundCalls != 0 {
		t.Errorf("refund called %d times on an unpaid case, want 0", gw.refundCalls)
	}
}

func TestRefundOnReject_AlreadyRefundedIsNoOp(t *testing.T) {
	gw := &fakeGateway{}
	sub := paidSub()
	sub.Status = domain.SubscriptionStatusRefunded
	s := &service{payments: gw, subs: &fakeSubs{sub: sub}}

	if err := s.refundOnReject(context.Background(), uuid.New()); err != nil {
		t.Fatalf("refundOnReject: %v", err)
	}
	if gw.refundCalls != 0 {
		t.Errorf("refund called %d times on an already-refunded sub, want 0", gw.refundCalls)
	}
}

func TestRefundOnReject_NoPaymentIntentIsNoOp(t *testing.T) {
	gw := &fakeGateway{}
	sub := paidSub()
	sub.StripePaymentIntentID = nil
	s := &service{payments: gw, subs: &fakeSubs{sub: sub}}

	if err := s.refundOnReject(context.Background(), uuid.New()); err != nil {
		t.Fatalf("refundOnReject: %v", err)
	}
	if gw.refundCalls != 0 {
		t.Errorf("refund called with nothing charged, want 0")
	}
}

// The doctor fee is now irrelevant to the refund: whatever it is, the patient
// gets the whole charge back.
func TestRefundOnReject_DoctorFeeDoesNotReduceRefund(t *testing.T) {
	gw := &fakeGateway{}
	sub := paidSub()
	sub.AmountCents = 1000
	sub.DoctorFeeCents = 3000 // fee exceeds the charge -- still refund the charge
	s := &service{payments: gw, subs: &fakeSubs{sub: sub}}

	if err := s.refundOnReject(context.Background(), uuid.New()); err != nil {
		t.Fatalf("refundOnReject: %v", err)
	}
	if gw.refundCents != 1000 {
		t.Errorf("refund amount = %d, want 1000 (full charge, fee ignored)", gw.refundCents)
	}
}

func TestRefundOnReject_CancelFailureDoesNotBlockRefund(t *testing.T) {
	gw := &fakeGateway{cancelErr: context.DeadlineExceeded}
	subs := &fakeSubs{sub: paidSub()}
	s := &service{payments: gw, subs: subs}

	// A failed cancel is best-effort — the refund + mark-refunded still complete.
	if err := s.refundOnReject(context.Background(), uuid.New()); err != nil {
		t.Fatalf("refundOnReject should tolerate cancel failure: %v", err)
	}
	if subs.markedCalls != 1 {
		t.Errorf("MarkRefunded calls=%d, want 1 despite cancel failure", subs.markedCalls)
	}
}
