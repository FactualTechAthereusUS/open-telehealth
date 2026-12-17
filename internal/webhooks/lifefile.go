package webhooks

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacygateway"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacyorders"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/service/messaging"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const lifeFilePharmacyCode = "lifefile"

// CaseCompleter closes a shipped prescription's case (interface segregation —
// wired to cases.Repository in the container).
type CaseCompleter interface {
	CompleteByPrescriptionID(ctx context.Context, prescriptionID uuid.UUID) (*domain.Case, error)
}

// ShippingNotifier emails the patient that their box left the pharmacy. The
// patient is resolved with the package's existing PatientLookup (see stripe.go).
type ShippingNotifier interface {
	SendShippingConfirmation(ctx context.Context, patient *domain.Patient, d messaging.ShippingDetails) error
}

// estimatedTransitDays is how far out the shipping email dates "Est. delivery".
// LifeFile never reports delivery, so this is a display estimate only.
const estimatedTransitDays = 4

// LifeFileHandler receives LifeFile's LifeFile Data Push order-status webhooks.
type LifeFileHandler struct {
	verifier    *Verifier
	gateway     pharmacygateway.PharmacyGateway
	orders      pharmacyorders.Repository
	cases       CaseCompleter
	patients    PatientLookup
	mailer      ShippingNotifier
	environment string // which token to authenticate against, e.g. "production"
}

func NewLifeFileHandler(v *Verifier, g pharmacygateway.PharmacyGateway, orders pharmacyorders.Repository, cases CaseCompleter, patients PatientLookup, mailer ShippingNotifier, environment string) *LifeFileHandler {
	return &LifeFileHandler{verifier: v, gateway: g, orders: orders, cases: cases, patients: patients, mailer: mailer, environment: environment}
}

// OrderStatus handles POST /webhooks/lifefile/order-status. Auth is BasicAuth;
// the password is the shared secret we issued LifeFile.
func (h *LifeFileHandler) OrderStatus(c *gin.Context) {
	_, password, ok := c.Request.BasicAuth()
	if !ok {
		slog.Warn("lifefile webhook rejected", "reason", "missing_credentials")
		c.Header("WWW-Authenticate", "Basic")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing credentials"})
		return
	}
	valid, err := h.verifier.Verify(c.Request.Context(), lifeFilePharmacyCode, h.environment, password)
	if err != nil {
		slog.Error("lifefile webhook auth check failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "auth check failed"})
		return
	}
	if !valid {
		slog.Warn("lifefile webhook rejected", "reason", "invalid_credentials")
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		slog.Warn("lifefile webhook rejected", "reason", "unreadable_body", "error", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "unreadable body"})
		return
	}

	pharmacygateway.DebugBlock("LIFEFILE  →  YOUR COMPANY   WEBHOOK DATA PUSH", body)

	updates, err := h.gateway.ParseWebhook(nil, body)
	if err != nil {
		// Log the error only, never the body — the payload carries patient PHI.
		slog.Warn("lifefile webhook rejected", "reason", "unparseable_payload", "error", err, "body_bytes", len(body))
		c.JSON(http.StatusBadRequest, gin.H{"error": "unparseable payload"})
		return
	}

	slog.Info("lifefile webhook received", "updates", len(updates))

	// Always 200 — LifeFile does NOT retry a failed push (confirmed by Chad), so a
	// 500 recovers nothing and just risks them flagging our endpoint as broken. A
	// dropped update self-corrects: statuses arrive as a sequence (Scheduled → … →
	// Shipped), so the next push overwrites a missed one. Only a dropped final
	// "Shipped" needs a manual look in the LifeFile portal. Errors are logged loudly.
	for _, u := range updates {
		if u.ReferenceID == "" {
			continue
		}
		var tracking *string
		if u.TrackingNumber != "" {
			t := u.TrackingNumber
			tracking = &t
		}
		order, err := h.orders.UpdateFulfillment(c.Request.Context(), u.ReferenceID, string(u.Status), tracking, u.Raw)
		if err != nil {
			// Log without PHI (reference_id and status are non-PHI).
			if errors.Is(err, domain.ErrPharmacyOrderNotFound) {
				slog.Warn("lifefile webhook update skipped", "reason", "unknown_reference", "reference_id", u.ReferenceID, "status", string(u.Status))
			} else {
				slog.Error("lifefile webhook update failed", "reference_id", u.ReferenceID, "status", string(u.Status), "error", err)
			}
			continue
		}
		slog.Info("lifefile webhook fulfillment updated", "reference_id", u.ReferenceID, "status", string(u.Status), "has_tracking", tracking != nil)
		// Box picked up by the carrier → close the case. reference_id is the
		// prescription id; the approved-only guard makes redeliveries no-ops.
		if u.Status == pharmacygateway.StatusShipped {
			if prescriptionID, err := uuid.Parse(u.ReferenceID); err == nil {
				caseObj, err := h.cases.CompleteByPrescriptionID(c.Request.Context(), prescriptionID)
				if err != nil && !errors.Is(err, domain.ErrCaseNotFound) {
					slog.Error("lifefile webhook case complete failed", "reference_id", u.ReferenceID, "error", err)
				} else if err == nil {
					slog.Info("lifefile webhook case completed", "reference_id", u.ReferenceID)
					h.notifyShipped(caseObj, order, u)
				}
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// notifyShipped emails the patient that their box left the pharmacy. Async and
// best-effort: the pharmacy has already shipped, so a mail failure must never turn
// into a non-200 (LifeFile does not retry). Runs on its own context because the
// request's is cancelled as soon as we ack. Only non-PHI is logged.
func (h *LifeFileHandler) notifyShipped(caseObj *domain.Case, order *domain.PharmacyOrder, u pharmacygateway.StatusUpdate) {
	if h.mailer == nil || h.patients == nil || caseObj == nil {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		patient, err := h.patients.GetPatientByID(ctx, caseObj.PatientID)
		if err != nil {
			slog.Error("shipping email: patient lookup failed", "reference_id", u.ReferenceID, "error", err)
			return
		}

		shippedAt := time.Now()
		if order != nil && order.ShippedAt != nil {
			shippedAt = *order.ShippedAt
		}
		d := messaging.ShippingDetails{
			TrackingNumber: u.TrackingNumber,
			Carrier:        u.DeliveryService,
			ShippedAt:      shippedAt,
			EstDelivery:    shippedAt.AddDate(0, 0, estimatedTransitDays),
		}
		if order != nil {
			d.OrderPlacedAt = order.CreatedAt
		}
		if caseObj.ReviewedAt != nil {
			d.ReviewedAt = *caseObj.ReviewedAt
		}

		if err := h.mailer.SendShippingConfirmation(ctx, patient, d); err != nil {
			slog.Error("shipping email: send failed", "reference_id", u.ReferenceID, "error", err)
			return
		}
		slog.Info("shipping email sent", "reference_id", u.ReferenceID)
	}()
}
