package transmit

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacygateway"

	"github.com/google/uuid"
)

// Interface slices of the repositories the transmitter needs (interface
// segregation — wired to the full repos in the container).

type OrdersStore interface {
	ListPending(ctx context.Context, limit int) ([]domain.PharmacyOrder, error)
	MarkSent(ctx context.Context, id uuid.UUID, externalOrderID *string, rawRequest, rawResponse []byte) (*domain.PharmacyOrder, error)
	MarkFailed(ctx context.Context, id uuid.UUID, errMsg string) (*domain.PharmacyOrder, error)
}

type PrescriptionLookup interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Prescription, error)
}

type PatientLookup interface {
	GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error)
}

type PhysicianLookup interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Physician, error)
}

type CaseLookup interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Case, error)
}

// Transmitter is the outbox job: each run drains pending pharmacy_orders,
// builds the LifeFile order for each, and submits it through the gateway.
// Failures are marked with the error and retried on later runs (the outbox
// query bounds attempts), so a pharmacy outage or restart never loses an order.
type Transmitter struct {
	orders        OrdersStore
	prescriptions PrescriptionLookup
	patients      PatientLookup
	physicians    PhysicianLookup
	cases         CaseLookup
	gateway       pharmacygateway.PharmacyGateway
	batchSize     int
}

func NewTransmitter(
	orders OrdersStore,
	prescriptions PrescriptionLookup,
	patients PatientLookup,
	physicians PhysicianLookup,
	cases CaseLookup,
	gateway pharmacygateway.PharmacyGateway,
) *Transmitter {
	return &Transmitter{
		orders: orders, prescriptions: prescriptions, patients: patients,
		physicians: physicians, cases: cases, gateway: gateway, batchSize: 10,
	}
}

// RunOnce processes one outbox batch. It is the ticker worker's job function.
// No PHI in any log line — ids and statuses only.
func (t *Transmitter) RunOnce(ctx context.Context) error {
	orders, err := t.orders.ListPending(ctx, t.batchSize)
	if err != nil {
		return fmt.Errorf("list pending: %w", err)
	}
	for _, o := range orders {
		if err := t.submit(ctx, o); err != nil {
			slog.Error("pharmacy transmit failed", "order_id", o.ID, "reference_id", o.ReferenceID, "error", err)
			if _, markErr := t.orders.MarkFailed(ctx, o.ID, err.Error()); markErr != nil {
				slog.Error("pharmacy transmit mark-failed error", "order_id", o.ID, "error", markErr)
			}
			continue
		}
		slog.Info("pharmacy order sent", "order_id", o.ID, "reference_id", o.ReferenceID)
	}
	return nil
}

func (t *Transmitter) submit(ctx context.Context, o domain.PharmacyOrder) error {
	if o.PharmacyCode != t.gateway.Code() {
		return fmt.Errorf("no gateway for pharmacy %q", o.PharmacyCode)
	}
	p, err := t.prescriptions.GetByID(ctx, o.PrescriptionID)
	if err != nil {
		return fmt.Errorf("load prescription: %w", err)
	}
	patient, err := t.patients.GetPatientByID(ctx, p.PatientID)
	if err != nil {
		return fmt.Errorf("load patient: %w", err)
	}
	phys, err := t.physicians.GetByID(ctx, p.PhysicianID)
	if err != nil {
		return fmt.Errorf("load physician: %w", err)
	}
	c, err := t.cases.GetByID(ctx, p.CaseID)
	if err != nil {
		return fmt.Errorf("load case: %w", err)
	}

	// message.id must be a unique int (LifeFile). UnixNano (not Unix seconds) so two
	// sends in the same second — or a retry — never collide. referenceId (the
	// prescription id) stays the stable per-order key; message.id is per-send.
	order, err := BuildOrder(p, patient, phys, c.AssignedState, o.ReferenceID, int(time.Now().UnixNano()), uuid.NewString)
	if err != nil {
		return err
	}

	result, err := t.gateway.SubmitOrder(ctx, order)
	if err != nil {
		return fmt.Errorf("submit: %w", err)
	}

	// raw_request stores our normalized order for audit; the gateway's exact wire
	// body is reproducible from it.
	rawReq, _ := json.Marshal(order)
	var extID *string
	if result.ExternalOrderID != "" {
		extID = &result.ExternalOrderID
	}
	if _, err := t.orders.MarkSent(ctx, o.ID, extID, rawReq, result.Raw); err != nil {
		// The order DID reach the pharmacy — surface loudly; the bounded retry
		// would double-submit otherwise.
		return fmt.Errorf("sent but mark-sent failed (pharmacy orderId=%s): %w", result.ExternalOrderID, err)
	}
	return nil
}
