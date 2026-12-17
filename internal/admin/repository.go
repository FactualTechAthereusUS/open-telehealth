// Package admin provides the read-only oversight surface for the admin portal:
// cross-domain lists and detail views over patients, cases, prescriptions, and
// subscriptions. It is composed in the container from the shared sqlc Queries and
// the subscriptions repository; it never mutates clinical data.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CaseListRow is one admin case-queue row (case + patient + intake + physician).
type CaseListRow struct {
	CaseID       uuid.UUID
	PatientID    uuid.UUID
	Product      string
	Status       string
	FlagStatus   string
	FlagSnapshot []byte
	SubmittedAt  time.Time
	Type         string
	Plan         string
	ReviewedAt   *time.Time
	// BMI is nil when the case has no intake attached (intake_id is nullable).
	BMI           *float64
	FirstName     string
	LastName      string
	DateOfBirth   time.Time
	SexAtBirth    string
	AssignedState string
	PhysicianName string
}

// CaseCounts are queue tallies over every case, independent of the page the
// caller asked for. status, flag and type counts are separate dimensions.
type CaseCounts struct {
	Total                   int
	AwaitingDoctorReview    int
	AwaitingInfo            int
	AwaitingPatientResponse int
	AwaitingCheckin         int
	Approved                int
	Rejected                int
	Completed               int
	Flagged                 int
	Reorder                 int
	ApprovedToday           int
	RejectedToday           int
	AvgOpenWaitHours        float64
}

// PatientListRow is one admin patient-roster row: the patient, their latest case,
// that case's intake, and their subscription. The subscription is what carries
// the patient's LIFECYCLE status — the case only says what a physician last did.
type PatientListRow struct {
	ID            uuid.UUID
	FirstName     string
	LastName      string
	Email         string
	DateOfBirth   time.Time
	SexAtBirth    string
	ShipState     string
	CreatedAt     time.Time
	Plan          string
	CaseStatus    string
	CaseType      string
	CaseID        string
	PhysicianName string
	StartWeightLb *float64
	GoalWeightLb  *float64
	LastActive    *time.Time

	SubscriptionStatus string
	SubscriptionPlan   string
	// 1-based months elapsed on the plan; 0 when there is no subscription.
	MonthsOnPlan  int
	NextBilling   *time.Time
	CaseCount     int
	OpenCaseCount int
}

// PatientListFilter is the roster's server-side search / filter / sort / page
// state. Sorting has to happen in SQL because the roster paginates — sorting the
// current page client-side would order 25 rows out of hundreds.
type PatientListFilter struct {
	Search *string
	// Lifecycle status to match, already resolved (subscription, else case).
	Status *string
	// Saved segment id, e.g. "refill_rejected". Applied in SQL — filtering it in
	// the browser would only ever match rows already on the current page.
	Segment *string
	SortKey string
	SortDir string
	Limit   int32
	Offset  int32
}

// Columns the roster may sort on. Anything else falls back to joined_at so a
// bad query param can never reach the ORDER BY as a silent no-op.
var patientSortKeys = map[string]bool{
	"name": true, "status": true, "plan": true,
	"state": true, "joined_at": true, "last_active": true,
}

func (f PatientListFilter) normalized() (key, dir string) {
	key, dir = f.SortKey, f.SortDir
	if !patientSortKeys[key] {
		key = "joined_at"
	}
	if dir != "asc" {
		dir = "desc"
	}
	return key, dir
}

// PatientCounts are roster tallies over EVERY patient, independent of the page
// and of the active filters — the KPI strip and tab counts must not shrink when
// the user pages or filters. PastDueByPlan carries the plan mix so the frontend
// can price MRR-at-risk (pricing lives there, not here).
type PatientCounts struct {
	Total         int
	Active        int
	Paused        int
	Canceled      int
	PastDue       int
	Denied        int
	Pending       int
	Month1        int
	Month2        int
	Segments      map[string]int
	PastDueByPlan map[string]int
}

// PatientCaseRow is one case in the patient-360 case list, with the reviewing
// physician's name already joined.
type PatientCaseRow struct {
	ID            uuid.UUID
	Product       string
	Status        string
	Type          string
	Plan          string
	SubmittedAt   time.Time
	PhysicianName string
}

// RxRow is one prescription in the patient-360 view.
type RxRow struct {
	ID            uuid.UUID
	Drug          string
	Dose          string
	PhysicianName string
	Refills       int
	Status        string
}

type Repository interface {
	ListCases(ctx context.Context, status *string, limit, offset int32) ([]CaseListRow, error)
	CountCases(ctx context.Context, status *string) (int, error)
	CaseCounts(ctx context.Context) (CaseCounts, error)
	GetCaseByID(ctx context.Context, id uuid.UUID) (*domain.Case, error)
	ListPatients(ctx context.Context, f PatientListFilter) ([]PatientListRow, error)
	CountPatients(ctx context.Context, f PatientListFilter) (int, error)
	PatientCounts(ctx context.Context) (PatientCounts, error)
	GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error)
	GetIntakeByID(ctx context.Context, id uuid.UUID) (*domain.Intake, error)
	ListCasesByPatientID(ctx context.Context, patientID uuid.UUID) ([]*domain.Case, error)
	ListPatientCases(ctx context.Context, patientID uuid.UUID) ([]PatientCaseRow, error)
	ListPrescriptionsByPatientID(ctx context.Context, patientID uuid.UUID) ([]RxRow, error)
	ListOrders(ctx context.Context, f OrderListFilter) ([]OrderListRow, error)
	CountOrders(ctx context.Context, f OrderListFilter) (int, error)
	OrderCounts(ctx context.Context) (OrderCounts, error)
	ListPharmacies(ctx context.Context) ([]PharmacyRow, error)
	PharmacyOrderCounts(ctx context.Context) ([]PharmacyCountRow, error)
	PharmacyPrepTimes(ctx context.Context) ([]PharmacyPrepRow, error)
	PharmacyThroughput(ctx context.Context) ([]PharmacyThroughputRow, error)
	PharmacyUnservedStates(ctx context.Context) ([]string, error)
	ListPharmacyEvents(ctx context.Context, limit int32) ([]PharmacyEventRow, error)
	ListPharmacyOrders(ctx context.Context, code string, limit int32) ([]PharmacyOrderRow, error)
	SetPharmacyStatus(ctx context.Context, code, status string) (*PharmacyRow, error)
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) ListCases(ctx context.Context, status *string, limit, offset int32) ([]CaseListRow, error) {
	rows, err := r.q.ListCasesAdmin(ctx, db.ListCasesAdminParams{
		Status:    status,
		RowLimit:  limit,
		RowOffset: offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]CaseListRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, CaseListRow{
			CaseID:        row.ID,
			PatientID:     mapper.PgUUIDToUUID(row.PatientID),
			Product:       row.Product,
			Status:        row.Status,
			FlagStatus:    row.FlagStatus,
			FlagSnapshot:  row.FlagSnapshot,
			SubmittedAt:   row.SubmittedAt,
			Type:          row.Type,
			Plan:          row.Plan,
			ReviewedAt:    mapper.PgTimestamptzToTimePtr(row.ReviewedAt),
			BMI:           mapper.PgNumericToFloatPtr(row.Bmi),
			FirstName:     row.FirstName,
			LastName:      row.LastName,
			DateOfBirth:   row.DateOfBirth.Time,
			SexAtBirth:    row.SexAtBirth,
			AssignedState: row.AssignedState,
			PhysicianName: resolveName(row.PhysicianFirstName, row.PhysicianLastName),
		})
	}
	return out, nil
}

func (r *repository) CaseCounts(ctx context.Context) (CaseCounts, error) {
	row, err := r.q.CaseCountsAdmin(ctx)
	if err != nil {
		return CaseCounts{}, err
	}
	return CaseCounts{
		Total:                   int(row.Total),
		AwaitingDoctorReview:    int(row.AwaitingDoctorReview),
		AwaitingInfo:            int(row.AwaitingInfo),
		AwaitingPatientResponse: int(row.AwaitingPatientResponse),
		AwaitingCheckin:         int(row.AwaitingCheckin),
		Approved:                int(row.Approved),
		Rejected:                int(row.Rejected),
		Completed:               int(row.Completed),
		Flagged:                 int(row.Flagged),
		Reorder:                 int(row.Reorder),
		ApprovedToday:           int(row.ApprovedToday),
		RejectedToday:           int(row.RejectedToday),
		AvgOpenWaitHours:        row.AvgOpenWaitHours,
	}, nil
}

func (r *repository) CountCases(ctx context.Context, status *string) (int, error) {
	n, err := r.q.CountCasesAdmin(ctx, status)
	return int(n), err
}

func (r *repository) GetCaseByID(ctx context.Context, id uuid.UUID) (*domain.Case, error) {
	row, err := r.q.GetCaseByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrCaseNotFound
		}
		return nil, err
	}
	return mapper.DBCaseToDomain(row), nil
}

func (r *repository) ListPatients(ctx context.Context, f PatientListFilter) ([]PatientListRow, error) {
	sortKey, sortDir := f.normalized()
	rows, err := r.q.ListPatientsAdmin(ctx, db.ListPatientsAdminParams{
		Search:    f.Search,
		Status:    f.Status,
		Segment:   f.Segment,
		SortKey:   sortKey,
		SortDir:   sortDir,
		RowLimit:  f.Limit,
		RowOffset: f.Offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]PatientListRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, PatientListRow{
			ID:            row.ID,
			FirstName:     row.FirstName,
			LastName:      row.LastName,
			Email:         row.Email,
			DateOfBirth:   row.DateOfBirth.Time,
			SexAtBirth:    row.SexAtBirth,
			ShipState:     row.ShipState,
			CreatedAt:     row.CreatedAt,
			Plan:          row.Plan,
			CaseStatus:    row.CaseStatus,
			CaseType:      row.CaseType,
			CaseID:        row.CaseID,
			PhysicianName: resolveName(row.PhysicianFirstName, row.PhysicianLastName),
			StartWeightLb: mapper.PgNumericToFloatPtr(row.WeightLb),
			GoalWeightLb:  goalFromAnswers(row.Answers),
			LastActive:    mapper.PgTimestamptzToTimePtr(row.UserUpdatedAt),

			SubscriptionStatus: row.SubscriptionStatus,
			SubscriptionPlan:   row.SubscriptionPlan,
			MonthsOnPlan:       int(row.MonthsOnPlan),
			NextBilling:        mapper.PgTimestamptzToTimePtr(row.SubscriptionCurrentPeriodEnd),
			CaseCount:          int(row.CaseCount),
			OpenCaseCount:      int(row.OpenCaseCount),
		})
	}
	return out, nil
}

func (r *repository) CountPatients(ctx context.Context, f PatientListFilter) (int, error) {
	n, err := r.q.CountPatientsAdmin(ctx, db.CountPatientsAdminParams{
		Search:  f.Search,
		Status:  f.Status,
		Segment: f.Segment,
	})
	return int(n), err
}

func (r *repository) PatientCounts(ctx context.Context) (PatientCounts, error) {
	row, err := r.q.PatientCountsAdmin(ctx)
	if err != nil {
		return PatientCounts{}, err
	}
	return PatientCounts{
		Total:    int(row.Total),
		Active:   int(row.Active),
		Paused:   int(row.Paused),
		Canceled: int(row.Canceled),
		PastDue:  int(row.PastDue),
		Denied:   int(row.Denied),
		Pending:  int(row.Pending),
		Month1:   int(row.Month1),
		Month2:   int(row.Month2),
		Segments: map[string]int{
			"month2_risk":     int(row.SegMonth2Risk),
			"checkin_due":     int(row.SegCheckinDue),
			"checkin_overdue": int(row.SegCheckinOverdue),
			"refill_rejected": int(row.SegRefillRejected),
			"winback":         int(row.SegWinback),
			"payment_failed":  int(row.SegPaymentFailed),
			"no_portal_14d":   int(row.SegNoPortal14d),
		},
		PastDueByPlan: map[string]int{
			"monthly":      int(row.PastDueMonthly),
			"three_month":  int(row.PastDueThreeMonth),
			"six_month":    int(row.PastDueSixMonth),
			"twelve_month": int(row.PastDueTwelveMonth),
		},
	}, nil
}

func (r *repository) GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error) {
	row, err := r.q.GetPatientByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPatientNotFound
		}
		return nil, err
	}
	return mapper.DBPatientToDomain(row), nil
}

func (r *repository) GetIntakeByID(ctx context.Context, id uuid.UUID) (*domain.Intake, error) {
	row, err := r.q.GetIntakeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrIntakeNotFound
		}
		return nil, err
	}
	return mapper.DBIntakeToDomain(row), nil
}

func (r *repository) ListCasesByPatientID(ctx context.Context, patientID uuid.UUID) ([]*domain.Case, error) {
	rows, err := r.q.ListCasesByPatientID(ctx, mapper.UUIDToPgUUID(patientID))
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Case, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapper.DBCaseToDomain(row))
	}
	return out, nil
}

func (r *repository) ListPatientCases(ctx context.Context, patientID uuid.UUID) ([]PatientCaseRow, error) {
	rows, err := r.q.ListCasesByPatientIDAdmin(ctx, mapper.UUIDToPgUUID(patientID))
	if err != nil {
		return nil, err
	}
	out := make([]PatientCaseRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, PatientCaseRow{
			ID:            row.ID,
			Product:       row.Product,
			Status:        row.Status,
			Type:          row.Type,
			Plan:          row.Plan,
			SubmittedAt:   row.SubmittedAt,
			PhysicianName: resolveName(row.PhysicianFirstName, row.PhysicianLastName),
		})
	}
	return out, nil
}

func (r *repository) ListPrescriptionsByPatientID(ctx context.Context, patientID uuid.UUID) ([]RxRow, error) {
	rows, err := r.q.ListPrescriptionsByPatientID(ctx, patientID)
	if err != nil {
		return nil, err
	}
	out := make([]RxRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, RxRow{
			ID:            row.ID,
			Drug:          row.Molecule,
			Dose:          row.Strength,
			PhysicianName: resolveName(row.PhysicianFirstName, row.PhysicianLastName),
			Refills:       int(row.Refills),
			Status:        row.TransmissionStatus,
		})
	}
	return out, nil
}

// resolveName joins a nullable first/last name, or "Unassigned" when absent (a
// case whose reviewing physician isn't set yet).
func resolveName(first, last *string) string {
	parts := make([]string, 0, 2)
	if first != nil && *first != "" {
		parts = append(parts, *first)
	}
	if last != nil && *last != "" {
		parts = append(parts, *last)
	}
	if len(parts) == 0 {
		return "Unassigned"
	}
	return strings.Join(parts, " ")
}

// goalFromAnswers pulls goalWeightLbs out of the intake answers JSONB (number or
// numeric string), returning nil when absent.
func goalFromAnswers(raw []byte) *float64 {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	v, ok := m["goalWeightLbs"]
	if !ok {
		return nil
	}
	s := strings.Trim(strings.TrimSpace(string(v)), `"`)
	if s == "" || s == "null" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

// OrderListRow is one admin fulfillment row: the pharmacy order, the prescription
// it ships, the patient it ships to, and the subscription that paid for it.
type OrderListRow struct {
	ID                uuid.UUID
	ReferenceID       string
	ExternalOrderID   *string
	State             string
	TransmitStatus    string
	FulfillmentStatus *string
	PharmacyCode      string
	TrackingNumber    *string
	LastError         *string
	TransmitAttempts  int
	PlacedAt          time.Time
	TransmittedAt     *time.Time
	ShippedAt         *time.Time
	DeliveredAt       *time.Time

	PatientID    uuid.UUID
	PatientName  string
	PatientEmail string
	PatientPhone *string
	ShipStreet   string
	ShipApt      string
	ShipCity     string
	ShipState    string
	ShipZip      string

	CaseID        uuid.UUID
	CaseType      string
	Plan          string
	PhysicianName string

	PrescriptionID uuid.UUID
	Molecule       string
	Strength       string
	DoseOption     string
	DaysSupply     int
	Refills        int
	Additive       string
	Sig            string
	Lines          []domain.DoseLine
	RefillNumber   int

	SubscriptionStatus string
	AmountCents        *int32
	CardLast4          *string
	CardBrand          *string
	RefundedAt         *time.Time
	RefundAmountCents  *int32
	PriorityReview     bool
	ShippingProtection bool
}

// OrderCounts are fulfillment tallies over every order, independent of the page
// and the active filter.
type OrderCounts struct {
	Total             int
	Pending           int
	Sent              int
	AtPharmacy        int
	Shipped           int
	Delivered         int
	Failed            int
	PlacedToday       int
	RevenueTodayCents int64
	AvgHoursToShip    float64
}

// OrderListFilter is the roster's server-side state filter, search and paging.
// Filtering runs in SQL because the list paginates.
type OrderListFilter struct {
	// One of the six resolved states, e.g. "shipped". Nil means all.
	State    *string
	Pharmacy *string
	Search   *string
	Limit    int32
	Offset   int32
}

func (r *repository) ListOrders(ctx context.Context, f OrderListFilter) ([]OrderListRow, error) {
	rows, err := r.q.ListOrdersAdmin(ctx, db.ListOrdersAdminParams{
		State:     f.State,
		Pharmacy:  f.Pharmacy,
		Search:    f.Search,
		RowLimit:  f.Limit,
		RowOffset: f.Offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]OrderListRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, OrderListRow{
			ID:                row.ID,
			ReferenceID:       row.ReferenceID,
			ExternalOrderID:   row.ExternalOrderID,
			State:             row.OrderState,
			TransmitStatus:    row.TransmitStatus,
			FulfillmentStatus: row.FulfillmentStatus,
			PharmacyCode:      row.PharmacyCode,
			TrackingNumber:    row.TrackingNumber,
			LastError:         row.LastError,
			TransmitAttempts:  int(row.TransmitAttempts),
			PlacedAt:          row.CreatedAt,
			TransmittedAt:     mapper.PgTimestamptzToTimePtr(row.TransmittedAt),
			ShippedAt:         mapper.PgTimestamptzToTimePtr(row.ShippedAt),
			DeliveredAt:       mapper.PgTimestamptzToTimePtr(row.DeliveredAt),

			PatientID:    row.PatientID,
			PatientName:  strings.TrimSpace(row.FirstName + " " + row.LastName),
			PatientEmail: row.Email,
			PatientPhone: row.Phone,
			ShipStreet:   row.ShipStreet,
			ShipApt:      row.ShipApt,
			ShipCity:     row.ShipCity,
			ShipState:    row.ShipState,
			ShipZip:      row.ShipZip,

			CaseID:        row.CaseID,
			CaseType:      row.CaseType,
			Plan:          row.Plan,
			PhysicianName: resolveName(row.PhysicianFirstName, row.PhysicianLastName),

			PrescriptionID: row.PrescriptionID,
			Molecule:       row.Molecule,
			Strength:       row.Strength,
			DoseOption:     derefString(row.DoseOption),
			DaysSupply:     int(row.DaysSupply),
			Refills:        int(row.Refills),
			Additive:       row.Carrier,
			Sig:            row.Sig,
			Lines:          decodeDoseLines(row.Lines),
			RefillNumber:   int(row.RefillNumber),

			SubscriptionStatus: row.SubscriptionStatus,
			AmountCents:        row.AmountCents,
			CardLast4:          row.CardLast4,
			CardBrand:          row.CardBrand,
			RefundedAt:         mapper.PgTimestamptzToTimePtr(row.RefundedAt),
			RefundAmountCents:  row.RefundAmountCents,
			PriorityReview:     row.PriorityReview,
			ShippingProtection: row.ShippingProtection,
		})
	}
	return out, nil
}

func (r *repository) CountOrders(ctx context.Context, f OrderListFilter) (int, error) {
	n, err := r.q.CountOrdersAdmin(ctx, db.CountOrdersAdminParams{
		State:    f.State,
		Pharmacy: f.Pharmacy,
		Search:   f.Search,
	})
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func (r *repository) OrderCounts(ctx context.Context) (OrderCounts, error) {
	row, err := r.q.OrderCountsAdmin(ctx)
	if err != nil {
		return OrderCounts{}, err
	}
	return OrderCounts{
		Total:             int(row.Total),
		Pending:           int(row.Pending),
		Sent:              int(row.Sent),
		AtPharmacy:        int(row.AtPharmacy),
		Shipped:           int(row.Shipped),
		Delivered:         int(row.Delivered),
		Failed:            int(row.Failed),
		PlacedToday:       int(row.PlacedToday),
		RevenueTodayCents: row.RevenueTodayCents,
		AvgHoursToShip:    row.AvgHoursToShip,
	}, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// decodeDoseLines reads the prescription's stored lines JSONB. A malformed value
// yields no lines rather than failing the whole roster — the row is still useful
// without its line items.
func decodeDoseLines(raw []byte) []domain.DoseLine {
	if len(raw) == 0 {
		return nil
	}
	var lines []domain.DoseLine
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil
	}
	return lines
}
