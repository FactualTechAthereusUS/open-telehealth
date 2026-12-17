package admin

import (
	"context"
	"errors"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PharmacyRow is one partner in the admin pharmacy console: the identity, the
// routing config that decides whether it can fill anything, and its policy.
//
// HasPolicy separates "configured with zeroes" from "never configured" — Partner B
// and Partner C have no pharmacy_policies row at all, and showing them a 0-day BUD
// would read as a rule rather than a gap.
type PharmacyRow struct {
	Code          string
	Name          string
	Integration   string
	Status        string
	CreatedAt     time.Time
	StatesCovered int
	// Products this partner has an active formulation for. Empty means it is
	// configured but the routing resolver will never select it.
	Products  []string
	IsPrimary bool

	HasPolicy       bool
	HonorsRefills   bool
	SealedBudDays   int
	PunctureBudDays int
	MaxRxPerMonth   int
}

// PharmacyCountRow is one distinct fulfillment-lifecycle combination for a
// partner. The service folds these into maps rather than the repository naming
// each status, so the enums live only in the database.
type PharmacyCountRow struct {
	PharmacyCode      string
	TransmitStatus    string
	FulfillmentStatus string
	Delivered         bool
	Shipped           bool
	Orders            int
}

// PharmacyPrepRow carries the two ingredients of an average, not the average.
// Summing hours and count separately lets the caller blend partners correctly.
type PharmacyPrepRow struct {
	PharmacyCode  string
	ShippedOrders int
	PrepHoursSum  float64
}

type PharmacyThroughputRow struct {
	PharmacyCode string
	Day          time.Time
	Orders       int
}

// PharmacyEventRow is one moment in a fulfillment record's life. Kind is one of
// transmitted / status / shipped / delivered / failed; Detail's meaning follows
// from Kind (their order id, the pushed status, a tracking number, an error).
type PharmacyEventRow struct {
	PharmacyCode string
	Kind         string
	At           time.Time
	ReferenceID  string
	Detail       string
}

// PharmacyOrderRow is the transmission projection of a fulfillment record —
// what we sent, what they answered, where it is. Deliberately not the
// customer-facing order shape, which carries plan and money instead.
type PharmacyOrderRow struct {
	ID                uuid.UUID
	ReferenceID       string
	ExternalOrderID   string
	TransmitStatus    string
	FulfillmentStatus string
	TrackingNumber    string
	TransmitAttempts  int
	LastError         string
	CreatedAt         time.Time
	TransmittedAt     *time.Time
	ShippedAt         *time.Time
	DeliveredAt       *time.Time
	Molecule          string
	Strength          string
	FirstName         string
	LastName          string
}

func (r *repository) ListPharmacies(ctx context.Context) ([]PharmacyRow, error) {
	rows, err := r.q.ListPharmaciesAdmin(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PharmacyRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, PharmacyRow{
			Code:            row.Code,
			Name:            row.Name,
			Integration:     row.Integration,
			Status:          row.Status,
			CreatedAt:       row.CreatedAt,
			StatesCovered:   int(row.StatesCovered),
			Products:        row.Products,
			IsPrimary:       row.IsPrimary,
			HasPolicy:       row.HasPolicy,
			HonorsRefills:   row.HonorsRefills,
			SealedBudDays:   int(row.SealedBudDays),
			PunctureBudDays: int(row.PunctureBudDays),
			MaxRxPerMonth:   int(row.MaxRxPerMonth),
		})
	}
	return out, nil
}

func (r *repository) PharmacyOrderCounts(ctx context.Context) ([]PharmacyCountRow, error) {
	rows, err := r.q.PharmacyOrderCountsAdmin(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PharmacyCountRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, PharmacyCountRow{
			PharmacyCode:      row.PharmacyCode,
			TransmitStatus:    row.TransmitStatus,
			FulfillmentStatus: row.FulfillmentStatus,
			Delivered:         row.Delivered,
			Shipped:           row.Shipped,
			Orders:            int(row.Orders),
		})
	}
	return out, nil
}

func (r *repository) PharmacyPrepTimes(ctx context.Context) ([]PharmacyPrepRow, error) {
	rows, err := r.q.PharmacyPrepTimeAdmin(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PharmacyPrepRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, PharmacyPrepRow{
			PharmacyCode:  row.PharmacyCode,
			ShippedOrders: int(row.ShippedOrders),
			PrepHoursSum:  row.PrepHoursSum,
		})
	}
	return out, nil
}

func (r *repository) PharmacyThroughput(ctx context.Context) ([]PharmacyThroughputRow, error) {
	rows, err := r.q.PharmacyThroughput30dAdmin(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PharmacyThroughputRow, 0, len(rows))
	for _, row := range rows {
		day := mapper.PgDateToTimePtr(row.Day)
		if day == nil {
			continue
		}
		out = append(out, PharmacyThroughputRow{
			PharmacyCode: row.Code,
			Day:          *day,
			Orders:       int(row.Orders),
		})
	}
	return out, nil
}

func (r *repository) ListPharmacyEvents(ctx context.Context, limit int32) ([]PharmacyEventRow, error) {
	rows, err := r.q.ListPharmacyEventsAdmin(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]PharmacyEventRow, 0, len(rows))
	for _, row := range rows {
		at := mapper.PgTimestamptzToTimePtr(row.At)
		if at == nil {
			continue
		}
		out = append(out, PharmacyEventRow{
			PharmacyCode: row.PharmacyCode,
			Kind:         row.Kind,
			At:           *at,
			ReferenceID:  row.ReferenceID,
			Detail:       row.Detail,
		})
	}
	return out, nil
}

func (r *repository) PharmacyUnservedStates(ctx context.Context) ([]string, error) {
	return r.q.PharmacyUnservedStatesAdmin(ctx)
}

func (r *repository) ListPharmacyOrders(ctx context.Context, code string, limit int32) ([]PharmacyOrderRow, error) {
	rows, err := r.q.ListPharmacyOrdersAdmin(ctx, db.ListPharmacyOrdersAdminParams{
		PharmacyCode: code,
		Limit:        limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]PharmacyOrderRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, PharmacyOrderRow{
			ID:                row.ID,
			ReferenceID:       row.ReferenceID,
			ExternalOrderID:   row.ExternalOrderID,
			TransmitStatus:    row.TransmitStatus,
			FulfillmentStatus: row.FulfillmentStatus,
			TrackingNumber:    row.TrackingNumber,
			TransmitAttempts:  int(row.TransmitAttempts),
			LastError:         row.LastError,
			CreatedAt:         row.CreatedAt,
			TransmittedAt:     mapper.PgTimestamptzToTimePtr(row.TransmittedAt),
			ShippedAt:         mapper.PgTimestamptzToTimePtr(row.ShippedAt),
			DeliveredAt:       mapper.PgTimestamptzToTimePtr(row.DeliveredAt),
			Molecule:          row.Molecule,
			Strength:          row.Strength,
			FirstName:         row.FirstName,
			LastName:          row.LastName,
		})
	}
	return out, nil
}

// SetPharmacyStatus flips the partner's routing switch. Returns
// domain.ErrPharmacyNotFound when the code matches nothing, so a typo in the URL
// is a 404 rather than a silent no-op.
func (r *repository) SetPharmacyStatus(ctx context.Context, code, status string) (*PharmacyRow, error) {
	if _, err := r.q.SetPharmacyStatusAdmin(ctx, db.SetPharmacyStatusAdminParams{
		Code:   code,
		Status: status,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPharmacyNotFound
		}
		return nil, err
	}
	// Re-read through the roster query so the caller gets the same derived shape
	// (coverage, products, policy) it would get from the list endpoint.
	rows, err := r.ListPharmacies(ctx)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].Code == code {
			return &rows[i], nil
		}
	}
	return nil, domain.ErrPharmacyNotFound
}
