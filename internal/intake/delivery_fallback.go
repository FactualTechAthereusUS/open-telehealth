package intake

import (
	"context"
	"errors"
	"log"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// DeliveryFallbackDays is how long after carrier pickup we assume the box arrived.
// The portal prompt is the accurate path; this is the safety net so a patient who
// never logs in still gets their first-injection guidance.
const DeliveryFallbackDays = 5

// deliveryFallbackBatch caps one tick so a backlog can't blow up a single run.
const deliveryFallbackBatch = 50

// SendDeliveryFallback emails the first-injection guidance for boxes shipped more
// than DeliveryFallbackDays ago whose patient never confirmed delivery in the portal.
//
// Safe to run repeatedly: each order's email is claimed via ClaimDeliveryEmail, so a
// box is only ever emailed once — whether the patient confirmed or this fired first.
// One order failing never stops the batch.
func (s *service) SendDeliveryFallback(ctx context.Context) error {
	orders, err := s.orders.ListAwaitingDeliveryEmail(ctx, DeliveryFallbackDays, deliveryFallbackBatch)
	if err != nil {
		return err
	}

	for i := range orders {
		order := orders[i]

		// Claim first: no row back means it was already sent (patient confirmed).
		if _, err := s.orders.ClaimDeliveryEmail(ctx, order.ID); err != nil {
			if !errors.Is(err, domain.ErrPharmacyOrderNotFound) {
				log.Printf("delivery fallback: claim failed order=%s: %v", order.ID, err)
			}
			continue
		}

		rx, err := s.rx.GetByID(ctx, order.PrescriptionID)
		if err != nil {
			log.Printf("delivery fallback: prescription lookup failed order=%s: %v", order.ID, err)
			continue
		}
		patient, err := s.patients.GetPatientByID(ctx, rx.PatientID)
		if err != nil {
			log.Printf("delivery fallback: patient lookup failed order=%s: %v", order.ID, err)
			continue
		}
		if s.mailer == nil {
			continue
		}
		if err := s.mailer.SendDeliveryConfirmation(ctx, patient); err != nil {
			log.Printf("delivery fallback: send failed order=%s: %v", order.ID, err)
			continue
		}
		log.Printf("delivery fallback: guidance email sent order=%s", order.ID)
	}
	return nil
}
