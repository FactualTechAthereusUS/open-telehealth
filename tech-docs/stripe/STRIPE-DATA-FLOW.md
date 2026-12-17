# 💳 Stripe Checkout — Data Flow

> Patient pays **at checkout**. **Stripe holds the truth; our webhook — not the browser — flips the case to "paid".**
> ✅ Built = ①–⑤ (backend: compile + vet green; frontend `/checkout`: tsc clean — NOT yet runtime-driven, needs Stripe test keys + `stripe listen`) · 🚧 Pending = renewal box-ship, monthly promo coupon, change-card flow, mock `CheckoutNew` funnel

---

## 1. The happy path (sequence)

There are **two** backend calls. `Submit` (on the intake pages) is what lands the patient on the checkout page. `/checkout/complete` runs *on* the checkout page — **after shipping, before the card**.

```mermaid
%%{init: {'sequence': {'actorMargin': 90, 'width': 180, 'height': 46, 'messageMargin': 58, 'boxMargin': 16, 'noteMargin': 16, 'actorFontSize': 16, 'messageFontSize': 15, 'noteFontSize': 14}}}%%
sequenceDiagram
    autonumber
    actor B as Browser
    participant API as Backend :8080
    participant DB as Postgres
    participant S as Stripe

    Note over B,S: ⓪ INTAKE  (before the checkout page)
    B->>API: POST /intake/submit  (answers)
    API->>DB: create patient + case = awaiting_payment
    API-->>B: logged in → redirect to CHECKOUT PAGE

    Note over B,S: ① CHECKOUT PAGE — fill shipping, pick plan, click Pay
    B->>API: POST /checkout/complete { product, plan, shipping }  ⚠️ no card, no price
    API->>DB: read plan_prices (amount, cycle_months, doctor_fee)
    API->>DB: look up patient's existing stripe_customer_id
    API->>S: EnsureCustomer(existing_id, email, name)
    Note right of S: reuse if we already have cus_…<br/>else create. ONE customer per PATIENT<br/>(our DB dedupes — Stripe does NOT dedupe by email)
    S-->>API: cus_…
    API->>S: CreateSubscription (default_incomplete → first invoice PaymentIntent)
    Note right of S: full plan price + any opted-in<br/>add-ons ride on the first invoice
    S-->>API: sub_… + pi_… + client_secret
    API->>DB: INSERT subscriptions (PENDING) + cus_ / sub_ / pi_ ids
    API-->>B: { client_secret }

    Note over B,S: ② CARD — typed into Stripe's iframe, straight to Stripe
    B->>S: confirmPayment(client_secret) + card 4242…  (REAL charge now)
    S-->>B: success ✅  (card never touches our backend — PCI SAQ A)

    Note over B,S: ③ WEBHOOK ✅  (signed) — money confirmed, into the review queue
    S->>API: POST /webhooks/stripe  invoice.paid
    API->>S: verify signature (Stripe-Signature header)
    API->>S: read PaymentIntent → last4 + brand + pm_
    API->>DB: subscriptions PENDING → ACTIVE + card_last4/brand + pm_
    API->>DB: cases awaiting_payment → awaiting_doctor_review (MarkCasePaid)

    Note over B,S: ④ APPROVAL — no charge (already paid at checkout)
    Note right of API: a physician approves → writes the Rx.<br/>No money moves. A reject instead → ⑤ refund.
```

**Points:**

- **Card timing** — the card is entered **last**, *after* `/checkout/complete`, and goes **directly to Stripe**. Our backend only ever sees `product + plan + shipping`.
- **Charge at checkout** — the **full plan price** (plus any opted-in add-ons) is charged at ②. The physician review happens **after** the money is collected.
- **Webhook is the source of truth** — the case becomes "paid" (→ review queue) only after the signed **`invoice.paid`** (③), never because the browser said so.
- **Approval charges nothing** (④) — the money is already in. A physician **reject** triggers ⑤ (refund minus the doctor fee).
- **Why we store `pi_…`** — the payment-intent id is saved on the `subscriptions` row so the ⑤ refund (`Refund(pi_…, price − doctor_fee)`) can refund that exact charge.
- **`setup_intent.succeeded` is not used by checkout** — it's reserved for the future **change-card** flow (save a new card off-session). Checkout now uses the subscription's first-invoice PaymentIntent.

---

## 1b. First time vs. every renewal

The **subscription is created exactly once** (steps ⓪–②, first checkout only). After that, Stripe auto-charges the saved card on its own and fires the **`invoice.paid` webhook every time** — that's the only part that repeats.

```mermaid
sequenceDiagram
    autonumber
    participant S as Stripe
    participant API as Backend :8080
    participant DB as Postgres

    Note over S,DB: RENEWAL — no browser, no /checkout/complete, no new subscription
    S->>S: auto-charge saved card (cadence = plan length)
    S->>API: POST /webhooks/stripe  invoice.paid
    API->>API: is this the FIRST invoice or a RENEWAL?
    alt first invoice
        API->>DB: subscriptions PENDING → ACTIVE + case → doctor review
    else renewal invoice
        API->>DB: ship next box (gated by 90-day check-in) 🚧
    end
```

| | First time only | Every renewal |
|---|---|---|
| Browser / checkout page | ✅ | ❌ |
| `/checkout/complete` | ✅ | ❌ |
| `EnsureCustomer` + `CreateSubscription` | ✅ (once) | ❌ |
| Card entry | ✅ | ❌ (saved card) |
| **`invoice.paid` webhook** | ✅ | ✅ (repeats) |

> The first-invoice branch is built. 🚧 The renewal branch (ship next box / check-in gate) is pending webhook work — not built yet.

---

## 2. Case status machine

```mermaid
stateDiagram-v2
    direction LR
    awaiting_payment --> awaiting_payment: ① checkout (still pending!)
    awaiting_payment --> awaiting_doctor_review: ③ webhook invoice.paid ✅
    awaiting_doctor_review --> approved: ④ physician approves (no charge)
    awaiting_doctor_review --> refunded: ⑤ physician rejects → refund
    note right of awaiting_payment
        ① writes a PENDING
        subscription row —
        does NOT advance the case
    end note
```

---

## 3. The only payloads that matter

**① Browser → Backend** — `POST /checkout/complete`
```jsonc
{
  "product": "semaglutide",
  "plan": "3-month"
  // + shipping fields. NO card. NO price — server looks it up.
}
```

**② Backend → Stripe** — create subscription (amount is server-owned)
```jsonc
{
  "customer": "cus_…",
  "items[0].price_data": {
    "unit_amount": 71100,
    "product": "prod_…",          // one generic product — a label, not a catalog
    "recurring": { "interval": "month", "interval_count": 3 }
  },
  "payment_behavior": "default_incomplete",   // Stripe makes the first-invoice PaymentIntent, browser confirms it
  "add_invoice_items": [ /* one-time add-ons: priority review, shipping insurance */ ],
  "idempotency_key": "checkout_<case_id>_…"   // a retry returns the same sub — can't double-charge
}
```

**③ Backend → Browser** — the one thing that comes back
```jsonc
{
  "client_secret": "pi_…_secret_…"   // browser confirms the CHARGE with this (confirmPayment)
}
```

**④ Stripe → Backend** — signed webhook (the real payment proof)
```jsonc
{
  "type": "invoice.paid",
  "data": {
    "subscription": "sub_…",   // (Basil+: parent.subscription_details.subscription)
    "payment_intent": "pi_…"
  }
}
```

---

## 4. Tables touched

```mermaid
flowchart LR
    subgraph one["① Checkout"]
        PP[(plan_prices)]:::r
        PT[(patients)]:::rw
        SUB[(subscriptions<br/>INSERT PENDING)]:::w
        CS[(cases<br/>must be awaiting_payment)]:::r
    end
    subgraph three["③ Webhook invoice.paid"]
        SUB2[(subscriptions<br/>→ ACTIVE + card)]:::w
        CS2[(cases<br/>→ awaiting_doctor_review)]:::w
    end
    classDef r fill:#e8f0fe,stroke:#4285f4;
    classDef w fill:#e6f4ea,stroke:#34a853;
    classDef rw fill:#fef7e0,stroke:#f9ab00;
```

| Table | Step | Op | What |
|---|---|---|---|
| `plan_prices` | ① | 🔵 read | amount, `cycle_months`, `doctor_fee_cents` |
| `patients` | ① | 🟡 read+write | read stripe customer · update shipping |
| `subscriptions` | ① | 🟢 write | INSERT `status=PENDING` + `cus_` / `sub_` / `pi_` ids |
| `cases` | ① | 🔵 read | must be `awaiting_payment` |
| `subscriptions` | ③ | 🟢 write | `PENDING → ACTIVE` + `card_last4` / `card_brand` / `pm_` |
| `cases` | ③ | 🟢 write | `→ awaiting_doctor_review` (MarkCasePaid) |

---

## 5. Refund on physician reject (piece ⑤ — built)

When a physician **rejects** a paid case, `cases.Reject` refunds **before** recording the rejection (so a refund failure is retryable):

```mermaid
sequenceDiagram
    autonumber
    participant API as Backend
    participant DB as Postgres
    participant S as Stripe
    API->>DB: find subscription behind the case
    API->>S: Refund(pi_…, amount − doctor_fee)  [idempotency key = refund_<case>]
    API->>S: CancelSubscription(sub_…)  (best-effort — stops renewals)
    API->>DB: subscriptions → REFUNDED (refunded_at, refund_amount_cents)
    API->>DB: cases → rejected
```

No-ops when there's no subscription, nothing was charged, or it's already refunded.
**Doctor fee = $30** (`doctor_fee_cents = 3000`, confirmed). E.g. a rejected sema 3-month ($711) refunds **$681**.

## 6. Two rules that explain everything

1. **Server owns the money** — browser sends `product`+`plan`, never a price.
2. **Webhook is the source of truth** — a case is "paid" only after the signed `invoice.paid`.

## 💳 Saved-card display (last4 + brand)

- When `invoice.paid` confirms the charge (③), the backend reads the **PaymentIntent** → its payment method.
- It stores **`subscriptions.card_last4` + `card_brand`** (+ `pm_` id) — display-safe data, never the full
  card number (so **no added PCI scope**).
- `GET /patients/me/subscription` returns them; the dashboard shows "Visa ending 4242"
  (brand icon + last4).
- The fetch is **best-effort** — a failed lookup never blocks advancing the case.

## 🚧 Still pending
- **Renewal box-ship** — `invoice.paid` on a renewal invoice currently no-ops; wire it to ship the next box (gated by the 90-day check-in) when the pharmacy-send flow lands.
- **Monthly first-month promo** — recurring $299 + a one-time Stripe Coupon (−$50) on the first invoice. `plan_prices.renewal_price_cents` exists but isn't wired.
- **Change-card flow** — a `setup_intent.succeeded`-based flow to save + set a new default card (detach the old one). `CreateSetupIntent` + the setup-intent webhook branch are kept for this.
- **Charge-after-review (deferred)** — a future model where checkout only *saves* the card ($0) and the charge fires at approval. `chargeOnApprove` is kept in the code (unwired) for this; switching back means re-wiring it + reverting checkout to a SetupIntent.
- **Mock `CheckoutNew` funnel** — the `/intake-new/checkout` funnel is still a fake timeout; only the live `/checkout` funnel got the Payment Element.

## ✅ Prices shown == charged
The `/checkout` page reads real amounts from **`GET /api/v1/prices`** (the `plan_prices` table, seeded from `pricing-routing.md`) — so what's displayed is exactly what's charged. The **doctor fee is not exposed** to the client (internal economics, `json:"-"` from the public payload); the refund math reads it server-side.
