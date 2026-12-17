package admin

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/cases"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/subscriptions"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/transmit"

	"github.com/google/uuid"
)

type Service interface {
	ListCases(ctx context.Context, status *string, limit, offset int32) (*dto.AdminCaseList, error)
	GetCase(ctx context.Context, id uuid.UUID) (*dto.AdminCaseDetail, error)
	ListPatients(ctx context.Context, f PatientListFilter) (*dto.AdminPatientList, error)
	GetPatient(ctx context.Context, id uuid.UUID) (*dto.AdminPatientDetail, error)
	ListSubscriptions(ctx context.Context, limit, offset int32) (*dto.AdminSubscriptionsResponse, error)
	ListOrders(ctx context.Context, f OrderListFilter) (*dto.AdminOrderList, error)
	ListPharmacies(ctx context.Context) (*dto.AdminPharmacyList, error)
	ListPharmacyOrders(ctx context.Context, code string, limit int32) (*dto.AdminPharmacyOrderList, error)
	SetPharmacyStatus(ctx context.Context, code, status string) (*dto.AdminPharmacy, error)
}

type service struct {
	repo Repository
	subs subscriptions.Repository
	now  func() time.Time
}

func NewService(repo Repository, subs subscriptions.Repository) Service {
	return &service{repo: repo, subs: subs, now: time.Now}
}

// ---------------------------------------------------------------------------
// Cases
// ---------------------------------------------------------------------------

func (s *service) ListCases(ctx context.Context, status *string, limit, offset int32) (*dto.AdminCaseList, error) {
	rows, err := s.repo.ListCases(ctx, status, limit, offset)
	if err != nil {
		return nil, err
	}
	total, err := s.repo.CountCases(ctx, status)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.CaseCounts(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]dto.AdminCaseListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.caseListItem(r))
	}
	return &dto.AdminCaseList{
		Items: items,
		Total: total,
		Counts: dto.AdminCaseCounts{
			Total:                   counts.Total,
			AwaitingDoctorReview:    counts.AwaitingDoctorReview,
			AwaitingInfo:            counts.AwaitingInfo,
			AwaitingPatientResponse: counts.AwaitingPatientResponse,
			AwaitingCheckin:         counts.AwaitingCheckin,
			Approved:                counts.Approved,
			Rejected:                counts.Rejected,
			Completed:               counts.Completed,
			Flagged:                 counts.Flagged,
			Reorder:                 counts.Reorder,
			ApprovedToday:           counts.ApprovedToday,
			RejectedToday:           counts.RejectedToday,
			AvgOpenWaitHours:        counts.AvgOpenWaitHours,
		},
	}, nil
}

func (s *service) GetCase(ctx context.Context, id uuid.UUID) (*dto.AdminCaseDetail, error) {
	caseObj, err := s.repo.GetCaseByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if caseObj.Status == domain.CaseStatusDraft || caseObj.Status == domain.CaseStatusAwaitingPayment {
		return nil, domain.ErrCaseNotFound
	}
	patient, err := s.repo.GetPatientByID(ctx, caseObj.PatientID)
	if err != nil {
		return nil, err
	}

	item := dto.AdminCaseListItem{
		ID:            caseObj.ID.String(),
		PatientID:     patient.ID.String(),
		PatientName:   patient.FirstName + " " + patient.LastName,
		PatientAge:    ageYears(patient.DateOfBirth, s.now()),
		PatientState:  caseObj.AssignedState,
		Product:       string(caseObj.Product),
		Status:        string(caseObj.Status),
		FlagStatus:    string(caseObj.FlagStatus),
		PhysicianName: "Unassigned",
		SubmittedAt:   caseObj.SubmittedAt,
		Flags:         flagSummaries(caseObj.FlagSnapshot),
	}

	var summary []dto.IntakeField
	if caseObj.IntakeID != nil {
		if intake, err := s.repo.GetIntakeByID(ctx, *caseObj.IntakeID); err == nil {
			summary = buildIntakeSummary(intake)
		}
	}
	return &dto.AdminCaseDetail{AdminCaseListItem: item, IntakeSummary: summary}, nil
}

func (s *service) caseListItem(r CaseListRow) dto.AdminCaseListItem {
	return dto.AdminCaseListItem{
		ID:            r.CaseID.String(),
		PatientID:     r.PatientID.String(),
		PatientName:   r.FirstName + " " + r.LastName,
		PatientAge:    ageYears(r.DateOfBirth, s.now()),
		PatientSex:    r.SexAtBirth,
		PatientState:  r.AssignedState,
		PatientBMI:    r.BMI,
		Product:       r.Product,
		Plan:          r.Plan,
		CaseType:      r.Type,
		Status:        r.Status,
		FlagStatus:    r.FlagStatus,
		PhysicianName: r.PhysicianName,
		SubmittedAt:   r.SubmittedAt,
		ReviewedAt:    r.ReviewedAt,
		Flags:         flagSummaries(r.FlagSnapshot),
	}
}

// ---------------------------------------------------------------------------
// Patients
// ---------------------------------------------------------------------------

func (s *service) ListPatients(ctx context.Context, f PatientListFilter) (*dto.AdminPatientList, error) {
	rows, err := s.repo.ListPatients(ctx, f)
	if err != nil {
		return nil, err
	}
	total, err := s.repo.CountPatients(ctx, f)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.PatientCounts(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]dto.AdminPatientListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.patientListItem(r))
	}
	return &dto.AdminPatientList{
		Items:  items,
		Total:  total,
		Limit:  int(f.Limit),
		Offset: int(f.Offset),
		Counts: dto.AdminPatientCounts{
			Total:         counts.Total,
			Active:        counts.Active,
			Paused:        counts.Paused,
			Canceled:      counts.Canceled,
			PastDue:       counts.PastDue,
			Denied:        counts.Denied,
			Pending:       counts.Pending,
			Month1:        counts.Month1,
			Month2:        counts.Month2,
			Segments:      counts.Segments,
			PastDueByPlan: counts.PastDueByPlan,
		},
	}, nil
}

func (s *service) GetPatient(ctx context.Context, id uuid.UUID) (*dto.AdminPatientDetail, error) {
	patient, err := s.repo.GetPatientByID(ctx, id)
	if err != nil {
		return nil, err
	}

	caseList, err := s.repo.ListCasesByPatientID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Latest case drives the roster fields + the intake summary.
	var latest *domain.Case
	if len(caseList) > 0 {
		latest = caseList[0]
	}

	row := PatientListRow{
		ID:          patient.ID,
		FirstName:   patient.FirstName,
		LastName:    patient.LastName,
		Email:       patient.Email,
		DateOfBirth: patient.DateOfBirth,
		SexAtBirth:  patient.SexAtBirth,
		ShipState:   patient.ShipState,
		CreatedAt:   patient.CreatedAt,
	}
	var intakeSummary []dto.IntakeField
	if latest != nil {
		row.Plan = string(latest.Plan)
		row.CaseStatus = string(latest.Status)
		row.CaseType = string(latest.Type)
		row.CaseID = latest.ID.String()
		if latest.IntakeID != nil {
			if intake, err := s.repo.GetIntakeByID(ctx, *latest.IntakeID); err == nil {
				row.StartWeightLb = floatPtr(intake.WeightLb)
				row.GoalWeightLb = goalFromAnswers(intake.Answers)
				intakeSummary = buildIntakeSummary(intake)
			}
		}
	}
	row.CaseCount = len(caseList)
	for _, c := range caseList {
		if isOpenCase(c.Status) {
			row.OpenCaseCount++
		}
	}

	rxRows, err := s.repo.ListPrescriptionsByPatientID(ctx, id)
	if err != nil {
		return nil, err
	}
	prescriptions := make([]dto.AdminRxItem, 0, len(rxRows))
	for _, rx := range rxRows {
		prescriptions = append(prescriptions, dto.AdminRxItem{
			ID: rx.ID.String(), Drug: rx.Drug, Dose: rx.Dose,
			PhysicianName: rx.PhysicianName, Refills: rx.Refills, Status: rx.Status,
		})
	}

	// Physician name comes joined from the query — it used to be a hardcoded "—".
	caseRows, err := s.repo.ListPatientCases(ctx, id)
	if err != nil {
		return nil, err
	}
	caseBriefs := make([]dto.AdminCaseBrief, 0, len(caseRows))
	for _, c := range caseRows {
		caseBriefs = append(caseBriefs, dto.AdminCaseBrief{
			ID:            c.ID.String(),
			Product:       c.Product,
			PhysicianName: orDash(c.PhysicianName),
			Status:        c.Status,
			Type:          c.Type,
			Plan:          c.Plan,
			SubmittedAt:   c.SubmittedAt,
		})
	}

	// Feed the subscription into the row BEFORE building the patient item — it is
	// what decides the lifecycle status, so the detail header and the roster row
	// for the same patient must agree.
	var subBrief *dto.AdminSubscriptionBrief
	if sub, err := s.subs.GetByPatientID(ctx, id); err == nil {
		subBrief = &dto.AdminSubscriptionBrief{
			Plan:        string(sub.Plan),
			Status:      string(sub.Status),
			StartedAt:   sub.StartedAt,
			NextBilling: sub.CurrentPeriodEnd,
		}
		row.SubscriptionStatus = string(sub.Status)
		row.SubscriptionPlan = string(sub.Plan)
		row.MonthsOnPlan = monthsSince(sub.StartedAt, s.now())
		row.NextBilling = sub.CurrentPeriodEnd
	}

	return &dto.AdminPatientDetail{
		Patient:       s.patientListItem(row),
		Intake:        intakeSummary,
		Subscription:  subBrief,
		Prescriptions: prescriptions,
		Cases:         caseBriefs,
	}, nil
}

// planTotalMonths is the committed length of each plan. Used for "month 3 of 6".
var planTotalMonths = map[string]int{
	"monthly": 1, "three_month": 3, "six_month": 6, "twelve_month": 12,
}

// isOpenCase reports whether a case is still waiting on someone. Mirrors the
// FILTER in ListPatientsAdmin — keep the two in step.
func isOpenCase(status domain.CaseStatus) bool {
	switch status {
	case domain.CaseStatusAwaitingDoctorReview,
		domain.CaseStatusAwaitingInfo,
		domain.CaseStatusAwaitingPatientResponse,
		domain.CaseStatusAwaitingCheckin:
		return true
	default:
		return false
	}
}

// monthsSince returns 1-based months elapsed, matching the roster's SQL.
func monthsSince(start, now time.Time) int {
	if start.IsZero() {
		return 0
	}
	months := (now.Year()-start.Year())*12 + int(now.Month()) - int(start.Month())
	if months < 0 {
		months = 0
	}
	return months + 1
}

// lifecycleStatus resolves the patient's status. The subscription wins whenever
// one exists — a rejected refill or an approved first case says what a physician
// did, not whether this person is still a customer. Case status is the fallback
// for patients who have not subscribed yet, where "pending" is genuinely right.
func lifecycleStatus(r PatientListRow) string {
	if r.SubscriptionStatus != "" {
		return r.SubscriptionStatus
	}
	return r.CaseStatus
}

func (s *service) patientListItem(r PatientListRow) dto.AdminPatientListItem {
	plan := r.SubscriptionPlan
	if plan == "" {
		plan = r.Plan
	}
	return dto.AdminPatientListItem{
		ID:            r.ID.String(),
		FirstName:     r.FirstName,
		LastName:      r.LastName,
		Email:         r.Email,
		Age:           ageYears(r.DateOfBirth, s.now()),
		Sex:           r.SexAtBirth,
		State:         r.ShipState,
		Plan:          plan,
		Status:        lifecycleStatus(r),
		CaseStatus:    r.CaseStatus,
		CaseType:      r.CaseType,
		CaseID:        r.CaseID,
		PhysicianName: orDash(r.PhysicianName),
		StartWeightLb: r.StartWeightLb,
		GoalWeightLb:  r.GoalWeightLb,
		JoinedAt:      r.CreatedAt,
		LastActive:    r.LastActive,

		SubscriptionStatus: r.SubscriptionStatus,
		SubscriptionPlan:   r.SubscriptionPlan,
		MonthsOnPlan:       r.MonthsOnPlan,
		TotalMonths:        planTotalMonths[plan],
		NextBilling:        r.NextBilling,
		CaseCount:          r.CaseCount,
		OpenCaseCount:      r.OpenCaseCount,
	}
}

// ---------------------------------------------------------------------------
// Subscriptions
// ---------------------------------------------------------------------------

func (s *service) ListSubscriptions(ctx context.Context, limit, offset int32) (*dto.AdminSubscriptionsResponse, error) {
	rows, err := s.subs.ListAdmin(ctx, limit, offset)
	if err != nil {
		return nil, err
	}
	counts, err := s.subs.CountAdmin(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]dto.AdminSubscriptionItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.AdminSubscriptionItem{
			ID:          r.Subscription.ID.String(),
			PatientID:   r.Subscription.PatientID.String(),
			PatientName: strings.TrimSpace(r.FirstName + " " + r.LastName),
			Plan:        string(r.Subscription.Plan),
			Status:      string(r.Subscription.Status),
			StartedAt:   r.Subscription.StartedAt,
		})
	}
	return &dto.AdminSubscriptionsResponse{
		Items: items,
		Summary: dto.AdminSubscriptionSummary{
			Total: counts.Total, Active: counts.Active, PastDue: counts.PastDue,
		},
	}, nil
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func ageYears(dob, asOf time.Time) int {
	years := asOf.Year() - dob.Year()
	if asOf.YearDay() < dob.YearDay() {
		years--
	}
	return years
}

func floatPtr(f float64) *float64 { return &f }

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// flagSummaries pulls the human summaries off a frozen flag snapshot (reuses the
// cases engine's FlagResult shape).
func flagSummaries(snapshot []byte) []string {
	if len(snapshot) == 0 {
		return []string{}
	}
	var result cases.FlagResult
	if err := json.Unmarshal(snapshot, &result); err != nil {
		return []string{}
	}
	out := make([]string, 0, len(result.Flags))
	for _, f := range result.Flags {
		out = append(out, f.Summary)
	}
	return out
}

// buildIntakeSummary renders the clinically meaningful intake fields as a flat
// label/value list for the admin oversight views.
func buildIntakeSummary(i *domain.Intake) []dto.IntakeField {
	if i == nil {
		return nil
	}
	yn := func(b bool) string {
		if b {
			return "Yes"
		}
		return "No"
	}
	fields := []dto.IntakeField{
		{Label: "BMI", Value: num(i.BMI)},
		{Label: "Height (in)", Value: num(i.HeightIn)},
		{Label: "Weight (lb)", Value: num(i.WeightLb)},
		{Label: "MTC history", Value: string(i.MTCHistory)},
		{Label: "MEN2 history", Value: string(i.MEN2History)},
		{Label: "Hypersensitivity", Value: yn(i.HypersensitivityGLP1)},
		{Label: "Pregnant/breastfeeding", Value: yn(i.PregnantOrBreastfeeding)},
		{Label: "Active pancreatitis", Value: yn(i.ActivePancreatitis)},
		{Label: "Type 1 / DKA", Value: yn(i.Type1Diabetes || i.DKAHistory)},
		{Label: "Prior GLP-1 use", Value: yn(i.GLP1Use)},
	}
	if len(i.Comorbidities) > 0 {
		fields = append(fields, dto.IntakeField{Label: "Comorbidities", Value: strings.Join(i.Comorbidities, ", ")})
	}
	if i.CurrentMedications != nil && *i.CurrentMedications != "" {
		fields = append(fields, dto.IntakeField{Label: "Current medications", Value: *i.CurrentMedications})
	}
	if i.Allergies != nil && *i.Allergies != "" {
		fields = append(fields, dto.IntakeField{Label: "Allergies", Value: *i.Allergies})
	}
	return fields
}

func num(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// ---------------------------------------------------------------------------
// Orders
// ---------------------------------------------------------------------------

func (s *service) ListOrders(ctx context.Context, f OrderListFilter) (*dto.AdminOrderList, error) {
	rows, err := s.repo.ListOrders(ctx, f)
	if err != nil {
		return nil, err
	}
	total, err := s.repo.CountOrders(ctx, f)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.OrderCounts(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]dto.AdminOrderListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, orderListItem(r))
	}
	return &dto.AdminOrderList{
		Items:  items,
		Total:  total,
		Limit:  int(f.Limit),
		Offset: int(f.Offset),
		Counts: dto.AdminOrderCounts{
			Total:             counts.Total,
			Pending:           counts.Pending,
			Sent:              counts.Sent,
			AtPharmacy:        counts.AtPharmacy,
			Shipped:           counts.Shipped,
			Delivered:         counts.Delivered,
			Failed:            counts.Failed,
			PlacedToday:       counts.PlacedToday,
			RevenueTodayCents: counts.RevenueTodayCents,
			AvgHoursToShip:    counts.AvgHoursToShip,
		},
	}, nil
}

func orderListItem(r OrderListRow) dto.AdminOrderListItem {
	lines := make([]dto.AdminOrderLine, 0, len(r.Lines)+1)
	for _, l := range r.Lines {
		lines = append(lines, dto.AdminOrderLine{
			Label:     l.Label,
			DrugName:  l.DrugName,
			Strength:  l.Strength,
			Sig:       l.Sig,
			Quantity:  l.QtyML,
			Units:     "mL",
			ProductID: l.ProductID,
		})
	}
	// The supply line the pharmacy is sent alongside the drug, from the same
	// dispensing rule the transmitter uses — never restated here.
	if syringes := transmit.SyringesForBox(r.DaysSupply); syringes > 0 {
		lines = append(lines, dto.AdminOrderLine{
			Label:    "Supplies",
			DrugName: transmit.SyringeDrugName,
			Quantity: syringes,
			Units:    "each",
		})
	}

	return dto.AdminOrderListItem{
		ID:                r.ID.String(),
		ReferenceID:       r.ReferenceID,
		ExternalOrderID:   derefString(r.ExternalOrderID),
		State:             r.State,
		TransmitStatus:    r.TransmitStatus,
		FulfillmentStatus: r.FulfillmentStatus,
		Pharmacy:          r.PharmacyCode,
		TrackingNumber:    r.TrackingNumber,
		LastError:         r.LastError,
		TransmitAttempts:  r.TransmitAttempts,
		PlacedAt:          r.PlacedAt,
		TransmittedAt:     r.TransmittedAt,
		ShippedAt:         r.ShippedAt,
		DeliveredAt:       r.DeliveredAt,

		PatientID:    r.PatientID.String(),
		PatientName:  r.PatientName,
		PatientEmail: r.PatientEmail,
		PatientPhone: r.PatientPhone,
		ShipStreet:   r.ShipStreet,
		ShipApt:      r.ShipApt,
		ShipCity:     r.ShipCity,
		ShipState:    r.ShipState,
		ShipZip:      r.ShipZip,

		CaseID:        r.CaseID.String(),
		CaseType:      r.CaseType,
		Plan:          r.Plan,
		PhysicianName: r.PhysicianName,

		PrescriptionID: r.PrescriptionID.String(),
		Molecule:       r.Molecule,
		Strength:       r.Strength,
		DoseOption:     r.DoseOption,
		DaysSupply:     r.DaysSupply,
		Refills:        r.Refills,
		Additive:       r.Additive,
		Sig:            r.Sig,
		Lines:          lines,
		RefillNumber:   r.RefillNumber,

		SubscriptionStatus: r.SubscriptionStatus,
		PaymentState:       paymentState(r),
		AmountCents:        r.AmountCents,
		CardLast4:          r.CardLast4,
		CardBrand:          r.CardBrand,
		RefundAmountCents:  r.RefundAmountCents,
		PriorityReview:     r.PriorityReview,
		ShippingProtection: r.ShippingProtection,
	}
}

// paymentState reports what happened to the money for this order. Only states the
// subscription can actually evidence: a refund stamp, a past-due subscription, or
// a paid one. Orders with no subscription report nothing rather than guessing.
func paymentState(r OrderListRow) string {
	switch {
	case r.RefundedAt != nil:
		return "refunded"
	case r.SubscriptionStatus == "":
		return "unknown"
	case r.SubscriptionStatus == "past_due":
		return "failed"
	default:
		return "paid"
	}
}
