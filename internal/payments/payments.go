// Package payments wraps Stripe for the checkout charge (collected as a
// subscription's first invoice), refunds, and cancellation. One implementation
// (Stripe); the Gateway interface keeps handlers off the SDK directly and makes
// the layer swappable/testable.
package payments

import (
	"context"

	"github.com/stripe/stripe-go/v79"
	"github.com/stripe/stripe-go/v79/client"
	"github.com/stripe/stripe-go/v79/webhook"
)

// Gateway is the set of payment operations the checkout, webhook, and reject
// flows need. Amounts are always server-owned (looked up from plan_prices and
// passed in) — never taken from the client.
type Gateway interface {
	EnsureCustomer(ctx context.Context, p CustomerParams) (string, error)
	// CreateSetupIntent saves a card for later off-session use ($0 charged now).
	// Used by the charge-on-approval checkout: the browser confirms the SetupIntent,
	// and the saved payment method is charged when a physician approves the case.
	CreateSetupIntent(ctx context.Context, p SetupIntentParams) (*SetupIntentResult, error)
	CreateSubscription(ctx context.Context, p SubscriptionParams) (*SubscriptionResult, error)
	// PaymentMethodCard returns display-safe card metadata (last4 + brand) for a saved
	// payment method — safe to store and show (never the full card number).
	PaymentMethodCard(ctx context.Context, paymentMethodID string) (*CardDetails, error)
	// PaymentIntentCard returns the payment method id + display-safe card details for a
	// confirmed PaymentIntent (the checkout charge). Used by invoice.paid to record the
	// card shown on the patient portal.
	PaymentIntentCard(ctx context.Context, paymentIntentID string) (string, *CardDetails, error)
	Refund(ctx context.Context, paymentIntentID string, amountCents int, idempotencyKey string) error
	CancelSubscription(ctx context.Context, subscriptionID string) error
	VerifyWebhook(payload []byte, sigHeader string) (stripe.Event, error)
}

type SetupIntentParams struct {
	CustomerID     string
	IdempotencyKey string
	Metadata       map[string]string
}

type SetupIntentResult struct {
	ID           string
	ClientSecret string // the browser confirms the card save with this ($0)
}

// CardDetails is the display-safe subset of a saved card — last4 + brand only,
// never the full PAN. Safe to persist and render.
type CardDetails struct {
	Last4 string
	Brand string
}

type CustomerParams struct {
	ExistingID string // reuse if the patient already has a Stripe customer ("" = create)
	Email      string
	Name       string
	PatientID  string
}

type SubscriptionParams struct {
	CustomerID        string
	AmountCents       int    // recurring amount, from plan_prices (on-the-fly at creation)
	Currency          string // defaults to "usd"
	IntervalMonths    int    // 1 / 3 / 6 / 12 (cycle_months)
	ProductID         string // the one generic Stripe product — a label, not a catalog
	OneTimeAddonCents int    // optional one-time fee added to the FIRST invoice only (e.g. priority review)
	IdempotencyKey    string // tie to the case so a retry can't double-create
	Metadata          map[string]string
	// Off-session approval charge: when DefaultPaymentMethod is set and OffSession is
	// true, the first invoice is charged immediately against the saved card without a
	// browser confirm. The subscription is created with error_if_incomplete so a
	// decline surfaces as an error the approval flow can abort on.
	DefaultPaymentMethod string
	OffSession           bool
}

type SubscriptionResult struct {
	SubscriptionID  string
	PaymentIntentID string
	ClientSecret    string // the browser confirms the first charge with this
	Status          string
}

type stripeGateway struct {
	sc            *client.API
	webhookSecret string
}

// NewStripeGateway builds the Stripe-backed Gateway. Safe to construct with empty
// keys — calls fail at request time — so the app still boots without Stripe set.
func NewStripeGateway(secretKey, webhookSecret string) Gateway {
	sc := &client.API{}
	sc.Init(secretKey, nil)
	return &stripeGateway{sc: sc, webhookSecret: webhookSecret}
}

func (g *stripeGateway) EnsureCustomer(ctx context.Context, p CustomerParams) (string, error) {
	if p.ExistingID != "" {
		return p.ExistingID, nil
	}
	params := &stripe.CustomerParams{
		Params: stripe.Params{Context: ctx},
		Email:  stripe.String(p.Email),
		Name:   stripe.String(p.Name),
	}
	if p.PatientID != "" {
		params.AddMetadata("patient_id", p.PatientID)
	}
	cust, err := g.sc.Customers.New(params)
	if err != nil {
		return "", err
	}
	return cust.ID, nil
}

// CreateSetupIntent saves a card for later off-session charging ($0 collected now).
// The browser confirms it with the returned client secret; on setup_intent.succeeded
// the saved payment method is stored and charged when the case is approved.
func (g *stripeGateway) CreateSetupIntent(ctx context.Context, p SetupIntentParams) (*SetupIntentResult, error) {
	params := &stripe.SetupIntentParams{
		Params:                  stripe.Params{Context: ctx},
		Customer:                stripe.String(p.CustomerID),
		Usage:                   stripe.String("off_session"),
		AutomaticPaymentMethods: &stripe.SetupIntentAutomaticPaymentMethodsParams{Enabled: stripe.Bool(true)},
	}
	for k, v := range p.Metadata {
		params.AddMetadata(k, v)
	}
	if p.IdempotencyKey != "" {
		params.SetIdempotencyKey(p.IdempotencyKey)
	}
	si, err := g.sc.SetupIntents.New(params)
	if err != nil {
		return nil, err
	}
	return &SetupIntentResult{ID: si.ID, ClientSecret: si.ClientSecret}, nil
}

// PaymentMethodCard fetches the display-safe card details for a saved payment
// method. last4 + brand are not PCI-sensitive, so they're safe to store and show.
func (g *stripeGateway) PaymentMethodCard(ctx context.Context, paymentMethodID string) (*CardDetails, error) {
	pm, err := g.sc.PaymentMethods.Get(paymentMethodID, &stripe.PaymentMethodParams{
		Params: stripe.Params{Context: ctx},
	})
	if err != nil {
		return nil, err
	}
	if pm.Card == nil {
		return &CardDetails{}, nil
	}
	return &CardDetails{Last4: pm.Card.Last4, Brand: string(pm.Card.Brand)}, nil
}

// PaymentIntentCard fetches the payment method id + display-safe card details for a
// confirmed PaymentIntent. last4 + brand are not PCI-sensitive, so they're safe to
// store and show. The payment_method is expanded so the card is available inline.
func (g *stripeGateway) PaymentIntentCard(ctx context.Context, paymentIntentID string) (string, *CardDetails, error) {
	params := &stripe.PaymentIntentParams{Params: stripe.Params{Context: ctx}}
	params.AddExpand("payment_method")
	pi, err := g.sc.PaymentIntents.Get(paymentIntentID, params)
	if err != nil {
		return "", nil, err
	}
	if pi.PaymentMethod == nil {
		return "", &CardDetails{}, nil
	}
	pmID := pi.PaymentMethod.ID
	if pi.PaymentMethod.Card == nil {
		return pmID, &CardDetails{}, nil
	}
	return pmID, &CardDetails{Last4: pi.PaymentMethod.Card.Last4, Brand: string(pi.PaymentMethod.Card.Brand)}, nil
}

// CreateSubscription creates the subscription in "default_incomplete" mode: Stripe
// generates the first invoice's PaymentIntent but waits for the browser to confirm
// it (that's the upfront charge). The amount is inline unit_amount (on-the-fly);
// ProductID is just the required label. Returns the client secret the Payment
// Element confirms, plus the subscription + payment-intent ids to persist.
func (g *stripeGateway) CreateSubscription(ctx context.Context, p SubscriptionParams) (*SubscriptionResult, error) {
	params := &stripe.SubscriptionParams{
		Params:   stripe.Params{Context: ctx},
		Customer: stripe.String(p.CustomerID),
		Items: []*stripe.SubscriptionItemsParams{{
			PriceData: &stripe.SubscriptionItemPriceDataParams{
				Currency:   stripe.String(currencyOr(p.Currency)),
				Product:    stripe.String(p.ProductID),
				UnitAmount: stripe.Int64(int64(p.AmountCents)),
				Recurring: &stripe.SubscriptionItemPriceDataRecurringParams{
					Interval:      stripe.String("month"),
					IntervalCount: stripe.Int64(int64(p.IntervalMonths)),
				},
			},
		}},
		PaymentBehavior: stripe.String("default_incomplete"),
		PaymentSettings: &stripe.SubscriptionPaymentSettingsParams{
			SaveDefaultPaymentMethod: stripe.String("on_subscription"),
			// Pin the methods explicitly so the invoice PaymentIntent's list matches
			// the checkout Payment Element's paymentMethodTypes exactly (Stripe rejects
			// the confirm otherwise). card + link both support off-session recurring.
			PaymentMethodTypes: []*string{stripe.String("card"), stripe.String("link")},
		},
	}
	// Approval charge: pay the first invoice immediately off-session against the
	// saved card. error_if_incomplete makes a decline return an error synchronously
	// so the approval flow can abort instead of leaving a half-charged case.
	if p.OffSession {
		params.OffSession = stripe.Bool(true)
		params.PaymentBehavior = stripe.String("error_if_incomplete")
		if p.DefaultPaymentMethod != "" {
			params.DefaultPaymentMethod = stripe.String(p.DefaultPaymentMethod)
		}
	}
	// A one-time add-on (e.g. priority review) rides on the first invoice only.
	if p.OneTimeAddonCents > 0 {
		params.AddInvoiceItems = []*stripe.SubscriptionAddInvoiceItemParams{{
			PriceData: &stripe.InvoiceItemPriceDataParams{
				Currency:   stripe.String(currencyOr(p.Currency)),
				Product:    stripe.String(p.ProductID),
				UnitAmount: stripe.Int64(int64(p.OneTimeAddonCents)),
			},
		}}
	}
	params.AddExpand("latest_invoice.payment_intent")
	for k, v := range p.Metadata {
		params.AddMetadata(k, v)
	}
	if p.IdempotencyKey != "" {
		params.SetIdempotencyKey(p.IdempotencyKey)
	}

	sub, err := g.sc.Subscriptions.New(params)
	if err != nil {
		return nil, err
	}

	res := &SubscriptionResult{SubscriptionID: sub.ID, Status: string(sub.Status)}
	if sub.LatestInvoice != nil && sub.LatestInvoice.PaymentIntent != nil {
		res.PaymentIntentID = sub.LatestInvoice.PaymentIntent.ID
		res.ClientSecret = sub.LatestInvoice.PaymentIntent.ClientSecret
	}
	return res, nil
}

// Refund refunds a specific amount (price minus the doctor fee) against the first
// charge. The amount is always computed server-side, never trusted from a client.
// The idempotency key (tied to the case) makes a retry after a partial failure
// safe — Stripe returns the original refund instead of issuing a second one.
func (g *stripeGateway) Refund(ctx context.Context, paymentIntentID string, amountCents int, idempotencyKey string) error {
	params := &stripe.RefundParams{
		Params:        stripe.Params{Context: ctx},
		PaymentIntent: stripe.String(paymentIntentID),
		Amount:        stripe.Int64(int64(amountCents)),
	}
	if idempotencyKey != "" {
		params.SetIdempotencyKey(idempotencyKey)
	}
	_, err := g.sc.Refunds.New(params)
	return err
}

// CancelSubscription stops all future renewals (used on physician reject).
func (g *stripeGateway) CancelSubscription(ctx context.Context, subscriptionID string) error {
	_, err := g.sc.Subscriptions.Cancel(subscriptionID, &stripe.SubscriptionCancelParams{
		Params: stripe.Params{Context: ctx},
	})
	return err
}

// VerifyWebhook checks the Stripe signature and returns the parsed event. A bad
// signature errors — never trust a webhook body without this.
// IgnoreAPIVersionMismatch: the account sends 2026-04-22.dahlia events while
// stripe-go/v79 pins 2024-06-20; without it ConstructEvent rejects every event.
// Safe because the webhook handler parses both invoice shapes defensively.
func (g *stripeGateway) VerifyWebhook(payload []byte, sigHeader string) (stripe.Event, error) {
	return webhook.ConstructEventWithOptions(payload, sigHeader, g.webhookSecret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
}

func currencyOr(c string) string {
	if c == "" {
		return "usd"
	}
	return c
}
