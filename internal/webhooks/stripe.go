package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/attribution"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/billing"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/cases"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/meta"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/payments"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/subscriptions"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Transactor runs the subscription flip + case advance in one transaction.
type Transactor interface {
	RunInTx(ctx context.Context, fn func(pgx.Tx) error) error
}

// PatientLookup + PriceLookup are the slices the Meta Purchase event needs (PII to
// hash + the generic plan label). Wired to patients/pricing repos in the container.
type PatientLookup interface {
	GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error)
}
type PriceLookup interface {
	GetPrice(ctx context.Context, product domain.Product, plan domain.Plan) (*domain.PlanPrice, error)
}

// ReorderSpawner creates the next box when a renewal invoice is paid. Wired to the
// cases service in the container.
type ReorderSpawner interface {
	SpawnReorderForRenewal(ctx context.Context, stripeSubID, invoiceID string) error
}

// OrderConfirmationSender emails the checkout receipt once invoice.paid confirms the
// first charge. Wired to the messaging service in the container.
type OrderConfirmationSender interface {
	SendOrderConfirmation(ctx context.Context, patient *domain.Patient, sub *domain.Subscription) error
}

// PaymentFailedSender emails the patient when a renewal charge is declined. Wired to
// the messaging service in the container.
type PaymentFailedSender interface {
	SendPaymentFailed(ctx context.Context, patient *domain.Patient, sub *domain.Subscription) error
}

// WelcomeEmailSender sends the post-checkout welcome email, embedding a one-time
// set-password link for a passwordless (checkout-provisioned) account so the patient
// can set their password from any device. Wired to the auth service in the container.
type WelcomeEmailSender interface {
	SendWelcomeWithPasswordSetup(ctx context.Context, email string) error
}

// StripeHandler receives Stripe's signed webhook events. This is the source of
// truth for payment: a case only advances to the doctor's review queue once
// Stripe confirms the first invoice was paid — never because the browser said so.
type StripeHandler struct {
	gateway payments.Gateway
	subs    subscriptions.Repository
	cases   cases.Repository
	tx      Transactor

	attrib      attribution.Repository
	meta        meta.Tracker
	patients    PatientLookup
	pricing     PriceLookup
	reorders    ReorderSpawner
	mailer      OrderConfirmationSender
	dunner      PaymentFailedSender
	welcomer    WelcomeEmailSender
	billing     billing.Repository
	metaEnabled bool
}

func NewStripeHandler(g payments.Gateway, subs subscriptions.Repository, casesRepo cases.Repository, tx Transactor,
	attrib attribution.Repository, metaTracker meta.Tracker, patients PatientLookup, pricing PriceLookup, reorders ReorderSpawner, mailer OrderConfirmationSender, dunner PaymentFailedSender, welcomer WelcomeEmailSender, billingRepo billing.Repository, metaEnabled bool) *StripeHandler {
	return &StripeHandler{
		gateway: g, subs: subs, cases: casesRepo, tx: tx,
		attrib: attrib, meta: metaTracker, patients: patients, pricing: pricing, reorders: reorders, mailer: mailer, dunner: dunner, welcomer: welcomer, billing: billingRepo, metaEnabled: metaEnabled,
	}
}

// Handle handles POST /webhooks/stripe. The raw body is verified against the
// Stripe-Signature header (no JWT — the signature IS the auth). Unhandled event
// types return 200 so Stripe stops retrying them.
func (h *StripeHandler) Handle(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unreadable body"})
		return
	}

	event, err := h.gateway.VerifyWebhook(body, c.GetHeader("Stripe-Signature"))
	if err != nil {
		// Bad or missing signature: reject. Never trust an unverified body.
		log.Printf("stripe webhook: verify failed: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
		return
	}

	switch event.Type {
	case "setup_intent.succeeded":
		if err := h.handleSetupIntentSucceeded(c.Request.Context(), event.Data.Raw); err != nil {
			log.Printf("stripe webhook: setup_intent.succeeded: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "processing failed"})
			return
		}
	case "invoice.paid":
		if err := h.handleInvoicePaid(c.Request.Context(), event.Data.Raw); err != nil {
			// Return 500 so Stripe retries — the flip is idempotent, so a retry is safe.
			log.Printf("stripe webhook: invoice.paid: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "processing failed"})
			return
		}
	case "invoice.payment_failed":
		if err := h.handleInvoicePaymentFailed(c.Request.Context(), event.Data.Raw); err != nil {
			// 500 so Stripe retries: marking past_due is idempotent.
			log.Printf("stripe webhook: invoice.payment_failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "processing failed"})
			return
		}
	case "customer.subscription.deleted":
		if err := h.handleSubscriptionDeleted(c.Request.Context(), event.Data.Raw); err != nil {
			log.Printf("stripe webhook: customer.subscription.deleted: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "processing failed"})
			return
		}
	default:
		// Not a type we act on (yet). Acknowledge so Stripe stops retrying.
		log.Printf("stripe webhook: ignoring event type %s", event.Type)
	}

	c.JSON(http.StatusOK, gin.H{"received": true})
}

// invoicePaid is the slice of the invoice.paid payload we need. We parse the raw
// event JSON ourselves (not stripe-go's Invoice) because the SDK is pinned to an
// older API version: in 2025-03-31.basil and later, invoice.subscription moved to
// parent.subscription_details.subscription and top-level payment_intent was removed.
// Reading both keeps the webhook working across API versions.
type invoicePaid struct {
	ID           string `json:"id"`           // invoice id — the reorder replay guard
	Subscription string `json:"subscription"` // pre-Basil top-level id
	Parent       struct {
		SubscriptionDetails struct {
			Subscription string `json:"subscription"`
		} `json:"subscription_details"`
	} `json:"parent"`
	PeriodEnd int64 `json:"period_end"`
	Lines     struct {
		Data []struct {
			Period struct {
				End int64 `json:"end"`
			} `json:"period"`
		} `json:"data"`
	} `json:"lines"`

	// Billing-history fields: the real charged total (incl. one-time addons),
	// Stripe's hosted receipt page, and when the invoice flipped to paid.
	AmountPaid        int64  `json:"amount_paid"`
	HostedInvoiceURL  string `json:"hosted_invoice_url"`
	StatusTransitions struct {
		PaidAt int64 `json:"paid_at"`
	} `json:"status_transitions"`
}

// subscriptionID resolves the subscription id from either shape (Basil+ first).
func (i invoicePaid) subscriptionID() string {
	if s := i.Parent.SubscriptionDetails.Subscription; s != "" {
		return s
	}
	return i.Subscription
}

// servicePeriodEnd returns when the paid-for period actually ends. The invoice's
// own period_end is the billing-run window — for a first invoice that's the
// creation moment, not the cycle end. The subscription line's period.end carries
// the real service period, so take the max across lines (the one-time addon
// line's period is zero-length) and fall back to the invoice-level value.
func (i invoicePaid) servicePeriodEnd() int64 {
	end := i.PeriodEnd
	for _, l := range i.Lines.Data {
		if l.Period.End > end {
			end = l.Period.End
		}
	}
	return end
}

// setupIntentSucceeded is the slice of the setup_intent.succeeded payload we need.
type setupIntentSucceeded struct {
	ID            string `json:"id"`
	PaymentMethod string `json:"payment_method"`
}

// handleSetupIntentSucceeded records the saved card and advances the case into the
// doctor's review queue once the browser confirms the $0 card-save. Charge-on-approval
// analog of invoice.paid: the card is saved, nothing charged; the charge fires when a
// physician approves. Idempotent — the pending-guard on the PM update and the
// awaiting_payment-guard on MarkCasePaid make redelivery a no-op.
func (h *StripeHandler) handleSetupIntentSucceeded(ctx context.Context, raw json.RawMessage) error {
	var si setupIntentSucceeded
	if err := json.Unmarshal(raw, &si); err != nil {
		return err
	}
	if si.ID == "" || si.PaymentMethod == "" {
		return nil // not a saved-card setup we act on
	}
	// Display-safe card details for the portal. Best-effort — a failed lookup must
	// not block saving the payment method or advancing the case.
	var cardLast4, cardBrand *string
	if card, err := h.gateway.PaymentMethodCard(ctx, si.PaymentMethod); err == nil && card != nil {
		if card.Last4 != "" {
			l := card.Last4
			cardLast4 = &l
		}
		if card.Brand != "" {
			b := card.Brand
			cardBrand = &b
		}
	}
	return h.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		sub, err := h.subs.WithTx(tx).SetPaymentMethodBySetupIntent(ctx, si.ID, si.PaymentMethod, cardLast4, cardBrand)
		if err != nil {
			if errors.Is(err, domain.ErrSubscriptionNotFound) {
				// Unknown setup intent, or the row is no longer pending — safe no-op.
				return nil
			}
			return err
		}
		if sub.CaseID == nil {
			return nil
		}
		if _, err := h.cases.WithTx(tx).MarkCasePaid(ctx, cases.MarkCasePaidParams{
			CaseID:  *sub.CaseID,
			Product: sub.Product,
			Plan:    sub.Plan,
			Status:  domain.CaseStatusAwaitingDoctorReview,
		}); err != nil && !errors.Is(err, domain.ErrCaseNotFound) {
			// ErrCaseNotFound = already advanced/approved (guarded) — no-op.
			return err
		}
		return nil
	})
}

// handleInvoicePaid confirms the checkout charge: it flips the first-invoice
// subscription pending→active AND advances the case into the doctor's review queue
// (charge-at-checkout — money is collected at checkout, a reject refunds it minus the
// doctor fee). Also records the card used, for the patient portal. Idempotent: a
// redelivered event (or a renewal invoice) finds no pending row and no-ops.
func (h *StripeHandler) handleInvoicePaid(ctx context.Context, raw json.RawMessage) error {
	var inv invoicePaid
	if err := json.Unmarshal(raw, &inv); err != nil {
		return err
	}
	subID := inv.subscriptionID()
	if subID == "" {
		log.Printf("stripe webhook: invoice %s has no subscription — skipping", inv.ID)
		return nil // not a subscription invoice — nothing to do
	}
	log.Printf("stripe webhook: processing paid invoice=%s sub=%s", inv.ID, subID)

	var periodEnd *time.Time
	if end := inv.servicePeriodEnd(); end > 0 {
		t := time.Unix(end, 0).UTC()
		periodEnd = &t
	}

	// Fetch the card used for this charge (display-only) BEFORE the tx — no Stripe I/O
	// inside a DB transaction. Best-effort: a failed lookup must not block advancing
	// the case. Only for the first invoice (a pending row with a stored PI id and no
	// card yet); renewals/redeliveries skip it.
	var pmID, cardLast4, cardBrand *string
	if existing, err := h.subs.GetByStripeSubscriptionID(ctx, subID); err == nil && existing != nil &&
		existing.CardLast4 == nil && existing.StripePaymentIntentID != nil && *existing.StripePaymentIntentID != "" {
		if pm, card, err := h.gateway.PaymentIntentCard(ctx, *existing.StripePaymentIntentID); err == nil {
			if pm != "" {
				pmID = &pm
			}
			if card != nil {
				if card.Last4 != "" {
					l := card.Last4
					cardLast4 = &l
				}
				if card.Brand != "" {
					b := card.Brand
					cardBrand = &b
				}
			}
		}
	}

	var activated *domain.Subscription
	var isRenewal bool
	err := h.tx.RunInTx(ctx, func(tx pgx.Tx) error {
		sub, err := h.subs.WithTx(tx).MarkActiveByStripeSubID(ctx, subID, periodEnd)
		if err != nil {
			if errors.Is(err, domain.ErrSubscriptionNotFound) {
				// No pending row: this is a renewal (or a redelivery of one). A renewal
				// spawns the next box AFTER this tx; the invoice-id guard makes a
				// redelivery a no-op. subID is non-PHI.
				isRenewal = true
				return nil
			}
			return err
		}
		activated = sub
		// Advance the case into the doctor's review queue — the charge is confirmed.
		// Idempotent: MarkCasePaid's awaiting_payment guard no-ops a redelivery, and
		// ErrCaseNotFound means it already advanced/approved.
		if sub.CaseID != nil {
			if _, err := h.cases.WithTx(tx).MarkCasePaid(ctx, cases.MarkCasePaidParams{
				CaseID:  *sub.CaseID,
				Product: sub.Product,
				Plan:    sub.Plan,
				Status:  domain.CaseStatusAwaitingDoctorReview,
			}); err != nil && !errors.Is(err, domain.ErrCaseNotFound) {
				return err
			}
		}
		// Record the card for the portal (values fetched above). Skipped when the
		// lookup found nothing; a no-match row is a harmless no-op.
		if pmID != nil {
			if _, err := h.subs.WithTx(tx).SetCardByStripeSubID(ctx, subID, *pmID, cardLast4, cardBrand); err != nil &&
				!errors.Is(err, domain.ErrSubscriptionNotFound) {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	switch {
	case activated != nil:
		log.Printf("stripe webhook: sub %s activated — case advanced to doctor review, firing emails", subID)
	case isRenewal:
		log.Printf("stripe webhook: sub %s renewal, invoice %s", subID, inv.ID)
	}

	// Record the charge for the portal's billing history. Best-effort: history is
	// non-critical, and a redelivery is an ON CONFLICT no-op in the repo.
	h.recordPayment(ctx, inv, activated, subID)

	// A renewal spawns the next box outside the activation tx (it does its own writes).
	// Returning the error 500s the webhook so Stripe retries — the spawn is idempotent
	// on the invoice id, so a retry can't double-create.
	if isRenewal && h.reorders != nil {
		if err := h.reorders.SpawnReorderForRenewal(ctx, subID, inv.ID); err != nil {
			return err
		}
	}

	// Only after the tx commits (payment is really recorded) do we tell Meta. Async
	// so Meta's latency never delays the 200 back to Stripe; gated by the flag so it
	// is a true no-op — no DB reads — until conversions are turned on.
	if activated != nil && h.metaEnabled {
		go h.fireMetaPurchase(activated)
	}
	if activated != nil && h.mailer != nil {
		go h.sendOrderConfirmation(activated)
	}
	return nil
}

// recordPayment writes one billing-history row for a paid invoice. Best-effort:
// a failure is logged, never bubbled — the activation already committed, and a
// Stripe redelivery would recreate the row anyway (unique invoice id, no-op on
// conflict). Only Stripe ids are logged.
func (h *StripeHandler) recordPayment(ctx context.Context, inv invoicePaid, activated *domain.Subscription, subID string) {
	if h.billing == nil {
		return
	}
	sub := activated
	if sub == nil {
		var err error
		sub, err = h.subs.GetByStripeSubscriptionID(ctx, subID)
		if err != nil || sub == nil {
			log.Printf("payment record: sub lookup failed sub=%s: %v", subID, err)
			return
		}
	}
	paidAt := time.Now().UTC()
	if inv.StatusTransitions.PaidAt > 0 {
		paidAt = time.Unix(inv.StatusTransitions.PaidAt, 0).UTC()
	}
	var url *string
	if inv.HostedInvoiceURL != "" {
		u := inv.HostedInvoiceURL
		url = &u
	}
	if err := h.billing.Create(ctx, billing.CreateParams{
		StripeInvoiceID:  inv.ID,
		PatientID:        sub.PatientID,
		SubscriptionID:   sub.ID,
		AmountCents:      int(inv.AmountPaid),
		HostedInvoiceURL: url,
		PaidAt:           paidAt,
	}); err != nil {
		log.Printf("payment record: insert failed invoice=%s: %v", inv.ID, err)
		return
	}
	log.Printf("payment record: stored invoice=%s amount_cents=%d", inv.ID, inv.AmountPaid)
}

// sendOrderConfirmation emails the checkout receipt for a just-activated subscription.
// Best-effort and async — a mail failure must never fail the webhook. Only the
// subscription id (non-PHI) is logged.
func (h *StripeHandler) sendOrderConfirmation(sub *domain.Subscription) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	patient, err := h.patients.GetPatientByID(ctx, sub.PatientID)
	if err != nil {
		log.Printf("order confirmation: patient lookup failed sub=%s: %v", sub.ID, err)
		return
	}
	if err := h.mailer.SendOrderConfirmation(ctx, patient, sub); err != nil {
		log.Printf("order confirmation: send failed sub=%s: %v", sub.ID, err)
	}
	if h.welcomer != nil {
		if err := h.welcomer.SendWelcomeWithPasswordSetup(ctx, patient.Email); err != nil {
			log.Printf("welcome email: send failed sub=%s: %v", sub.ID, err)
		}
	}
}

// fireMetaPurchase sends the server-side Purchase CAPI event for a just-activated
// subscription. Resolves identifiers by payment-intent id: fresh meta_attribution
// (happy path) → synthesized from user_attribution's first-touch fbclid (rescue) →
// skip (organic). Best-effort — logs and returns, never panics the goroutine.
func (h *StripeHandler) fireMetaPurchase(sub *domain.Subscription) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if sub.StripePaymentIntentID == nil || *sub.StripePaymentIntentID == "" {
		return
	}
	piID := *sub.StripePaymentIntentID

	user := meta.UserData{ExternalID: sub.PatientID.String()}
	sentRow := false

	ma, err := h.attrib.GetMetaAttribution(ctx, piID)
	if err != nil {
		log.Printf("meta purchase: attribution lookup failed pi=%s: %v", piID, err)
		return
	}
	if ma != nil {
		user.Fbc = ma.Fbc
		user.Fbp = derefStr(ma.Fbp)
		user.ClientIP = derefStr(ma.ClientIP)
		user.ClientUserAgent = derefStr(ma.ClientUserAgent)
		sentRow = true
	} else {
		ua, err := h.attrib.GetUserAttribution(ctx, sub.PatientID)
		if err != nil {
			log.Printf("meta purchase: user_attribution lookup failed pi=%s: %v", piID, err)
			return
		}
		if ua == nil || ua.Fbclid == nil || *ua.Fbclid == "" {
			log.Printf("meta purchase: no attribution, skip pi=%s", piID) // organic
			return
		}
		user.Fbc = fmt.Sprintf("fb.1.%d.%s", ua.LandingAt.UnixMilli(), *ua.Fbclid)
	}

	patient, err := h.patients.GetPatientByID(ctx, sub.PatientID)
	if err != nil {
		log.Printf("meta purchase: patient lookup failed pi=%s: %v", piID, err)
		return
	}
	user.Email = patient.Email
	user.FirstName = patient.FirstName
	user.LastName = patient.LastName
	user.City = patient.ShipCity
	user.State = patient.ShipState
	user.Zip = patient.ShipZip
	if patient.Phone != nil {
		user.Phone = *patient.Phone
	}

	contentName := ""
	if price, err := h.pricing.GetPrice(ctx, sub.Product, sub.Plan); err == nil && price.PlanName != nil {
		contentName = *price.PlanName
	}

	if err := h.meta.Track(ctx, meta.Event{
		Name:    meta.EventPurchase,
		EventID: piID,
		User:    user,
		Custom: meta.CustomData{
			Value:       float64(sub.AmountCents) / 100,
			Currency:    "usd",
			ContentName: contentName,
			OrderID:     piID,
		},
	}); err != nil {
		log.Printf("meta purchase: capi send failed pi=%s: %v", piID, err)
		return
	}
	if sentRow {
		_ = h.attrib.MarkMetaAttributionSent(ctx, piID)
	}
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

/* ─────────  Failed renewals  ─────────
   Stripe retries a declined renewal on its own dunning schedule and sends one
   invoice.payment_failed per attempt. We mark the subscription past_due (so the
   admin queue and the portal stop claiming it is healthy) and email the patient a
   link to update the card. Both are idempotent: repeat attempts change nothing and
   the patient is told once per attempt, which is what Stripe's own cadence implies.
   The case is deliberately NOT touched — a box already with a physician stays there. */

// invoiceFailed is the slice of invoice.payment_failed we read. Same reason as
// invoicePaid for hand-parsing: the pinned SDK predates the parent.* move.
type invoiceFailed struct {
	ID       string `json:"id"`
	Total    int64  `json:"total"`
	Attempt  int64  `json:"attempt_count"`
	Sub      string `json:"subscription"`
	Parent   struct {
		SubscriptionDetails struct {
			Subscription string `json:"subscription"`
		} `json:"subscription_details"`
	} `json:"parent"`
}

func (i invoiceFailed) subscriptionID() string {
	if i.Sub != "" {
		return i.Sub
	}
	return i.Parent.SubscriptionDetails.Subscription
}

func (h *StripeHandler) handleInvoicePaymentFailed(ctx context.Context, raw json.RawMessage) error {
	var inv invoiceFailed
	if err := json.Unmarshal(raw, &inv); err != nil {
		return err
	}
	stripeSubID := inv.subscriptionID()
	if stripeSubID == "" {
		// A one-off invoice with no subscription: nothing to mark.
		log.Printf("stripe webhook: payment_failed invoice=%s has no subscription, ignoring", inv.ID)
		return nil
	}

	sub, err := h.subs.MarkPastDueByStripeSubID(ctx, stripeSubID)
	if err != nil {
		if errors.Is(err, domain.ErrSubscriptionNotFound) {
			// Not ours, or the first checkout invoice that never activated. Nothing to do.
			log.Printf("stripe webhook: payment_failed sub=%s matched no active subscription", stripeSubID)
			return nil
		}
		return err
	}
	log.Printf("stripe webhook: payment failed sub=%s invoice=%s attempt=%d — subscription marked past_due", stripeSubID, inv.ID, inv.Attempt)

	// Email is best-effort: the status change is the part that must not be lost.
	if h.dunner != nil {
		patient, err := h.patients.GetPatientByID(ctx, sub.PatientID)
		if err != nil {
			log.Printf("stripe webhook: payment_failed patient lookup sub=%s: %v", stripeSubID, err)
			return nil
		}
		if err := h.dunner.SendPaymentFailed(ctx, patient, sub); err != nil {
			log.Printf("stripe webhook: payment_failed email sub=%s: %v", stripeSubID, err)
		}
	}
	return nil
}

// handleSubscriptionDeleted records a subscription Stripe has ended: dunning gave up
// after its final retry, or someone cancelled it in the dashboard. Without this the
// row sits at active or past_due forever and the admin counts stay wrong.
func (h *StripeHandler) handleSubscriptionDeleted(ctx context.Context, raw json.RawMessage) error {
	var s struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if s.ID == "" {
		return nil
	}
	if _, err := h.subs.MarkCanceledByStripeSubID(ctx, s.ID); err != nil {
		if errors.Is(err, domain.ErrSubscriptionNotFound) {
			log.Printf("stripe webhook: subscription.deleted sub=%s matched no row", s.ID)
			return nil
		}
		return err
	}
	log.Printf("stripe webhook: subscription %s ended (stripe status %s) — marked canceled", s.ID, s.Status)
	return nil
}
