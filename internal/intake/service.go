// Package intake implements the assessment funnel. The visitor fills the intake
// entirely client-side (answers live in the browser until the end); Submit then
// sends the whole intake in one shot — which creates the patient account + case
// (awaiting_payment) and logs them in — and Checkout records the chosen plan and
// moves the case into the doctor's review queue. No server-side draft, no flag
// engine: a physician reviews the raw answers and prescribes. GLP-1 only.
package intake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/attribution"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/cases"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/leads"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/meta"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/patients"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/payments"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pricing"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/subscriptions"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/user"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const treatmentTypeGLP1 = "glp1"

// SessionIssuer mints an access token for the auto-login session cookie. Wired to
// the auth JWT provider in the container (interface segregation — no auth import).
type SessionIssuer interface {
	IssueAccessToken(userID, email, role string) (token string, expiresIn int64, err error)
}

// Transactor runs a set of writes in one transaction. Wired to txn.Transactor.
type Transactor interface {
	RunInTx(ctx context.Context, fn func(pgx.Tx) error) error
}

// SubmitResult carries the freshly-provisioned account + case + the session token
// the handler drops into the auto-login cookie.
type SubmitResult struct {
	User        *domain.User
	Case        *domain.Case
	AccessToken string
	ExpiresIn   int64
}

// CheckoutResult carries the Stripe client secret the browser confirms the first
// charge with. The case advances to review only after the payment webhook fires.
type CheckoutResult struct {
	ClientSecret string
	CaseID       uuid.UUID
}

// MetaSignals are the ad-tracking identifiers resolved in the browser: fbc/fbp
// from the browser, IP/UA from the request. Used to write meta_attribution and fire
// InitiateCheckout. All optional — checkout works without any of them.
type MetaSignals struct {
	Fbc             *string
	Fbp             *string
	ClientIP        string
	ClientUserAgent string
}

// MyCase is the patient portal's view of their own case + intake.
type MyCase struct {
	Case    *domain.Case
	Intake  *domain.Intake
	Patient *domain.Patient
	// GoalWeightLb is parsed from the intake answers (nil if unset).
	GoalWeightLb *float64
}

type Service interface {
	CheckEmail(ctx context.Context, email, firstName string) (available bool, err error)
	// Disqualify marks a mid-funnel lead permanently ineligible after a client-side
	// hard stop (MTC/MEN2 or a prior GLP-1 allergic reaction) so win-back skips it.
	Disqualify(ctx context.Context, email, reason string) error
	Submit(ctx context.Context, answers json.RawMessage, attr *attribution.UserAttributionInput, sig MetaSignals) (*SubmitResult, error)
	UpdateIntake(ctx context.Context, userID uuid.UUID, answers json.RawMessage) (*domain.Case, error)
	CompleteCheckout(ctx context.Context, userID uuid.UUID, product domain.Product, plan domain.Plan, addr domain.ShippingAddress, priorityReview, shippingProtection bool, sig MetaSignals) (*CheckoutResult, error)
	// ListPrices returns the public, server-owned prices for the checkout display.
	ListPrices(ctx context.Context) ([]*domain.PlanPrice, error)
	GetMyCase(ctx context.Context, userID uuid.UUID) (*MyCase, error)
	GetMySubscription(ctx context.Context, userID uuid.UUID) (*domain.Subscription, error)
	GetMyPrescription(ctx context.Context, userID uuid.UUID) (*domain.Prescription, error)
	GetMyShipment(ctx context.Context, userID uuid.UUID) (*ShipmentView, error)
	GetMyShipments(ctx context.Context, userID uuid.UUID) ([]domain.PatientOrder, error)
	ConfirmDelivery(ctx context.Context, userID, orderID uuid.UUID) (*domain.PharmacyOrder, error)
	// SendDeliveryFallback is the ticker job for patients who never confirm.
	SendDeliveryFallback(ctx context.Context) error
	GetMyBillingHistory(ctx context.Context, userID uuid.UUID) (*BillingHistoryView, error)
	GetMyShippingAddress(ctx context.Context, userID uuid.UUID) (*domain.Patient, error)
	UpdateMyShippingAddress(ctx context.Context, userID uuid.UUID, p ShippingAddressParams) (*domain.Patient, error)
	UpdateMyProfile(ctx context.Context, userID uuid.UUID, firstName, lastName string) (*domain.Patient, error)
	GetMyCases(ctx context.Context, userID uuid.UUID) ([]PatientCaseView, error)
	GetMyCaseDetail(ctx context.Context, userID, caseID uuid.UUID) (*PatientCaseDetailView, error)
	// AnswerInfoRequest records the patient's answer to the physician's open
	// request-info question and sends the case back to the review queue.
	AnswerInfoRequest(ctx context.Context, userID, caseID uuid.UUID, answer string) (*domain.Case, error)
}

// PhysicianLookup resolves the reviewing physician's display identity for the
// patient's case views. Wired to physicians.Repository (interface segregation).
type PhysicianLookup interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Physician, error)
}

// PatientCaseView is one of the patient's cases plus the assigned physician's
// display name (nil until a physician has claimed/decided the case).
type PatientCaseView struct {
	Case                 *domain.Case
	PhysicianName        *string
	PhysicianCredentials *string
}

// PatientCaseDetailView adds the intake answers + weight snapshot to a case view.
type PatientCaseDetailView struct {
	PatientCaseView
	Intake        *domain.Intake
	StartWeightLb float64
	GoalWeightLb  *float64
	Notes         []*domain.Message
}

type service struct {
	cases      cases.Repository
	patients   patients.Repository
	users      user.Repository
	subs       subscriptions.Repository
	leads      leads.Repository
	pricing    pricing.Repository
	physicians PhysicianLookup
	sessions   SessionIssuer
	tx         Transactor
	notes      NotesReader
	rx         PrescriptionReader
	orders     PharmacyOrderReader
	billing    PaymentsReader
	mailer     DeliveryNotifier
	now        func() time.Time

	payments        payments.Gateway
	stripeProductID string

	attrib attribution.Repository
	meta   meta.Tracker
}

// NotesReader exposes just the treatment-note lookup the case-detail view needs
// (implemented by messages.Repository).
type NotesReader interface {
	ListNotes(ctx context.Context, patientID uuid.UUID) ([]*domain.Message, error)
}

// PrescriptionReader exposes the latest-prescription lookup the patient plan view
// needs (implemented by prescriptions.Repository).
type PrescriptionReader interface {
	GetLatestByPatientID(ctx context.Context, patientID uuid.UUID) (*domain.Prescription, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Prescription, error)
}

// PharmacyOrderReader exposes the fulfillment lookup the patient shipment view needs
// (implemented by pharmacyorders.Repository).
type PharmacyOrderReader interface {
	GetByPrescriptionID(ctx context.Context, prescriptionID uuid.UUID) (*domain.PharmacyOrder, error)
	ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]domain.PatientOrder, error)
	// ConfirmDelivered / ClaimDeliveryEmail back the portal's "has it arrived?" prompt.
	ConfirmDelivered(ctx context.Context, orderID, patientID uuid.UUID) (*domain.PharmacyOrder, error)
	ClaimDeliveryEmail(ctx context.Context, orderID uuid.UUID) (*domain.PharmacyOrder, error)
	ListAwaitingDeliveryEmail(ctx context.Context, afterDays, limit int) ([]domain.PharmacyOrder, error)
}

// DeliveryNotifier emails the first-injection guidance once a box has arrived.
type DeliveryNotifier interface {
	SendDeliveryConfirmation(ctx context.Context, patient *domain.Patient) error
}

// PaymentsReader exposes the payment-history lookup the billing view needs
// (implemented by billing.Repository).
type PaymentsReader interface {
	ListByPatientID(ctx context.Context, patientID uuid.UUID) ([]domain.Payment, error)
}

// BillingHistoryView is the patient's charge history plus the live subscription
// (which derives the upcoming-charge row).
type BillingHistoryView struct {
	Payments []domain.Payment
	Sub      *domain.Subscription
}

// ShippingAddressParams is the patient-editable slice of the delivery address.
// State is deliberately absent — it drives pharmacy licensing/routing, so a
// state move goes through support.
type ShippingAddressParams struct {
	Street string
	Apt    string
	City   string
	Zip    string
}

// ShipmentView is the patient's current shipment: the fulfillment record plus the
// product/strength from the prescription behind it.
type ShipmentView struct {
	Order        *domain.PharmacyOrder
	Prescription *domain.Prescription
}

func NewService(casesRepo cases.Repository, patientsRepo patients.Repository, usersRepo user.Repository, subsRepo subscriptions.Repository, leadsRepo leads.Repository, pricingRepo pricing.Repository, physicianLookup PhysicianLookup, sessions SessionIssuer, tx Transactor, notesReader NotesReader, pay payments.Gateway, stripeProductID string, attrib attribution.Repository, metaTracker meta.Tracker, rxReader PrescriptionReader, ordersReader PharmacyOrderReader, paymentsReader PaymentsReader, mailer DeliveryNotifier) Service {
	return &service{cases: casesRepo, patients: patientsRepo, users: usersRepo, subs: subsRepo, leads: leadsRepo, pricing: pricingRepo, physicians: physicianLookup, sessions: sessions, tx: tx, notes: notesReader, now: time.Now, payments: pay, stripeProductID: stripeProductID, attrib: attrib, meta: metaTracker, rx: rxReader, orders: ordersReader, billing: paymentsReader, mailer: mailer}
}

// CheckEmail is the screen-1 fail-fast: reports whether an email is still available
// (not yet registered), so a returning customer is sent to log in before filling the
// whole form. Intentionally reveals existence (product choice) — the same check runs
// authoritatively at Submit as the backstop.
func (s *service) CheckEmail(ctx context.Context, email, firstName string) (bool, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return false, domain.ErrValidationFailed
	}
	exists, err := s.users.ExistsByEmail(ctx, email)
	if err != nil {
		return false, err
	}
	// Retargeting capture: record the new email as an open lead. Best-effort — a
	// capture failure must never block the fail-fast the caller is waiting on.
	if !exists {
		var fn *string
		if firstName = strings.TrimSpace(firstName); firstName != "" {
			fn = &firstName
		}
		_ = s.leads.Upsert(ctx, email, fn)
	}
	return !exists, nil
}

// Disqualify marks a mid-funnel lead as permanently ineligible after a client-side
// hard stop (MTC/MEN2 or a prior GLP-1 allergic reaction) so win-back retargeting
// never contacts it. Idempotent — only an open lead is affected.
func (s *service) Disqualify(ctx context.Context, email, reason string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return domain.ErrValidationFailed
	}
	return s.leads.MarkDisqualified(ctx, email, reason)
}

// Submit receives the complete client-side intake, provisions the patient account
// + medical record + case (awaiting_payment) in one transaction, and mints an
// auto-login session. A duplicate email is rejected here, before checkout. No flag
// engine — the case goes to a physician for manual review.
func (s *service) Submit(ctx context.Context, rawAnswers json.RawMessage, attr *attribution.UserAttributionInput, sig MetaSignals) (*SubmitResult, error) {
	ans, err := parseAnswers(rawAnswers)
	if err != nil {
		return nil, err
	}
	// `product` is the funnel/router key. With one product this is a single
	// equality; when a 2nd product lands it becomes a registry lookup that also
	// selects that product's answer→column mapping + pharmacy routing.
	if ans.Product != treatmentTypeGLP1 {
		return nil, domain.ErrValidationFailed
	}
	id, ok := ans.toIdentity()
	if !ok {
		return nil, domain.ErrValidationFailed
	}

	exists, err := s.users.ExistsByEmail(ctx, id.Email)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, domain.ErrEmailAlreadyExists
	}

	var createdUser *domain.User
	var createdCase *domain.Case
	var createdPatientID uuid.UUID
	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		u, err := s.users.WithTx(tx).Create(ctx, user.CreateParams{
			Email:              id.Email,
			PasswordHash:       nil, // "not yet secured" — set later via the set-password flow
			Role:               domain.UserRolePatient,
			Status:             domain.UserStatusActive,
			EmailVerified:      true,
			MustChangePassword: false,
			AuthProvider:       domain.AuthProviderEmail,
			FirstName:          &id.FirstName,
			LastName:           &id.LastName,
			Phone:              id.Phone,
			DateOfBirth:        &id.DateOfBirth,
		})
		if err != nil {
			return err
		}

		p, err := s.patients.WithTx(tx).CreatePatient(ctx, patients.CreatePatientParams{
			UserID:      &u.ID,
			FirstName:   id.FirstName,
			LastName:    id.LastName,
			DateOfBirth: id.DateOfBirth,
			SexAtBirth:  id.SexAtBirth,
			Email:       id.Email,
			Phone:       id.Phone,
			ShipState:   id.State,
		})
		if err != nil {
			return err
		}

		intake, err := s.patients.WithTx(tx).CreateDraftIntake(ctx, rawAnswers)
		if err != nil {
			return err
		}
		if _, err := s.patients.WithTx(tx).SetIntakePatient(ctx, intake.ID, p.ID); err != nil {
			return err
		}
		if _, err := s.patients.WithTx(tx).PromoteIntake(ctx, ans.toPromoteParams(intake.ID)); err != nil {
			return err
		}

		c, err := s.cases.WithTx(tx).Create(ctx, cases.CreateParams{
			PatientID:     p.ID,
			IntakeID:      &intake.ID,
			Type:          domain.CaseTypeNew,
			Status:        domain.CaseStatusAwaitingPayment,
			AssignedState: id.State,
			Product:       domain.ProductSemaInjectable, // provisional; molecule confirmed at approval
			Plan:          domain.PlanMonthly,           // provisional; real plan recorded at checkout
			FlagStatus:    domain.FlagStatusNone,
			FlagSnapshot:  []byte("{}"),
			SubmittedAt:   s.now(),
		})
		if err != nil {
			return err
		}

		createdUser = u
		createdCase = c
		createdPatientID = p.ID
		return nil
	})
	if err != nil {
		return nil, err
	}

	// The screen-1 lead (if any) has now converted to a patient. Best-effort.
	_ = s.leads.MarkConverted(ctx, id.Email)

	// First-touch ad attribution. Best-effort — a capture failure must never fail
	// the signup. No PHI in the log line.
	if attr != nil {
		attr.PatientID = createdPatientID
		if err := s.attrib.InsertUserAttribution(ctx, *attr); err != nil {
			log.Printf("intake: user_attribution insert failed patient=%s: %v", createdPatientID, err)
		}
	}

	// Top-of-funnel conversion signal. Best-effort and non-blocking in spirit — a
	// Meta failure must never fail a signup.
	s.recordIntakeForMeta(ctx, createdCase.ID, createdPatientID, id, sig, attr)

	token, expiresIn, err := s.sessions.IssueAccessToken(createdUser.ID.String(), createdUser.Email, string(domain.UserRolePatient))
	if err != nil {
		return nil, err
	}
	return &SubmitResult{User: createdUser, Case: createdCase, AccessToken: token, ExpiresIn: expiresIn}, nil
}

// recordIntakeForMeta fires the Lead CAPI event for a freshly submitted intake.
//
// Gated on fbc — Meta traffic only — for the same reason InitiateCheckout and
// Purchase are. Two things follow from that gate:
//
//  1. Learning phase counts ATTRIBUTED conversions per ad set. A lead with no ad
//     exposure behind it can't teach delivery anything, so sending organic ones
//     buys no optimization and only widens what Meta is handed.
//  2. All three funnel events must share one denominator. If Lead counted every
//     visitor while the checkout events counted only Meta's, the Lead ->
//     InitiateCheckout step would show a cliff that is pure reporting artifact.
//
// Known cost of the gate: a view-through convert (saw the ad, never clicked, came
// back via brand search) has no fbclid and is dropped. Revisit only deliberately.
//
// The payload is commercial-only. Name/email/phone/state are hashed by the client;
// content_name is the literal string "Intake". No product, no molecule, no dose, no
// intake answer ever reaches this function.
func (s *service) recordIntakeForMeta(ctx context.Context, caseID, patientID uuid.UUID, id identity, sig MetaSignals, attr *attribution.UserAttributionInput) {
	fbc := resolveFbc(sig, attr)
	if fbc == "" {
		return // organic — no Meta click, nothing to attribute
	}

	u := meta.UserData{
		Email:           id.Email,
		FirstName:       id.FirstName,
		LastName:        id.LastName,
		State:           id.State,
		ExternalID:      patientID.String(), // same id InitiateCheckout + Purchase use, so Meta links the three
		Fbc:             fbc,
		Fbp:             derefStr(sig.Fbp),
		ClientIP:        sig.ClientIP,
		ClientUserAgent: sig.ClientUserAgent,
	}
	if id.Phone != nil {
		u.Phone = *id.Phone
	}

	if err := s.meta.Track(ctx, meta.Event{
		Name:    meta.EventLead,
		EventID: caseID.String(), // stable per intake, so a retry can't double-count
		User:    u,
		Custom:  meta.CustomData{ContentName: "Intake"},
	}); err != nil {
		log.Printf("intake: Lead capi failed case=%s: %v", caseID, err)
		return
	}
	log.Printf("intake: Lead capi sent case=%s fbp=%t", caseID, sig.Fbp != nil)
}

// resolveFbc prefers the browser-resolved _fbc cookie and falls back to synthesizing
// one from the first-touch fbclid — the same rescue the Purchase webhook uses. Never
// fabricated: an empty result means no Meta click was ever seen.
func resolveFbc(sig MetaSignals, attr *attribution.UserAttributionInput) string {
	if sig.Fbc != nil && *sig.Fbc != "" {
		return *sig.Fbc
	}
	if attr != nil && attr.Fbclid != nil && *attr.Fbclid != "" {
		return fmt.Sprintf("fb.1.%d.%s", attr.LandingAt.UnixMilli(), *attr.Fbclid)
	}
	return ""
}

// UpdateIntake lets a patient edit their intake before paying: it re-writes the
// identity + answers of their existing awaiting_payment case (found by session, not
// email — email is immutable here). Once paid (case in the review queue) it's locked.
func (s *service) UpdateIntake(ctx context.Context, userID uuid.UUID, rawAnswers json.RawMessage) (*domain.Case, error) {
	ans, err := parseAnswers(rawAnswers)
	if err != nil {
		return nil, err
	}
	if ans.Product != treatmentTypeGLP1 {
		return nil, domain.ErrValidationFailed
	}
	id, ok := ans.toIdentity()
	if !ok {
		return nil, domain.ErrValidationFailed
	}

	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	c, err := s.cases.GetByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	// Editable before payment (awaiting_payment), or when answering a physician's request for
	// more info (awaiting_info) — that resubmit re-queues the case. Locked once approved/rejected.
	if c.Status != domain.CaseStatusAwaitingPayment && c.Status != domain.CaseStatusAwaitingInfo {
		return nil, domain.ErrCaseAlreadyDecided
	}
	if c.IntakeID == nil {
		return nil, domain.ErrIntakeNotFound
	}

	updated := c
	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		if _, err := s.users.WithTx(tx).Update(ctx, userID, user.UpdateParams{
			FirstName:   &id.FirstName,
			LastName:    &id.LastName,
			Phone:       id.Phone,
			DateOfBirth: &id.DateOfBirth,
		}); err != nil {
			return err
		}
		if _, err := s.patients.WithTx(tx).UpdatePatient(ctx, patients.UpdatePatientParams{
			PatientID:   patient.ID,
			FirstName:   id.FirstName,
			LastName:    id.LastName,
			DateOfBirth: id.DateOfBirth,
			SexAtBirth:  id.SexAtBirth,
			Phone:       id.Phone,
			ShipState:   id.State,
		}); err != nil {
			return err
		}
		if _, err := s.patients.WithTx(tx).UpdateIntakeAnswers(ctx, *c.IntakeID, rawAnswers); err != nil {
			return err
		}
		if _, err := s.patients.WithTx(tx).PromoteIntake(ctx, ans.toPromoteParams(*c.IntakeID)); err != nil {
			return err
		}
		if id.State != c.AssignedState {
			u, err := s.cases.WithTx(tx).UpdateAssignedState(ctx, c.ID, id.State)
			if err != nil {
				return err
			}
			updated = u
		}
		// Answering a request-for-info sends the case back into the review queue (same
		// physician, via the sticky claim that was set when they requested the info).
		if c.Status == domain.CaseStatusAwaitingInfo {
			u, err := s.cases.WithTx(tx).Requeue(ctx, c.ID)
			if err != nil {
				return err
			}
			updated = u
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// CompleteCheckout is the (Stripe-stubbed) payment-success handler. The patient is
// already provisioned + logged in from Submit, so this just records the chosen plan
// (as a subscription) and moves their awaiting_payment case into the review queue.
// Server-owned one-time add-on fees, added to the first invoice when the patient
// opts in. Never taken from the client. priorityReview = "front of the line";
// shippingProtection = shipping insurance.
const (
	priorityReviewFeeCents     = domain.PriorityReviewFeeCents
	shippingProtectionFeeCents = domain.ShippingProtectionFeeCents
)

func (s *service) CompleteCheckout(ctx context.Context, userID uuid.UUID, product domain.Product, plan domain.Plan, addr domain.ShippingAddress, priorityReview, shippingProtection bool, sig MetaSignals) (*CheckoutResult, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	c, err := s.cases.GetByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CaseStatusAwaitingPayment {
		return nil, domain.ErrValidationFailed
	}

	// Server-owned price: the amount we bill comes from plan_prices, never the client.
	price, err := s.pricing.GetPrice(ctx, product, plan)
	if err != nil {
		return nil, err
	}

	// Reuse the patient's Stripe customer across subscriptions if one exists.
	var existingCustomer string
	if existing, err := s.subs.GetByPatientID(ctx, patient.ID); err == nil && existing.StripeCustomerID != nil {
		existingCustomer = *existing.StripeCustomerID
	}
	customerID, err := s.payments.EnsureCustomer(ctx, payments.CustomerParams{
		ExistingID: existingCustomer,
		Email:      patient.Email,
		Name:       strings.TrimSpace(patient.FirstName + " " + patient.LastName),
		PatientID:  patient.ID.String(),
	})
	if err != nil {
		return nil, err
	}

	// Charge at checkout: create the subscription in default_incomplete mode so Stripe
	// generates the first invoice's PaymentIntent, which the browser confirms (the
	// upfront charge). One-time add-ons ride on that first invoice. The case advances
	// to review once the invoice.paid webhook confirms the charge — not here, and not
	// from the browser. A doctor reject refunds the price minus the doctor fee.
	priorityStr := "false"
	if priorityReview {
		priorityStr = "true"
	}
	protectionStr := "false"
	if shippingProtection {
		protectionStr = "true"
	}
	addonCents := 0
	if priorityReview {
		addonCents += priorityReviewFeeCents
	}
	if shippingProtection {
		addonCents += shippingProtectionFeeCents
	}
	sub, err := s.payments.CreateSubscription(ctx, payments.SubscriptionParams{
		CustomerID:        customerID,
		AmountCents:       price.PriceCents,
		IntervalMonths:    planIntervalMonths(plan),
		ProductID:         s.stripeProductID,
		OneTimeAddonCents: addonCents,
		// Key ties to the case + price-affecting params: a genuine retry returns the
		// same subscription; a changed plan/add-on gets a fresh one.
		IdempotencyKey: "checkout_" + c.ID.String() + "_" + string(product) + "_" + string(plan) + "_" + priorityStr + "_" + protectionStr,
		Metadata: map[string]string{
			"case_id":             c.ID.String(),
			"patient_id":          patient.ID.String(),
			"product":             string(product),
			"plan":                string(plan),
			"priority_review":     priorityStr,
			"shipping_protection": protectionStr,
		},
	})
	if err != nil {
		return nil, err
	}

	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		caseID := c.ID
		// Capture the delivery address if the client sent one. Never blank an
		// existing ship_state (routing depends on it) when state is omitted.
		if addr.Street != "" {
			state := addr.State
			if state == "" {
				state = patient.ShipState
			}
			if _, err := s.patients.WithTx(tx).UpdateShippingAddress(ctx, patients.UpdateShippingAddressParams{
				PatientID: patient.ID,
				Street:    addr.Street,
				Apt:       addr.Apt,
				City:      addr.City,
				State:     state,
				Zip:       addr.Zip,
			}); err != nil {
				return err
			}
		}
		stripeSubID := sub.SubscriptionID
		// A retry replays the same subscription (idempotency key) — don't record a
		// duplicate pending row for it.
		if existing, err := s.subs.WithTx(tx).GetByStripeSubscriptionID(ctx, stripeSubID); err == nil && existing != nil {
			return nil
		}
		piID := sub.PaymentIntentID
		_, err := s.subs.WithTx(tx).Create(ctx, subscriptions.CreateParams{
			PatientID:             patient.ID,
			CaseID:                &caseID,
			Plan:                  plan,
			Status:                domain.SubscriptionStatusPending,
			Product:               product,
			AmountCents:           price.PriceCents,
			DoctorFeeCents:        price.DoctorFeeCents,
			StripeCustomerID:      &customerID,
			StripeSubscriptionID:  &stripeSubID,
			StripePaymentIntentID: &piID,
			PriorityReview:        priorityReview,
			ShippingProtection:    shippingProtection,
		})
		return err
	})
	if err != nil {
		return nil, err
	}

	// Meta ad-attribution — best-effort, never blocks checkout. Fire InitiateCheckout
	// now; the Purchase event fires from invoice.paid, keyed by this payment-intent id.
	s.recordCheckoutForMeta(ctx, patient, price, sub.PaymentIntentID, addr, sig)

	return &CheckoutResult{ClientSecret: sub.ClientSecret, CaseID: c.ID}, nil
}

// planIntervalMonths maps a plan to its Stripe billing cycle length (months).
func planIntervalMonths(p domain.Plan) int {
	switch p {
	case domain.PlanThreeMonth:
		return 3
	case domain.PlanSixMonth:
		return 6
	case domain.PlanTwelveMonth:
		return 12
	default:
		return 1
	}
}

// recordCheckoutForMeta writes the per-checkout meta_attribution row (so the later
// webhook can find fbc/fbp/IP/UA by payment-intent id) and fires the InitiateCheckout
// CAPI event. No-ops harmlessly when conversions are off or fbc is absent.
func (s *service) recordCheckoutForMeta(ctx context.Context, patient *domain.Patient, price *domain.PlanPrice, piID string, addr domain.ShippingAddress, sig MetaSignals) {
	if sig.Fbc == nil || *sig.Fbc == "" || piID == "" {
		return // nothing to attribute
	}
	var ip, ua *string
	if sig.ClientIP != "" {
		ip = &sig.ClientIP
	}
	if sig.ClientUserAgent != "" {
		ua = &sig.ClientUserAgent
	}
	if err := s.attrib.InsertMetaAttribution(ctx, attribution.MetaAttributionInput{
		PaymentIntentID: piID,
		PatientID:       patient.ID,
		Fbc:             *sig.Fbc,
		Fbp:             sig.Fbp,
		ClientIP:        ip,
		ClientUserAgent: ua,
	}); err != nil {
		log.Printf("checkout: meta_attribution insert failed pi=%s: %v", piID, err)
	}

	if err := s.meta.Track(ctx, meta.Event{
		Name:    meta.EventInitiateCheckout,
		EventID: piID,
		User:    metaUserData(patient, addr, sig),
		Custom: meta.CustomData{
			Value:       float64(price.PriceCents) / 100,
			Currency:    "usd",
			ContentName: derefStr(price.PlanName),
			OrderID:     piID,
		},
	}); err != nil {
		log.Printf("checkout: InitiateCheckout capi failed pi=%s: %v", piID, err)
	}
}

// metaUserData builds the CAPI user_data from the patient + fresh session signals.
// Geo comes from the checkout shipping address (falls back to the patient's state).
func metaUserData(patient *domain.Patient, addr domain.ShippingAddress, sig MetaSignals) meta.UserData {
	state := addr.State
	if state == "" {
		state = patient.ShipState
	}
	u := meta.UserData{
		Email:           patient.Email,
		FirstName:       patient.FirstName,
		LastName:        patient.LastName,
		City:            addr.City,
		State:           state,
		Zip:             addr.Zip,
		ExternalID:      patient.ID.String(),
		ClientIP:        sig.ClientIP,
		ClientUserAgent: sig.ClientUserAgent,
	}
	if patient.Phone != nil {
		u.Phone = *patient.Phone
	}
	if sig.Fbc != nil {
		u.Fbc = *sig.Fbc
	}
	if sig.Fbp != nil {
		u.Fbp = *sig.Fbp
	}
	return u
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *service) ListPrices(ctx context.Context) ([]*domain.PlanPrice, error) {
	return s.pricing.ListPrices(ctx)
}

func (s *service) GetMyCase(ctx context.Context, userID uuid.UUID) (*MyCase, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	c, err := s.cases.GetByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	var intake *domain.Intake
	var goal *float64
	if c.IntakeID != nil {
		intake, err = s.patients.GetIntakeByID(ctx, *c.IntakeID)
		if err != nil {
			return nil, err
		}
		if ans, err := parseAnswers(intake.Answers); err == nil {
			if g := ans.GoalWeightLbs.value(); g > 0 {
				goal = &g
			}
		}
	}
	return &MyCase{Case: c, Intake: intake, Patient: patient, GoalWeightLb: goal}, nil
}

// GetMySubscription returns the logged-in patient's most recent subscription (the
// plan-level purchase). Returns ErrSubscriptionNotFound when the patient hasn't
// checked out yet.
func (s *service) GetMySubscription(ctx context.Context, userID uuid.UUID) (*domain.Subscription, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.subs.GetByPatientID(ctx, patient.ID)
}

// GetMyPrescription returns the logged-in patient's current (most recent) prescription
// for the plan view. ErrPrescriptionNotFound until a physician approves + signs one.
func (s *service) GetMyPrescription(ctx context.Context, userID uuid.UUID) (*domain.Prescription, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.rx.GetLatestByPatientID(ctx, patient.ID)
}

// GetMyShipment returns the patient's current shipment: the fulfillment record for their
// latest prescription. ErrPrescriptionNotFound / ErrPharmacyOrderNotFound → 404 (nothing
// shipping yet). Tracking + fulfillment stay null until the pharmacy pushes an update.
func (s *service) GetMyShipment(ctx context.Context, userID uuid.UUID) (*ShipmentView, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	rx, err := s.rx.GetLatestByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	order, err := s.orders.GetByPrescriptionID(ctx, rx.ID)
	if err != nil {
		return nil, err
	}
	return &ShipmentView{Order: order, Prescription: rx}, nil
}

// GetMyShipments returns every pharmacy order for the patient, newest first
// (the portal's order history).
func (s *service) GetMyShipments(ctx context.Context, userID uuid.UUID) ([]domain.PatientOrder, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.orders.ListByPatientID(ctx, patient.ID)
}

// ConfirmDelivery records the patient's "yes, it arrived" for one order. The
// pharmacy feed ends at carrier pickup, so this is our only delivery signal.
// Scoped to the caller's own patient id, and only valid once the box has shipped —
// an order that isn't theirs (or hasn't shipped) is ErrPharmacyOrderNotFound → 404.
// Repeat confirmations are no-ops: delivered_at is stamped once.
//
// The guidance email is sent separately (claimed via ClaimDeliveryEmail) so it goes
// out exactly once whether the patient confirmed or the fallback job fired.
func (s *service) ConfirmDelivery(ctx context.Context, userID, orderID uuid.UUID) (*domain.PharmacyOrder, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	order, err := s.orders.ConfirmDelivered(ctx, orderID, patient.ID)
	if err != nil {
		return nil, err
	}
	s.notifyDelivered(patient, order)
	return order, nil
}

// notifyDelivered sends the first-injection guidance email. Async/best-effort: the
// delivery is already recorded, so a mail failure must not fail the request.
func (s *service) notifyDelivered(patient *domain.Patient, order *domain.PharmacyOrder) {
	if s.mailer == nil || patient == nil || order == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		// Claim first — returns not-found when the email already went out.
		if _, err := s.orders.ClaimDeliveryEmail(ctx, order.ID); err != nil {
			if !errors.Is(err, domain.ErrPharmacyOrderNotFound) {
				log.Printf("delivery email: claim failed order=%s: %v", order.ID, err)
			}
			return
		}
		if err := s.mailer.SendDeliveryConfirmation(ctx, patient); err != nil {
			log.Printf("delivery email: send failed order=%s: %v", order.ID, err)
		}
	}()
}

// GetMyBillingHistory returns the patient's paid invoices plus the subscription
// that derives the upcoming-charge row. No subscription is not an error — the
// history simply has no upcoming row.
func (s *service) GetMyBillingHistory(ctx context.Context, userID uuid.UUID) (*BillingHistoryView, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	pays, err := s.billing.ListByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	sub, err := s.subs.GetByPatientID(ctx, patient.ID)
	if err != nil {
		if !errors.Is(err, domain.ErrSubscriptionNotFound) {
			return nil, err
		}
		sub = nil
	}
	return &BillingHistoryView{Payments: pays, Sub: sub}, nil
}

// GetMyShippingAddress returns the patient record whose ship_* fields are the
// current delivery address (what the next pharmacy send will use).
func (s *service) GetMyShippingAddress(ctx context.Context, userID uuid.UUID) (*domain.Patient, error) {
	return s.patients.GetPatientByUserID(ctx, userID)
}

// UpdateMyShippingAddress updates the delivery address. The next pharmacy order
// transmit reads the patient row fresh, so the new address applies to the next
// box automatically. State is preserved (support-only change).
func (s *service) UpdateMyShippingAddress(ctx context.Context, userID uuid.UUID, p ShippingAddressParams) (*domain.Patient, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.patients.UpdateShippingAddress(ctx, patients.UpdateShippingAddressParams{
		PatientID: patient.ID,
		Street:    p.Street,
		Apt:       p.Apt,
		City:      p.City,
		State:     patient.ShipState,
		Zip:       p.Zip,
	})
}

// UpdateMyProfile renames the patient in both the clinical record (patients)
// and the auth account (users) atomically, so the portal, prescriptions, and
// emails all agree.
func (s *service) UpdateMyProfile(ctx context.Context, userID uuid.UUID, firstName, lastName string) (*domain.Patient, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	var updated *domain.Patient
	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		p, err := s.patients.WithTx(tx).UpdatePatient(ctx, patients.UpdatePatientParams{
			PatientID:   patient.ID,
			FirstName:   firstName,
			LastName:    lastName,
			DateOfBirth: patient.DateOfBirth,
			SexAtBirth:  patient.SexAtBirth,
			Phone:       patient.Phone,
			ShipState:   patient.ShipState,
		})
		if err != nil {
			return err
		}
		if _, err := s.users.WithTx(tx).Update(ctx, userID, user.UpdateParams{FirstName: &firstName, LastName: &lastName}); err != nil {
			return err
		}
		updated = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// GetMyCases returns the logged-in patient's submitted cases (newest first).
func (s *service) GetMyCases(ctx context.Context, userID uuid.UUID) ([]PatientCaseView, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	list, err := s.cases.ListByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	out := make([]PatientCaseView, 0, len(list))
	for _, c := range list {
		out = append(out, s.caseView(ctx, c))
	}
	return out, nil
}

// GetMyCaseDetail returns one of the patient's own cases with its intake answers
// and weight. GetByIDForPatient enforces ownership (ErrCaseNotFound otherwise).
func (s *service) GetMyCaseDetail(ctx context.Context, userID, caseID uuid.UUID) (*PatientCaseDetailView, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	c, err := s.cases.GetByIDForPatient(ctx, caseID, patient.ID)
	if err != nil {
		return nil, err
	}
	view := &PatientCaseDetailView{PatientCaseView: s.caseView(ctx, c)}
	if s.notes != nil {
		if notes, err := s.notes.ListNotes(ctx, patient.ID); err == nil {
			view.Notes = notes
		}
	}
	if c.IntakeID != nil {
		intake, err := s.patients.GetIntakeByID(ctx, *c.IntakeID)
		if err != nil {
			return nil, err
		}
		view.Intake = intake
		view.StartWeightLb = intake.WeightLb
		if ans, err := parseAnswers(intake.Answers); err == nil {
			if g := ans.GoalWeightLbs.value(); g > 0 {
				view.GoalWeightLb = &g
			}
		}
	}
	return view, nil
}

// AnswerInfoRequest fills the open (last) round of the case's request-info thread
// with the patient's answer and requeues the case to the same physician (sticky
// claim). The repo's guarded UPDATE only matches awaiting_info cases with an open
// question, so a stale or duplicate submit fails cleanly instead of corrupting.
func (s *service) AnswerInfoRequest(ctx context.Context, userID, caseID uuid.UUID, answer string) (*domain.Case, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return nil, domain.ErrValidationFailed
	}
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	// Ownership check: not the patient's case → not found.
	c, err := s.cases.GetByIDForPatient(ctx, caseID, patient.ID)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CaseStatusAwaitingInfo {
		return nil, domain.ErrCaseAlreadyDecided
	}
	// Only the answer keys — the SQL `||` merge must not touch question/asked_at.
	patch, err := json.Marshal(map[string]any{"answer": answer, "answered_at": s.now()})
	if err != nil {
		return nil, err
	}
	return s.cases.AnswerInfoRequest(ctx, c.ID, patch)
}

// caseView resolves the assigned physician's display name for a case (best-effort;
// nil until a physician claims/decides it, so the patient sees "pending").
func (s *service) caseView(ctx context.Context, c *domain.Case) PatientCaseView {
	v := PatientCaseView{Case: c}
	if c.AssignedPhysicianID != nil {
		if phys, err := s.physicians.GetByID(ctx, *c.AssignedPhysicianID); err == nil {
			if name := physicianDisplayName(phys); name != "" {
				v.PhysicianName = &name
			}
			v.PhysicianCredentials = phys.Credentials
		}
	}
	return v
}

func physicianDisplayName(p *domain.Physician) string {
	first, last := "", ""
	if p.FirstName != nil {
		first = *p.FirstName
	}
	if p.LastName != nil {
		last = *p.LastName
	}
	return strings.TrimSpace(first + " " + last)
}
