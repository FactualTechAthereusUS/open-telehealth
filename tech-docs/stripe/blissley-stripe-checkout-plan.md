# Stripe Checkout — how payment works

> How the live checkout charges the patient. Charge upfront, recurring subscription,
> refund on reject. This describes the built behavior, in plain words.

## The model

- **Charged upfront at checkout.** The card is charged the moment the patient finishes
  checkout — before the doctor reviews. Built as a **Stripe Subscription** whose **first
  invoice is paid immediately** (that first charge is the money we take now).
- **Recurring — bills every plan cycle.** The subscription auto-renews on the plan's
  cadence: monthly plan → every month, 3-month → every 3 months, 6-month → every 6,
  12-month → every 12. Stripe runs the renewals and retries.
- **The card is saved** (off-session) so Stripe can charge the renewals automatically.
- **Server owns the price.** The amount comes from our own price list, keyed by
  (product, plan). The browser only sends *which* product + plan — never a price.
- **One-time add-ons ride the first invoice only.** Priority review + shipping insurance
  are charged once, on the first bill — not re-charged on renewals.
- **Reject → partial refund.** If the physician rejects, we refund the charge **minus the
  $30 doctor fee**, which we keep. Approve charges nothing extra (money was already taken).
- **The webhook is the source of truth.** A payment is only "real" once Stripe tells our
  server via a signed `invoice.paid` webhook — never because the browser said so.
- **Card data never touches our servers.** The card is typed into Stripe's own iframe
  (Payment Element), keeping us in the lightest PCI scope.

## Payment methods = card + link only

- The checkout page (Payment Element) and the subscription are **both pinned to
  `["card", "link"]`** — the same list on both sides.
- **Why:** Stripe rejects the charge if the page's method list and the subscription's method
  list don't match. Pinning both to the same list keeps them in sync (no dashboard drift).
- **Why card + link (not wallets/BNPL):** card and Link both support off-session recurring.
  Apple/Google Pay, Klarna, Cashapp, Amazon Pay mostly can't auto-charge renewals, so they'd
  break future bills — left out on purpose.

## The flow

```mermaid
sequenceDiagram
    participant U as Patient (checkout page)
    participant API as Our backend
    participant Stripe

    Note over U: Case is awaiting payment. Product + plan already chosen.
    U->>API: At payment, ask to charge {product, plan, shipping}
    API->>API: Look up the real price (server-owned)
    API->>Stripe: Ensure a customer, create a subscription (first invoice charged now)
    Stripe-->>API: PaymentIntent id + client secret
    API->>API: Save a pending subscription (amount, doctor fee) + shipping address
    API-->>U: client secret
    Note over U: Card typed inside Stripe's Payment Element (iframe)
    U->>Stripe: Confirm payment (charged now, 3DS if needed)
    Stripe-->>U: Payment succeeded
    Stripe-->>API: Webhook invoice.paid (the trusted confirmation)
    API->>API: Verify signature → mark paid → move case to doctor review + save card last4/brand
    API-->>U: Redirect to the patient portal, already logged in
```

## End-to-end

```
intake            → case is awaiting payment (account created at submit)
approval          → patient picks treatment (sema / tirz) + plan (1 / 3 / 6 / 12 month)
checkout          → backend charges that product + plan NOW (card + link)
invoice.paid      → subscription active → case moves to doctor review
doctor approve    → prescription created → order sent to the pharmacy (no extra charge)
doctor reject     → refund the charge minus the $30 doctor fee → subscription refunded
```

### Reject → refund

```mermaid
sequenceDiagram
    participant Doc as Physician
    participant API as Our backend
    participant Stripe

    Doc->>API: Reject the case
    API->>Stripe: Refund the charge minus the $30 doctor fee
    Stripe-->>API: Refund confirmed
    API->>API: Mark the subscription refunded (doctor fee kept)
```

## What we store

- **Price per product + plan** — the total to charge + the non-refundable doctor fee ($30).
- **On the subscription** — Stripe customer + payment references, amount, doctor fee,
  refund details, status (pending / active / refunded), and the saved card's **last4 + brand**
  (display-safe, shown as "Visa ending 4242" in the portal).
- **On the patient** — the Stripe customer id + full shipping address (street, city, state, zip).

## Safety

- Every charge carries **metadata** (case, patient, product, plan) so it's traceable in the
  Stripe dashboard.
- Checkout uses an **idempotency key tied to the case + plan + add-ons**, so a double-click or
  retry can't double-charge. (Note: a retry with the *same* choices replays the same
  subscription — to get a fresh one, the case/plan/add-ons must change.)
- The refund amount is always computed on the server as *price − doctor fee*, never trusted
  from the client.

## Test mode

- Backend holds the Stripe **secret key** + **webhook signing secret**; frontend holds the
  **publishable key**. Everything is **test mode** until launch.
- Test cards: `4242 4242 4242 4242` succeeds, `4000 0025 0000 3155` forces 3DS,
  `4000 0000 0000 0002` declines. Any future expiry, any CVC.
- Local webhooks need `stripe listen --forward-to localhost:8080/api/v1/webhooks/stripe`.

## Not built yet

- **Renewal fulfillment** — the subscription auto-renews and Stripe charges each cycle, but the
  renewal `invoice.paid` currently no-ops; shipping the next box (gated by the 90-day check-in)
  comes later.
- **Change-card flow** — letting a patient replace their saved card (via a SetupIntent, set new
  default, detach old) is not wired yet.
- **First-month promo** — recurring higher price + a one-time first-invoice coupon
  (`plan_prices.renewal_price_cents` exists for it) is not wired.
