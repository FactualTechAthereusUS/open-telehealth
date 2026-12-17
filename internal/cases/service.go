package cases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/payments"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacies"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacyorders"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/prescribing"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/prescriptions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// IntakeProvider is the slice of the patients domain the case service needs to
// build a case. Wired to patients.Repository in the container (interface
// segregation — no import cycle).
type IntakeProvider interface {
	GetIntakeByID(ctx context.Context, id uuid.UUID) (*domain.Intake, error)
	GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error)
}

// PhysicianDirectory resolves the reviewing physician from their user id. Wired
// to the physicians service in the container (interface segregation).
type PhysicianDirectory interface {
	LicensedStates(ctx context.Context, userID uuid.UUID) ([]string, error)
	// GetByUserID returns the physician (with active licenses) for a user id,
	// used to authorize a decision and snapshot the prescriber's identifiers.
	GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Physician, error)
}

// Transactor runs a set of writes in one transaction. Wired to txn.Transactor.
type Transactor interface {
	RunInTx(ctx context.Context, fn func(pgx.Tx) error) error
}

// PaymentGateway is the slice of the payments gateway the reject-refund and
// approval-charge paths need. Wired to payments.Gateway in the container.
type PaymentGateway interface {
	Refund(ctx context.Context, paymentIntentID string, amountCents int, idempotencyKey string) error
	CancelSubscription(ctx context.Context, subscriptionID string) error
	// CreateSubscription charges the saved card off-session at approval (see Approve).
	CreateSubscription(ctx context.Context, p payments.SubscriptionParams) (*payments.SubscriptionResult, error)
}

// SubscriptionStore is the slice of the subscriptions repo the reject-refund and
// renewal-reorder paths need: find the paid subscription behind a case (or by its
// Stripe id, for a renewal) and mark it refunded.
type SubscriptionStore interface {
	GetByCaseID(ctx context.Context, caseID uuid.UUID) (*domain.Subscription, error)
	GetByStripeSubscriptionID(ctx context.Context, stripeSubID string) (*domain.Subscription, error)
	MarkRefunded(ctx context.Context, id uuid.UUID, refundAmountCents int) (*domain.Subscription, error)
	SetCharged(ctx context.Context, id uuid.UUID, stripeSubID, paymentIntentID string) (*domain.Subscription, error)
}

// Notifier sends the patient-facing decision emails. Best-effort — wired to the
// messaging service in the container; a nil notifier disables the emails.
type Notifier interface {
	SendPhysicianApproved(ctx context.Context, patient *domain.Patient, physicianName string) error
	SendPhysicianDenied(ctx context.Context, patient *domain.Patient, refundCents int, cardBrand, cardLast4 *string) error
}

// Catalog is the slice of pharmacy reference data the review pre-fill needs.
// Wired to pharmacies.Repository in the container (interface segregation).
type Catalog interface {
	GetCoverage(ctx context.Context) (map[domain.Pharmacy][]string, error)
	GetFormulations(ctx context.Context) (map[domain.Product][]pharmacies.CatalogEntry, error)
	GetDosingLadders(ctx context.Context) (map[domain.Product]map[domain.Pharmacy][]domain.DosingStep, error)
}

type NewCaseInput struct {
	IntakeID uuid.UUID
	Product  domain.Product
	Plan     domain.Plan
	// ServedStates is the set of states with an active licensed physician; nil
	// skips the state-not-served flag.
	ServedStates map[string]bool
	// SubmittedAt / AsOf default to now when zero.
	SubmittedAt time.Time
	AsOf        time.Time
}

// QueueItem is one row of the physician queue, shaped for the queue card.
type QueueItem struct {
	CaseID      uuid.UUID
	PatientName string
	Age         int
	Sex         string
	Product     domain.Product
	BMI         *float64
	State       string
	FlagStatus  domain.FlagStatus
	FlagSummary string
	Type        domain.CaseType
	Status      domain.CaseStatus
	SubmittedAt time.Time
}

type Queue struct {
	Counts QueueCounts
	Items  []QueueItem
}

// ReviewPatient is the identified patient header on the review screen (full name,
// unlike the queue's privacy-masked initial).
type ReviewPatient struct {
	Name  string
	Age   int
	Sex   string
	State string
}

// Eligibility is the GLP-1 qualification summary. Qualifies mirrors the flag
// engine's BMI rule (>=30, or 27-29.9 with a qualifying comorbidity).
type Eligibility struct {
	BMI           float64
	HeightIn      float64
	WeightLb      float64
	Qualifies     bool
	Comorbidities []string
}

// Review is the physician's cockpit for one case: the frozen safety flags, the
// full intake, the eligibility summary, and a freshly-computed suggested Rx. It
// is read-only — nothing here is persisted until the decision endpoints.
type Review struct {
	Case        *domain.Case
	Patient     ReviewPatient
	Eligibility Eligibility
	Flags       []Flag
	Intake      *domain.Intake
	Suggested   *prescribing.SuggestedPrescription
}

// ApproveInput carries the physician's confirmed choices at approval. DoseStepIndex
// overrides the default lowest-rung dose (nil = start dose); used when a prior
// GLP-1 patient starts higher.
type ApproveInput struct {
	DoseStepIndex *int
	// ClinicalDifferenceStatement is the physician's (possibly edited) 503A
	// significant-difference note. Nil or blank falls back to the default.
	ClinicalDifferenceStatement *string
}

// RejectInput is the physician's rejection: a coded reason plus optional free text.
type RejectInput struct {
	ReasonCode domain.RejectReasonCode
	ReasonText *string
	Note       *string
}

// RequestInfoInput sends a case back to the patient for more information.
type RequestInfoInput struct {
	Note *string
}

type Service interface {
	CreateNewCase(ctx context.Context, in NewCaseInput) (*domain.Case, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Case, error)
	GetQueue(ctx context.Context, physicianUserID uuid.UUID, limit, offset int32) (*Queue, error)
	GetReview(ctx context.Context, physicianUserID, caseID uuid.UUID) (*Review, error)
	Approve(ctx context.Context, physicianUserID, caseID uuid.UUID, in ApproveInput) (*domain.Case, *domain.Prescription, error)
	Reject(ctx context.Context, physicianUserID, caseID uuid.UUID, in RejectInput) (*domain.Case, error)
	RequestInfo(ctx context.Context, physicianUserID, caseID uuid.UUID, in RequestInfoInput) (*domain.Case, error)
	// SpawnReorderForRenewal creates the next box when a renewal invoice is paid (called
	// by the Stripe webhook). No-op when the plan/box needs a check-in or the invoice
	// already spawned one.
	SpawnReorderForRenewal(ctx context.Context, stripeSubID, invoiceID string) error
	// ReleaseHeldBox signs + ships the patient's box held awaiting its 90-day check-in.
	// Called by the check-in approval (checkins -> cases, one-way). Own-authorizes the
	// physician against the held case's state. Returns ErrHeldBoxNotFound when the box's
	// renewal payment hasn't landed yet (nothing to release).
	ReleaseHeldBox(ctx context.Context, physicianUserID, patientID uuid.UUID) (*domain.Case, *domain.Prescription, error)
}

type service struct {
	repo            Repository
	intakes         IntakeProvider
	directory       PhysicianDirectory
	catalog         Catalog
	prescriptions   prescriptions.Repository
	pharmacyOrders  pharmacyorders.Repository
	payments        PaymentGateway
	subs            SubscriptionStore
	notifier        Notifier
	tx              Transactor
	stripeProductID string // the one generic Stripe product label for the approval charge
	appEnv          string // APP_ENV; outside "production" the approval charge is skipped when no card is saved
	now             func() time.Time
}

func NewService(repo Repository, intakes IntakeProvider, directory PhysicianDirectory, catalog Catalog, prescriptionsRepo prescriptions.Repository, pharmacyOrdersRepo pharmacyorders.Repository, paymentsGateway PaymentGateway, subs SubscriptionStore, tx Transactor, stripeProductID, appEnv string, notifier Notifier) Service {
	return &service{repo: repo, intakes: intakes, directory: directory, catalog: catalog, prescriptions: prescriptionsRepo, pharmacyOrders: pharmacyOrdersRepo, payments: paymentsGateway, subs: subs, notifier: notifier, tx: tx, stripeProductID: stripeProductID, appEnv: appEnv, now: time.Now}
}

// CreateNewCase loads the submitted intake, runs the safety-flag engine, and
// persists a case stamped with the frozen verdict. This is where the engine fires.
func (s *service) CreateNewCase(ctx context.Context, in NewCaseInput) (*domain.Case, error) {
	intake, err := s.intakes.GetIntakeByID(ctx, in.IntakeID)
	if err != nil {
		return nil, err
	}
	patient, err := s.intakes.GetPatientByID(ctx, intake.PatientID)
	if err != nil {
		return nil, err
	}

	asOf := in.AsOf
	if asOf.IsZero() {
		asOf = s.now()
	}
	submittedAt := in.SubmittedAt
	if submittedAt.IsZero() {
		submittedAt = s.now()
	}

	result := Evaluate(EvalInput{
		Intake:       intake,
		PatientState: patient.ShipState,
		AgeYears:     yearsBetween(patient.DateOfBirth, asOf),
		ServedStates: in.ServedStates,
	})

	snapshot, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}

	intakeID := in.IntakeID
	return s.repo.Create(ctx, CreateParams{
		PatientID:     patient.ID,
		IntakeID:      &intakeID,
		Type:          domain.CaseTypeNew,
		Status:        domain.CaseStatusAwaitingDoctorReview,
		AssignedState: patient.ShipState,
		Product:       in.Product,
		Plan:          in.Plan,
		FlagStatus:    result.Status,
		FlagSnapshot:  snapshot,
		SubmittedAt:   submittedAt,
	})
}

func (s *service) GetByID(ctx context.Context, id uuid.UUID) (*domain.Case, error) {
	return s.repo.GetByID(ctx, id)
}

// GetReview assembles the physician's review of one case: it authorizes the
// physician against the case's state, loads the intake and patient, parses the
// frozen safety flags, and computes the suggested Rx fresh (never stored). A
// physician who is not licensed in the case's state gets ErrCaseNotFound so
// cases in other states are not enumerable.
func (s *service) GetReview(ctx context.Context, physicianUserID, caseID uuid.UUID) (*Review, error) {
	caseObj, err := s.repo.GetByID(ctx, caseID)
	if err != nil {
		return nil, err
	}

	states, err := s.directory.LicensedStates(ctx, physicianUserID)
	if err != nil {
		return nil, err
	}
	if !contains(states, caseObj.AssignedState) {
		return nil, domain.ErrCaseNotFound
	}

	if caseObj.IntakeID == nil {
		return nil, domain.ErrIntakeNotFound
	}
	intake, err := s.intakes.GetIntakeByID(ctx, *caseObj.IntakeID)
	if err != nil {
		return nil, err
	}
	patient, err := s.intakes.GetPatientByID(ctx, caseObj.PatientID)
	if err != nil {
		return nil, err
	}

	review := &Review{
		Case: caseObj,
		Patient: ReviewPatient{
			Name:  patient.FirstName + " " + patient.LastName,
			Age:   yearsBetween(patient.DateOfBirth, s.now()),
			Sex:   patient.SexAtBirth,
			State: caseObj.AssignedState,
		},
		Eligibility: Eligibility{
			BMI:           intake.BMI,
			HeightIn:      intake.HeightIn,
			WeightLb:      intake.WeightLb,
			Qualifies:     evaluateBMI(intake) == nil,
			Comorbidities: intake.Comorbidities,
		},
		Flags:  parseFlags(caseObj.FlagSnapshot),
		Intake: intake,
	}

	suggested, ok, err := s.suggest(ctx, caseObj)
	if err != nil {
		return nil, err
	}
	if ok {
		review.Suggested = &suggested
	}
	return review, nil
}

// suggest computes the pre-filled Rx for a case: it loads pharmacy coverage, the
// product's catalog formulations, and its dose ladders, then routes to a filling
// pharmacy and defaults to the lowest dose. ok=false (with nil error) is the
// business outcome that no pharmacy serves the state or no ladder is configured;
// a non-nil error is an infrastructure failure that must surface as a 500.
func (s *service) suggest(ctx context.Context, c *domain.Case) (prescribing.SuggestedPrescription, bool, error) {
	coverage, err := s.catalog.GetCoverage(ctx)
	if err != nil {
		return prescribing.SuggestedPrescription{}, false, err
	}
	catalog, err := s.catalog.GetFormulations(ctx)
	if err != nil {
		return prescribing.SuggestedPrescription{}, false, err
	}
	laddersAll, err := s.catalog.GetDosingLadders(ctx)
	if err != nil {
		return prescribing.SuggestedPrescription{}, false, err
	}

	entries := catalog[c.Product]
	candidates := make([]prescribing.Formulation, 0, len(entries))
	for _, e := range entries {
		candidates = append(candidates, prescribing.Formulation{
			Pharmacy: e.Pharmacy,
			Carrier:  e.Carrier,
			SKU:      e.SKU,
		})
	}

	targetDaysSupply := domain.DaysSupplyForPlan(c.Plan)

	// A patient already on a GLP-1 (intake glp1_use) skips titration and starts on
	// maintenance; a new patient titrates. Drives which ladder the pre-fill draws from.
	wantMaintenance := false
	if c.IntakeID != nil {
		intake, err := s.intakes.GetIntakeByID(ctx, *c.IntakeID)
		if err != nil {
			return prescribing.SuggestedPrescription{}, false, err
		}
		wantMaintenance = intake.GLP1Use
	}

	suggested, ok := prescribing.Suggest(c.Product, c.AssignedState, targetDaysSupply, wantMaintenance, candidates, coverage, laddersAll[c.Product])
	// A reorder advances the dose to its rung of the ladder (box 2 -> rung 2, ...),
	// clamped to the top; a new case keeps the lowest starting rung.
	if ok && c.Type == domain.CaseTypeReorder && len(suggested.Ladder) > 0 {
		suggested.Dose = suggested.Ladder[reorderDoseIndex(c.BoxSequence, len(suggested.Ladder))]
	}
	return suggested, ok, nil
}

// physicianAttestation is the statement a physician agrees to on approval. It is
// stored verbatim in the e-sign record. PLACEHOLDER — pending medical-director /
// legal sign-off on the exact wording.
const physicianAttestation = "I attest that I have reviewed this patient's intake and clinical information and, in my professional judgment, authorize this prescription."

// clinicalDifferenceStatement is the prescriber's FDA 503A "significant
// difference" note: why this compounded GLP-1 is not "essentially a copy" of the
// commercial product (Ozempic/Mounjaro). LifeFile requires it on compounded drug
// lines in lieu of a diagnosis code. It pre-fills the physician's review box and
// is the server-side fallback if the physician clears the box, so a signed Rx is
// never transmitted without one.
//
// PLACEHOLDER wording — pending the prescriber group's final, prescriber-approved text. The
// added carrier (B6) and the patient-specific dose are the clinical difference.
func clinicalDifferenceStatement(m domain.Molecule, carrier domain.Additive) string {
	drug := "this GLP-1 medication"
	switch m {
	case domain.MoleculeSemaglutide:
		drug = "semaglutide"
	case domain.MoleculeTirzepatide:
		drug = "tirzepatide"
	}
	add := "an additive"
	switch carrier {
	case domain.AdditivePyridoxineB6:
		add = "pyridoxine (vitamin B6)"
	case domain.AdditiveGlycine:
		add = "glycine"
	case domain.AdditiveNiacinamide:
		add = "niacinamide"
	}
	return fmt.Sprintf("This is a compounded formulation of %s with %s, which is not present in the commercially available product. The %s is included to improve tolerability, and the dose is individualized for this patient. This produces a significant clinical difference from the FDA-approved product for this patient.", drug, add, add)
}

// Approve records the physician's approval: it authorizes the physician against
// the case's state, blocks red-flagged cases, builds the prescription from the
// suggested Rx (with an optional dose-step override), signs it (content hash +
// attestation + timestamp), then — in one transaction — persists the prescription
// and marks the case approved, so both land together or neither does.
func (s *service) Approve(ctx context.Context, physicianUserID, caseID uuid.UUID, in ApproveInput) (*domain.Case, *domain.Prescription, error) {
	caseObj, phys, err := s.authorizeDecision(ctx, physicianUserID, caseID)
	if err != nil {
		return nil, nil, err
	}
	if caseObj.FlagStatus == domain.FlagStatusRed {
		return nil, nil, domain.ErrRedFlagLocksApproval
	}

	suggested, ok, err := s.suggest(ctx, caseObj)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, domain.ErrNoEligiblePharmacy
	}

	dose := suggested.Dose
	if in.DoseStepIndex != nil {
		i := *in.DoseStepIndex
		if i < 0 || i >= len(suggested.Ladder) {
			return nil, nil, domain.ErrValidationFailed
		}
		dose = suggested.Ladder[i]
	}

	// lines is the authoritative ordered array (1 for monthly/consolidated tirz, 3
	// for sema Version 1). The flat columns mirror the first (headline) line; the
	// prescription's DaysSupply is the box supply locked from the plan (28 / 84).
	lines := dose.ResolveLines()
	head := lines[0]

	signedAt := s.now()
	doseOption := dose.Label
	clinicalDiff := clinicalDifferenceStatement(suggested.Molecule, suggested.Formulation.Carrier)
	if in.ClinicalDifferenceStatement != nil && strings.TrimSpace(*in.ClinicalDifferenceStatement) != "" {
		clinicalDiff = strings.TrimSpace(*in.ClinicalDifferenceStatement)
	}
	params := prescriptions.CreateParams{
		CaseID:                      caseObj.ID,
		PatientID:                   caseObj.PatientID,
		PhysicianID:                 phys.ID,
		Molecule:                    suggested.Molecule,
		Form:                        "injectable",
		Strength:                    head.Strength,
		Carrier:                     suggested.Formulation.Carrier,
		Sig:                         head.Sig,
		Quantity:                    head.QtyML,
		DaysSupply:                  dose.DaysSupply,
		Refills:                     0,
		Pharmacy:                    suggested.Formulation.Pharmacy,
		PharmacyProductID:           strPtrOrNil(head.ProductID),
		ClinicalDifferenceStatement: clinicalDiff,
		PhysicianNPI:                phys.NPI,
		PhysicianDEA:                phys.DEA,
		EsignAttestation:            physicianAttestation,
		EsignSignedAt:               signedAt,
		DoseOption:                  &doseOption,
		Lines:                       lines,
	}
	params.EsignContentHash = hashPrescriptionContent(params)

	// Charge-at-checkout: the plan was already paid at checkout (the case only reached
	// this queue because invoice.paid confirmed it), so approval collects nothing. A
	// reject refunds it (minus the doctor fee) via refundOnReject. When charge-after-
	// review is reintroduced, re-wire chargeOnApprove here.

	var presc *domain.Prescription
	var updated *domain.Case
	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		p, u, err := s.writeSignature(ctx, tx, caseObj.ID, params, phys.ID, signedAt)
		if err != nil {
			return err
		}
		presc, updated = p, u
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if s.notifier != nil {
		go s.notifyApproved(updated, phys)
	}
	return updated, presc, nil
}

// writeSignature performs the three signing writes inside tx: create the prescription,
// open its pending pharmacy_order (the outbox worker transmits it; reference_id =
// prescription id, our pharmacy-side correlation key), and flip the case to approved.
// Shared by Approve (queue review) and the check-in continuation release so a box is
// never left half-signed.
func (s *service) writeSignature(ctx context.Context, tx pgx.Tx, caseID uuid.UUID, params prescriptions.CreateParams, physicianID uuid.UUID, signedAt time.Time) (*domain.Prescription, *domain.Case, error) {
	p, err := s.prescriptions.WithTx(tx).Create(ctx, params)
	if err != nil {
		return nil, nil, err
	}
	if _, err := s.pharmacyOrders.WithTx(tx).Create(ctx, p.ID, string(p.Pharmacy), p.ID.String()); err != nil {
		return nil, nil, err
	}
	u, err := s.repo.WithTx(tx).UpdateDecision(ctx, UpdateDecisionParams{
		CaseID:     caseID,
		Status:     domain.CaseStatusApproved,
		Decision:   domain.CaseDecisionApproved,
		ReviewedBy: &physicianID,
		ReviewedAt: &signedAt,
	})
	if err != nil {
		return nil, nil, err
	}
	return p, u, nil
}

// planIntervalMonths maps a plan to its Stripe billing cycle length.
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

// chargeOnApprove charges the card saved at checkout for the plan price plus the
// one-time add-ons the patient opted into, off-session. Idempotent: if the case's
// subscription already carries a Stripe subscription id (approval retried), it
// no-ops. Errors when no saved card exists or the charge declines, so Approve aborts.
//
// NOT currently wired: the plan is charged at checkout, so Approve collects nothing.
// This is the deferred charge-after-review path — re-wire it into Approve (and switch
// checkout back to a $0 SetupIntent) when that model is reintroduced.
func (s *service) chargeOnApprove(ctx context.Context, caseID uuid.UUID) error {
	devMode := s.appEnv != "production"
	sub, err := s.subs.GetByCaseID(ctx, caseID)
	if err != nil {
		// Local/dev cases (seeded, or checked out without the Stripe setup_intent
		// webhook firing to save a card) have no chargeable subscription. Outside
		// production, approve them without charging so the review flow is testable;
		// production still requires a real charge.
		if devMode && errors.Is(err, domain.ErrSubscriptionNotFound) {
			log.Printf("cases approve: DEV bypass — no subscription for case=%s, skipping approval charge", caseID)
			return nil
		}
		return err
	}
	if sub.StripeSubscriptionID != nil {
		return nil // already charged (approval retried)
	}
	if sub.StripeCustomerID == nil || sub.StripePaymentMethodID == nil {
		if devMode {
			log.Printf("cases approve: DEV bypass — no saved card for case=%s (customer=%t pm=%t), skipping approval charge",
				caseID, sub.StripeCustomerID != nil, sub.StripePaymentMethodID != nil)
			return nil
		}
		return domain.ErrValidationFailed // no saved card — cannot charge
	}
	addonCents := 0
	if sub.PriorityReview {
		addonCents += domain.PriorityReviewFeeCents
	}
	if sub.ShippingProtection {
		addonCents += domain.ShippingProtectionFeeCents
	}
	res, err := s.payments.CreateSubscription(ctx, payments.SubscriptionParams{
		CustomerID:           *sub.StripeCustomerID,
		AmountCents:          sub.AmountCents,
		IntervalMonths:       planIntervalMonths(sub.Plan),
		ProductID:            s.stripeProductID,
		OneTimeAddonCents:    addonCents,
		DefaultPaymentMethod: *sub.StripePaymentMethodID,
		OffSession:           true,
		IdempotencyKey:       "approve_charge_" + caseID.String(),
		Metadata: map[string]string{
			"case_id":    caseID.String(),
			"product":    string(sub.Product),
			"plan":       string(sub.Plan),
			"on_approve": "true",
		},
	})
	if err != nil {
		return err // decline / authentication required → abort approval
	}
	_, err = s.subs.SetCharged(ctx, sub.ID, res.SubscriptionID, res.PaymentIntentID)
	return err
}

// Reject records a rejection with a coded reason and optional free text.
func (s *service) Reject(ctx context.Context, physicianUserID, caseID uuid.UUID, in RejectInput) (*domain.Case, error) {
	caseObj, phys, err := s.authorizeDecision(ctx, physicianUserID, caseID)
	if err != nil {
		return nil, err
	}
	// Refund the upfront charge (minus the non-refundable doctor fee) and stop
	// renewals BEFORE recording the rejection. Ordering it first keeps a refund
	// failure retryable — the case stays in review rather than becoming a
	// rejected-but-unrefunded case that the physician can no longer re-trigger.
	if err := s.refundOnReject(ctx, caseObj.ID); err != nil {
		return nil, err
	}
	reviewedAt := s.now()
	code := string(in.ReasonCode)
	rejected, err := s.repo.UpdateDecision(ctx, UpdateDecisionParams{
		CaseID:           caseObj.ID,
		Status:           domain.CaseStatusRejected,
		Decision:         domain.CaseDecisionRejected,
		ReviewedBy:       &phys.ID,
		ReviewedAt:       &reviewedAt,
		RejectReasonCode: &code,
		RejectReasonText: in.ReasonText,
		PhysicianNote:    in.Note,
	})
	if err != nil {
		return nil, err
	}
	if s.notifier != nil {
		go s.notifyDenied(caseObj)
	}
	return rejected, nil
}

// refundOnReject refunds the subscription behind a rejected case in full and
// cancels it to stop renewals. The amount is computed server-side from the
// snapshot on the subscription. Idempotent: a subscription with no charge, or
// one already refunded, is a no-op.
//
// The refund is the whole amount paid, doctor fee included. Our published Refund
// Policy promises "a full refund of all amounts paid" when a clinician declines,
// and no page discloses a retained consultation fee -- so withholding one made
// the product contradict its own terms. At a ~95% approval rate the absorbed fee
// is immaterial next to a promise we can keep literally.
func (s *service) refundOnReject(ctx context.Context, caseID uuid.UUID) error {
	sub, err := s.subs.GetByCaseID(ctx, caseID)
	if err != nil {
		if errors.Is(err, domain.ErrSubscriptionNotFound) {
			return nil // no payment behind this case (unpaid/legacy) — nothing to refund
		}
		return err
	}
	if sub.Status == domain.SubscriptionStatusRefunded {
		return nil // already refunded (e.g. a retry after a partial failure)
	}
	if sub.StripePaymentIntentID == nil || *sub.StripePaymentIntentID == "" {
		return nil // nothing was charged
	}

	refundCents := sub.AmountCents
	if refundCents < 0 {
		refundCents = 0
	}
	// Idempotency key ties the refund to the case so a retry can't double-refund.
	if err := s.payments.Refund(ctx, *sub.StripePaymentIntentID, refundCents, "refund_"+caseID.String()); err != nil {
		return err
	}
	if sub.StripeSubscriptionID != nil && *sub.StripeSubscriptionID != "" {
		// Best-effort: the money-critical refund already succeeded. A failed cancel
		// only means auto-renew may still be on — log for ops, don't block the reject.
		if err := s.payments.CancelSubscription(ctx, *sub.StripeSubscriptionID); err != nil {
			log.Printf("cases reject: cancel subscription failed for case=%s: %v", caseID, err)
		}
	}
	if _, err := s.subs.MarkRefunded(ctx, sub.ID, refundCents); err != nil {
		return err
	}
	return nil
}

// notifyApproved emails the approval notice. Async/best-effort — a mail failure must
// not affect the recorded approval. Only the case id (non-PHI) is logged.
func (s *service) notifyApproved(caseObj *domain.Case, phys *domain.Physician) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	patient, err := s.intakes.GetPatientByID(ctx, caseObj.PatientID)
	if err != nil {
		log.Printf("approve email: patient lookup failed case=%s: %v", caseObj.ID, err)
		return
	}
	if err := s.notifier.SendPhysicianApproved(ctx, patient, physicianDisplayName(phys)); err != nil {
		log.Printf("approve email: send failed case=%s: %v", caseObj.ID, err)
	}
}

// notifyDenied emails the rejection notice + refund receipt. Async/best-effort. The
// refund amount is the plan price minus the non-refundable doctor fee (what
// refundOnReject actually refunded); card details are display-only.
func (s *service) notifyDenied(caseObj *domain.Case) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	patient, err := s.intakes.GetPatientByID(ctx, caseObj.PatientID)
	if err != nil {
		log.Printf("deny email: patient lookup failed case=%s: %v", caseObj.ID, err)
		return
	}
	refundCents := 0
	var cardBrand, cardLast4 *string
	if sub, err := s.subs.GetByCaseID(ctx, caseObj.ID); err == nil && sub != nil {
		refundCents = sub.AmountCents - sub.DoctorFeeCents
		if refundCents < 0 {
			refundCents = 0
		}
		cardBrand, cardLast4 = sub.CardBrand, sub.CardLast4
	}
	if err := s.notifier.SendPhysicianDenied(ctx, patient, refundCents, cardBrand, cardLast4); err != nil {
		log.Printf("deny email: send failed case=%s: %v", caseObj.ID, err)
	}
}

// physicianDisplayName is the plain "First Last" the decision emails render as "Dr. {name}".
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

// RequestInfo sends a case back for more information (awaiting_info).
func (s *service) RequestInfo(ctx context.Context, physicianUserID, caseID uuid.UUID, in RequestInfoInput) (*domain.Case, error) {
	// The question is load-bearing — the patient must know what to provide.
	if in.Note == nil || strings.TrimSpace(*in.Note) == "" {
		return nil, domain.ErrValidationFailed
	}
	caseObj, phys, err := s.authorizeDecision(ctx, physicianUserID, caseID)
	if err != nil {
		return nil, err
	}
	reviewedAt := s.now()
	entry, err := json.Marshal([]domain.InfoRequest{{Question: strings.TrimSpace(*in.Note), AskedAt: reviewedAt}})
	if err != nil {
		return nil, err
	}

	var updated *domain.Case
	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		if _, err := s.repo.WithTx(tx).UpdateDecision(ctx, UpdateDecisionParams{
			CaseID:        caseObj.ID,
			Status:        domain.CaseStatusAwaitingInfo,
			Decision:      domain.CaseDecisionRequestInfo,
			ReviewedBy:    &phys.ID,
			ReviewedAt:    &reviewedAt,
			PhysicianNote: in.Note,
		}); err != nil {
			return err
		}
		u, err := s.repo.WithTx(tx).AppendInfoRequest(ctx, caseObj.ID, entry)
		if err != nil {
			return err
		}
		updated = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// SpawnReorderForRenewal creates the next box when a renewal invoice is paid. It finds
// the plan by its Stripe id, advances the box number, and (for boxes that ship without
// a check-in) queues a reorder case pre-claimed to the prior physician with the next
// dose. All the "should we?" guards no-op silently — the Stripe webhook must still 200.
func (s *service) SpawnReorderForRenewal(ctx context.Context, stripeSubID, invoiceID string) error {
	sub, err := s.subs.GetByStripeSubscriptionID(ctx, stripeSubID)
	if err != nil {
		if errors.Is(err, domain.ErrSubscriptionNotFound) {
			log.Printf("reorder spawn: no subscription for sub=%s, skipping", stripeSubID)
			return nil
		}
		return err
	}
	if sub.Status != domain.SubscriptionStatusActive {
		log.Printf("reorder spawn: sub=%s not active (%s), skipping", stripeSubID, sub.Status)
		return nil
	}

	var originalCaseID uuid.UUID
	if sub.CaseID != nil {
		originalCaseID = *sub.CaseID
	}
	latest, err := s.repo.GetLatestBySubscription(ctx, sub.ID, originalCaseID)
	if err != nil {
		if errors.Is(err, domain.ErrCaseNotFound) {
			log.Printf("reorder spawn: no prior case for sub=%s, skipping", stripeSubID)
			return nil
		}
		return err
	}
	nextSeq := latest.BoxSequence + 1

	// Quarter gate: a monthly plan's in-quarter boxes (2, 3) go straight to the doctor's
	// review queue. A box that starts a new 90-day quarter (monthly 4/7/…, and every
	// multi-month box after the first) is created HELD in awaiting_checkin: its payment is
	// now on record (this case's stripe_invoice_id — the single source of truth), but it
	// isn't signed until the patient's 90-day check-in is approved.
	status := domain.CaseStatusAwaitingDoctorReview
	if !autoReorderAllowed(sub.Plan, nextSeq) {
		status = domain.CaseStatusAwaitingCheckin
	}

	// Backfill the subscription link onto the original case so all boxes group (no-op if
	// already linked or if latest is itself a reorder).
	if latest.SubscriptionID == nil {
		if err := s.repo.LinkToSubscription(ctx, latest.ID, sub.ID); err != nil {
			return err
		}
	}

	_, err = s.repo.CreateReorder(ctx, ReorderParams{
		PatientID:           sub.PatientID,
		IntakeID:            latest.IntakeID,
		Status:              status,
		AssignedState:       latest.AssignedState,
		Product:             sub.Product,
		Plan:                sub.Plan,
		FlagStatus:          latest.FlagStatus,
		FlagSnapshot:        latest.FlagSnapshot,
		SubscriptionID:      sub.ID,
		BoxSequence:         nextSeq,
		StripeInvoiceID:     invoiceID,
		AssignedPhysicianID: latest.AssignedPhysicianID,
	})
	if errors.Is(err, domain.ErrReorderAlreadyExists) {
		log.Printf("reorder spawn: sub=%s invoice already processed, no-op", stripeSubID)
		return nil
	}
	return err
}

// ReleaseHeldBox signs the box a patient's approved 90-day check-in gates and sends it
// to the pharmacy. It is the check-in slice's counterpart to Approve: the held case was
// created (with its stripe_invoice_id) when its renewal payment landed, and stayed in
// awaiting_checkin — out of the doctor's queue — until now. It own-authorizes because
// authorizeDecision only admits awaiting_doctor_review/awaiting_info, not awaiting_checkin.
func (s *service) ReleaseHeldBox(ctx context.Context, physicianUserID, patientID uuid.UUID) (*domain.Case, *domain.Prescription, error) {
	heldCase, err := s.repo.GetHeldBoxByPatient(ctx, patientID)
	if err != nil {
		return nil, nil, err // ErrHeldBoxNotFound when the renewal payment hasn't landed yet
	}

	phys, err := s.directory.GetByUserID(ctx, physicianUserID)
	if err != nil {
		return nil, nil, err
	}
	// State scope: a physician not licensed in the box's state gets not-found, so held
	// cases in other states aren't reachable (mirrors authorizeDecision's rule).
	if !physicianLicensedIn(phys, heldCase.AssignedState) {
		return nil, nil, domain.ErrCaseNotFound
	}
	if heldCase.Status != domain.CaseStatusAwaitingCheckin {
		return nil, nil, domain.ErrCaseAlreadyDecided
	}

	// Sticky-claim (continuity of care): today only the box's assigned physician — the
	// doctor who signed the earlier boxes — may release it; a different physician is
	// blocked with ErrCaseClaimedByAnother. signerRestrictedToAssigned is the single seam
	// that relaxes this later so multiple in-state physicians can share a patient's
	// multi-month Rx and check-ins (see its doc). The held reorder case is pre-claimed to
	// the prior physician, so ensureClaim enforces the match.
	if signerRestrictedToAssigned(heldCase) {
		claimed, err := s.ensureClaim(ctx, heldCase, phys.ID)
		if err != nil {
			return nil, nil, err
		}
		heldCase = claimed
	}

	// suggest advances the dose to this box's ladder rung (reorder + box_sequence) and
	// reads the case's committed intake — safe on the held reorder case.
	suggested, ok, err := s.suggest(ctx, heldCase)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, domain.ErrNoEligiblePharmacy
	}

	dose := suggested.Dose
	lines := dose.ResolveLines()
	head := lines[0]

	signedAt := s.now()
	doseOption := dose.Label
	params := prescriptions.CreateParams{
		CaseID:                      heldCase.ID,
		PatientID:                   heldCase.PatientID,
		PhysicianID:                 phys.ID,
		Molecule:                    suggested.Molecule,
		Form:                        "injectable",
		Strength:                    head.Strength,
		Carrier:                     suggested.Formulation.Carrier,
		Sig:                         head.Sig,
		Quantity:                    head.QtyML,
		DaysSupply:                  dose.DaysSupply,
		Refills:                     0,
		Pharmacy:                    suggested.Formulation.Pharmacy,
		PharmacyProductID:           strPtrOrNil(head.ProductID),
		ClinicalDifferenceStatement: clinicalDifferenceStatement(suggested.Molecule, suggested.Formulation.Carrier),
		PhysicianNPI:                phys.NPI,
		PhysicianDEA:                phys.DEA,
		EsignAttestation:            physicianAttestation,
		EsignSignedAt:               signedAt,
		DoseOption:                  &doseOption,
		Lines:                       lines,
	}
	params.EsignContentHash = hashPrescriptionContent(params)

	var presc *domain.Prescription
	var updated *domain.Case
	err = s.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		p, u, err := s.writeSignature(ctx, tx, heldCase.ID, params, phys.ID, signedAt)
		if err != nil {
			return err
		}
		presc, updated = p, u
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return updated, presc, nil
}

// autoReorderAllowed reports whether a renewal box can ship without a 90-day check-in.
// Only the monthly plan's in-quarter boxes qualify: box 1 is the first fill, boxes 2 and
// 3 are in-quarter reorders, box 4 starts the next quarter (needs a check-in). A box is a
// quarter start when box%3 == 1 (1, 4, 7, ...). Every multi-month plan's next box is a
// new quarter, so it never auto-reorders here — that path is the check-in slice.
func autoReorderAllowed(plan domain.Plan, boxSeq int) bool {
	if plan != domain.PlanMonthly {
		return false
	}
	return boxSeq%3 != 1
}

// reorderDoseIndex maps a box number to a rung of the (already box-supply-filtered)
// ladder: box N takes rung N-1, clamped into range so a topped-out titration stays on
// the last rung rather than going out of bounds.
func reorderDoseIndex(boxSeq, ladderLen int) int {
	idx := boxSeq - 1
	if idx < 0 {
		return 0
	}
	if idx >= ladderLen {
		return ladderLen - 1
	}
	return idx
}

// signerRestrictedToAssigned reports whether only the box's ASSIGNED physician may sign
// it (sticky-claim / continuity of care), versus any physician licensed in the box's state.
//
// Today it returns true for every box: the doctor who signed box 1 signs every following
// box and approves its check-ins. This one predicate is the architectural seam for the
// future "multiple doctors per patient" model — returning false (e.g. for multi-month
// plans, or behind a care-team feature flag) opens that patient's multi-month Rx and
// check-in boxes to any in-state licensed physician, with no change to the signing logic.
func signerRestrictedToAssigned(c *domain.Case) bool {
	return true
}

// authorizeDecision loads the case and reviewing physician, enforces state
// authorization (a physician not licensed in the case's state gets not-found so
// other states aren't enumerable), and requires the case to still be pending.
func (s *service) authorizeDecision(ctx context.Context, physicianUserID, caseID uuid.UUID) (*domain.Case, *domain.Physician, error) {
	caseObj, err := s.repo.GetByID(ctx, caseID)
	if err != nil {
		return nil, nil, err
	}
	phys, err := s.directory.GetByUserID(ctx, physicianUserID)
	if err != nil {
		return nil, nil, err
	}
	if !physicianLicensedIn(phys, caseObj.AssignedState) {
		return nil, nil, domain.ErrCaseNotFound
	}
	// awaiting_info is decidable too: the patient may have answered by secure
	// message instead of an intake edit (which would have requeued the case).
	if caseObj.Status != domain.CaseStatusAwaitingDoctorReview && caseObj.Status != domain.CaseStatusAwaitingInfo {
		return nil, nil, domain.ErrCaseAlreadyDecided
	}
	// Sticky-claim: whoever decides first owns the case; a second physician is blocked.
	claimed, err := s.ensureClaim(ctx, caseObj, phys.ID)
	if err != nil {
		return nil, nil, err
	}
	return claimed, phys, nil
}

// ensureClaim gives an unclaimed case to this physician (race-safe), confirms ownership if
// they already hold it, or blocks with ErrCaseClaimedByAnother if another physician owns it.
func (s *service) ensureClaim(ctx context.Context, caseObj *domain.Case, physicianID uuid.UUID) (*domain.Case, error) {
	if caseObj.AssignedPhysicianID != nil {
		if *caseObj.AssignedPhysicianID == physicianID {
			return caseObj, nil
		}
		return nil, domain.ErrCaseClaimedByAnother
	}
	return s.repo.ClaimCaseIfUnclaimed(ctx, caseObj.ID, physicianID)
}

func physicianLicensedIn(phys *domain.Physician, state string) bool {
	for _, l := range phys.Licenses {
		if l.State == state && l.Status == domain.PhysicianLicenseStatusActive {
			return true
		}
	}
	return false
}

// hashPrescriptionContent is the tamper-evidence fingerprint: a SHA-256 over the
// clinically meaningful fields the physician signed. It deliberately excludes the
// e-sign fields themselves (hash, attestation, signed-at) so the hash covers only
// the prescription content.
func hashPrescriptionContent(p prescriptions.CreateParams) string {
	content := struct {
		CaseID                      uuid.UUID
		PatientID                   uuid.UUID
		PhysicianID                 uuid.UUID
		Molecule                    domain.Molecule
		Form                        string
		Strength                    string
		Carrier                     domain.Additive
		Sig                         string
		Quantity                    int
		DaysSupply                  int
		Refills                     int
		Pharmacy                    domain.Pharmacy
		PharmacyProductID           *string
		ClinicalDifferenceStatement string
		PhysicianNPI                string
		Lines                       []domain.DoseLine
	}{
		CaseID: p.CaseID, PatientID: p.PatientID, PhysicianID: p.PhysicianID,
		Molecule: p.Molecule, Form: p.Form, Strength: p.Strength, Carrier: p.Carrier,
		Sig: p.Sig, Quantity: p.Quantity, DaysSupply: p.DaysSupply, Refills: p.Refills,
		Pharmacy: p.Pharmacy, PharmacyProductID: p.PharmacyProductID,
		ClinicalDifferenceStatement: p.ClinicalDifferenceStatement, PhysicianNPI: p.PhysicianNPI,
		Lines: p.Lines,
	}
	b, _ := json.Marshal(content)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// parseFlags reads the frozen flag list off a case snapshot. It returns the
// stored verdict as-is — flags are never re-evaluated at review time.
func parseFlags(snapshot []byte) []Flag {
	if len(snapshot) == 0 {
		return nil
	}
	var result FlagResult
	if err := json.Unmarshal(snapshot, &result); err != nil {
		return nil
	}
	return result.Flags
}

func contains(states []string, state string) bool {
	for _, s := range states {
		if s == state {
			return true
		}
	}
	return false
}

// GetQueue returns the active queue for the states the physician is licensed in,
// with counts. A physician with no active licenses sees an empty queue.
func (s *service) GetQueue(ctx context.Context, physicianUserID uuid.UUID, limit, offset int32) (*Queue, error) {
	states, err := s.directory.LicensedStates(ctx, physicianUserID)
	if err != nil {
		return nil, err
	}
	if len(states) == 0 {
		return &Queue{Items: []QueueItem{}}, nil
	}

	counts, err := s.repo.CountQueue(ctx, states)
	if err != nil {
		return nil, err
	}
	reviewedToday, err := s.repo.CountReviewedToday(ctx, physicianUserID)
	if err != nil {
		return nil, err
	}
	counts.ReviewedToday = reviewedToday
	rows, err := s.repo.ListQueue(ctx, states, limit, offset)
	if err != nil {
		return nil, err
	}

	now := s.now()
	items := make([]QueueItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, QueueItem{
			CaseID:      r.CaseID,
			PatientName: displayName(r.FirstName, r.LastName),
			Age:         yearsBetween(r.DateOfBirth, now),
			Sex:         r.SexAtBirth,
			Product:     r.Product,
			BMI:         r.BMI,
			State:       r.AssignedState,
			FlagStatus:  r.FlagStatus,
			FlagSummary: topFlagSummary(r.FlagSnapshot),
			Type:        r.Type,
			Status:      r.Status,
			SubmittedAt: r.SubmittedAt,
		})
	}
	return &Queue{Counts: counts, Items: items}, nil
}

// displayName renders "Ava R." — first name + last initial, for queue privacy.
func displayName(first, last string) string {
	if last == "" {
		return first
	}
	return first + " " + string([]rune(last)[0]) + "."
}

// topFlagSummary pulls the leading flag's one-line summary from the snapshot
// (flags are ordered red-first by the engine). Empty when there are no flags.
func topFlagSummary(snapshot []byte) string {
	if len(snapshot) == 0 {
		return ""
	}
	var result FlagResult
	if err := json.Unmarshal(snapshot, &result); err != nil {
		return ""
	}
	if len(result.Flags) == 0 {
		return ""
	}
	return result.Flags[0].Summary
}

// yearsBetween returns whole years elapsed from dob to asOf.
func yearsBetween(dob, asOf time.Time) int {
	years := asOf.Year() - dob.Year()
	if asOf.YearDay() < dob.YearDay() {
		years--
	}
	return years
}
