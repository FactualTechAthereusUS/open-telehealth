# Charge-on-Approval Checkout

_How Your Company collects payment for GLP-1 prescriptions, and why it works the way it does._

---

## The problem we were solving

Our checkout page promises the patient:

> **"$0 charged today — you're only charged if your prescription is approved."**

But the old system charged the patient's card **in full, immediately, at checkout** — before any doctor had looked at their case. Saying "$0 today" while actually taking the money would be a **deceptive checkout**.

So we changed *when the money moves*:

- **At checkout:** we only **save** the card. We charge **$0**.
- **When a doctor approves:** we charge the saved card.
- **If the case is rejected:** no money was ever taken, so there's nothing to refund.

This makes the "$0 today" promise literally true.

---

## Old flow vs. new flow

```mermaid
flowchart LR
    subgraph OLD["Old — charge at checkout"]
        A1[Patient checks out] --> A2[Card charged in full]
        A2 --> A3[Doctor reviews]
        A3 -->|Approved| A4[Ship meds]
        A3 -->|Rejected| A5[Issue a refund]
    end

    subgraph NEW["New — charge on approval"]
        B1[Patient checks out] --> B2[Card saved, $0 charged]
        B2 --> B3[Doctor reviews]
        B3 -->|Approved| B4[Charge saved card, then ship]
        B3 -->|Rejected| B5[Do nothing — no charge, no refund]
    end
```

The key difference: in the old flow the patient pays first and we refund if it doesn't work out. In the new flow the patient pays **only after** a doctor says yes.

---

## What actually happens, step by step

```mermaid
sequenceDiagram
    participant P as Patient (browser)
    participant BE as Your Company backend
    participant S as Stripe
    participant Dr as Physician

    Note over P,S: 1. Checkout — save the card, charge nothing
    P->>BE: Complete checkout (plan + add-ons)
    BE->>S: Create SetupIntent ($0, save card)
    S-->>BE: client_secret
    BE-->>P: client_secret
    P->>S: Confirm card (browser)

    Note over BE,S: 2. Card confirmed — move the case forward
    S->>BE: Webhook: setup_intent.succeeded
    BE->>BE: Store saved card, case → "awaiting doctor review"

    Note over Dr,S: 3. Approval — NOW we charge
    Dr->>BE: Approve case
    BE->>S: Charge saved card (plan + add-ons, off-session)
    alt Charge succeeds
        S-->>BE: Paid
        BE->>BE: Create prescription + pharmacy order, case → "approved"
        S->>BE: Webhook: invoice.paid → subscription active
    else Card declines
        S-->>BE: Declined
        BE-->>Dr: Error — approval aborted, nothing ships
    end
```

### In plain words

1. **Checkout** — The patient enters their card. Instead of charging it, we ask Stripe for a **SetupIntent**, which just securely saves the card for later. The patient sees **$0**. We store a "pending" subscription record noting which plan and add-ons they chose.

2. **Card confirmed** — Once the browser confirms the card, Stripe sends us a `setup_intent.succeeded` webhook. We save the card's id and move the case to **"awaiting doctor review."** This is the new signal that means "the card is good, this case is ready for a doctor."

3. **Doctor approves** — Before we create the prescription or tell the pharmacy anything, we **charge the saved card** (the plan price plus any add-ons the patient picked). Only if that charge succeeds do we create the prescription and pharmacy order. **We never ship unpaid medication.**

4. **Doctor rejects (before approval)** — Nothing was ever charged, so there's simply nothing to undo.

---

## The case's journey (state machine)

```mermaid
stateDiagram-v2
    [*] --> awaiting_payment: Checkout started
    awaiting_payment --> awaiting_doctor_review: Card saved (setup_intent.succeeded)
    awaiting_doctor_review --> approved: Doctor approves + card charged
    awaiting_doctor_review --> rejected: Doctor rejects (no charge)
    awaiting_doctor_review --> awaiting_doctor_review: Charge declined (stays here)
    approved --> [*]
    rejected --> [*]
```

Notice the case now advances on **"card saved,"** not on **"payment taken."** The payment happens one step later, at approval.

---

## What changed in the code

### Stripe integration (`internal/payments`)
| Change | Why |
|---|---|
| Added `CreateSetupIntent` ($0, `usage=off_session`) | To **save** a card at checkout instead of charging it |
| `CreateSubscription` gained `DefaultPaymentMethod` + `OffSession` (`error_if_incomplete`) | To charge the saved card later, and **fail loudly** if it declines instead of silently leaving a half-paid state |

### Database (migration `039`)
Added four columns to the `subscriptions` table:
- `stripe_setup_intent_id` — links the pending subscription to the saved-card request
- `stripe_payment_method_id` — the card we'll charge at approval
- `priority_review`, `shipping_protection` — which paid add-ons the patient chose

### Checkout (`internal/intake`)
`CompleteCheckout` now creates a **SetupIntent** and stores a **pending** subscription row. It no longer creates a Stripe subscription or charges anything.

### Webhooks (`internal/webhooks`)
- **New** `setup_intent.succeeded` handler → stores the saved card, advances the case to doctor review.
- `invoice.paid` handler → now **only** marks the subscription active. It used to advance the case; that job moved to `setup_intent.succeeded`.

### Approval (`internal/cases`)
Physician `Approve` now **charges the saved card first**, before creating the prescription and pharmacy order. A declined charge aborts the approval and leaves the case in review.

---

## Safety details we built in

```mermaid
flowchart TD
    W[Stripe re-sends a webhook<br/>we already processed] --> G{Is the case still<br/>'awaiting_payment'?}
    G -->|Yes| P[Process it normally]
    G -->|No — already moved on| N[Do nothing<br/>no accidental revert]
```

- **No double-charging** — the approval charge is keyed so retries can't charge twice.
- **No reverted cases** — `MarkCasePaid` only acts on a case that's still `awaiting_payment`, so a re-delivered webhook can't drag an already-approved case backward.
- **Prices are server-owned** — the plan price and the add-on fees (Priority review **$49.95**, Shipping protection **$3.95**) live in the backend. The browser can never dictate the amount charged.
- **Meds never ship unpaid** — the charge happens *before* the prescription and pharmacy order are created.

---

## Two known trade-offs (follow-ups)

1. **Meta "Purchase" tracking is less accurate.** The Purchase event is stashed at checkout, but the real charge now happens later at approval (a different Stripe payment). So the ad-conversion event may not fire correctly. It's non-blocking; we can re-key it to fix attribution if marketing needs it.

2. **If the saved card declines at approval**, the physician sees an error and the case stays in review. There's no patient-facing "update your card" screen yet — that's a sensible next feature.

---

## Testing note

**Do not test charges on live Stripe keys.** End-to-end verification needs Stripe **test** keys, and the Stripe test dashboard must have a webhook subscribed to both **`setup_intent.succeeded`** and **`invoice.paid`**.

Suggested test path:
1. Check out with a test card → confirm **$0** collected, case moves to doctor review, card saved.
2. Approve as a physician → the saved card is charged (plan + add-ons); subscription goes active.
3. Reject before approval → **no charge**.
4. Use a decline-on-charge test card at approval → approval errors, case stays in review, nothing ships.
