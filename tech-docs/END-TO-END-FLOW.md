# Your Company — End-to-End Flow

> The whole system at a glance: which API is called, what gets written in the DB, and
> which status column flips. Every diagram arrow is numbered, and the list under it
> explains the same number. Update the diagram in the same commit that changes a flow.

## The case status ladder (the spine of the system)

Column: `cases.status`

```mermaid
stateDiagram-v2
    [*] --> awaiting_payment: intake submitted
    [*] --> awaiting_doctor_review: renewal paid (reorder box)
    awaiting_payment --> awaiting_doctor_review: Stripe webhook says paid
    awaiting_doctor_review --> approved: doctor approves
    awaiting_doctor_review --> rejected: doctor rejects
    awaiting_doctor_review --> awaiting_info: doctor asks a question
    awaiting_info --> awaiting_doctor_review: patient answers
    approved --> completed: pharmacy says shipped
```

---

## 1. Intake, payment, into the doctor's queue

```mermaid
sequenceDiagram
    autonumber
    participant P as Patient
    participant BE as Backend
    participant ST as Stripe

    P->>BE: submit intake
    P->>BE: pay click - checkout complete
    BE->>ST: create subscription with server price
    BE-->>P: client secret
    P->>ST: confirm card payment
    ST->>BE: webhook invoice paid
```

1. `POST /api/v1/intake/submit` — creates user + patient + intake + case in one
   transaction. `cases.status = awaiting_payment`. Patient gets a session.
   (While still unpaid, edits go to `PUT /api/v1/intake` — same case, rewritten answers.)
2. `POST /api/v1/checkout/complete` — fires ONLY on the Pay click, so the final address
   and priority-review choice are captured. Price always comes from `plan_prices`,
   never from the browser.
3. Backend asks Stripe to create the subscription (first invoice unpaid).
   Our row: `subscriptions.status = pending`.
4. Backend returns the client secret to the browser.
5. Browser confirms the card directly with Stripe — our backend is not involved here.
6. `POST /api/v1/webhooks/stripe` — Stripe tells us the invoice is paid.
   `subscriptions.status = active`, `cases.status = awaiting_doctor_review`.
   **Only this webhook advances the case, never the browser.**

---

## 2. Doctor reviews and decides

```mermaid
sequenceDiagram
    autonumber
    participant Dr as Doctor
    participant BE as Backend

    Dr->>BE: open queue
    Dr->>BE: open case review
    alt approve
        Dr->>BE: approve
    else reject
        Dr->>BE: reject
    else needs more info
        Dr->>BE: request info
    end
```

1. `GET /api/v1/cases` — the queue. Shows `awaiting_doctor_review` and `awaiting_info`
   cases, only for states the doctor is licensed in.
2. `GET /api/v1/cases/:id/review` — snapshot, safety flags, intake answers, the Q&A
   thread, and the suggested Rx with its dose ladder.
3. `POST /api/v1/cases/:id/approve` — e-signs and writes a `prescriptions` row (content
   hash + attestation) and a `pharmacy_orders` row with `transmit_status = pending`.
   `cases.status = approved`. A red safety flag blocks this.
4. `POST /api/v1/cases/:id/reject` — refunds price minus the 30 dollar doctor fee and
   cancels the Stripe subscription. `subscriptions.status = refunded`,
   `cases.status = rejected`.
5. `POST /api/v1/cases/:id/request-info` — the note (the question) is required.
   `cases.status = awaiting_info`. See flow 3.

---

## 3. Doctor question, patient answer

```mermaid
sequenceDiagram
    autonumber
    participant Dr as Doctor
    participant BE as Backend
    participant P as Patient

    Dr->>BE: request info with a question
    P->>BE: open my case
    P->>BE: send answer
```

1. `POST /api/v1/cases/:id/request-info` — appends a round to `cases.info_requests`
   (JSONB list: question, asked_at, answer, answered_at). `cases.status = awaiting_info`.
2. `GET /api/v1/patients/me/cases/:id` — the patient portal shows the open question as a
   banner (patient-facing status: `needs_info`).
3. `POST /api/v1/patients/me/cases/:id/info-answer` — writes the answer into the open
   round. `cases.status = awaiting_doctor_review` again, same doctor (sticky claim).

Turn-based by status: the doctor can only ask while the case is in the doctor queue, the
patient can only answer while it is `awaiting_info` — so the two never write at once.

---

## 4. Sending the order to the pharmacy, then shipping

```mermaid
sequenceDiagram
    autonumber
    participant W as Outbox worker
    participant DB as Backend DB
    participant SE as LifeFile

    W->>DB: pick pending orders
    W->>SE: submit order
    SE-->>W: order id
    SE->>DB: status webhook
    SE->>DB: shipping pickup status
```

1. Every 30 seconds the worker reads `pharmacy_orders` where `transmit_status = pending`
   (or `failed` with fewer than 5 attempts — outages retry themselves). Worker only runs
   when `LIFEFILE_SUBMIT_ENABLED=true` — keep OFF until the live Test Test order passes.
2. Builds the LifeFile payload and POSTs it to LifeFile. Quantity rule: quantity =
   number of 1 mL vials, summed per product per box. Refills always 0.
3. Their order id comes back: `transmit_status = sent`, `external_order_id` saved.
4. `POST /api/v1/webhooks/lifefile/order-status` — their push, one entry per Rx line,
   matched on `reference_id` = our prescription id. Writes `fulfillment_status` and
   `tracking_number`.
5. When the pushed status is "Rx Shipping Pickup": `cases.status = completed`.

Real orders still need the clinicalDifferenceStatement on drug lines — not built yet.

---

## 5. Renewal payment → next box (reorder)

```mermaid
sequenceDiagram
    autonumber
    participant ST as Stripe
    participant BE as Backend
    participant Dr as Doctor

    ST->>BE: renewal invoice paid
    BE->>BE: no pending sub - it is a renewal
    BE->>BE: spawn reorder case (next box + dose)
    Dr->>BE: sign (existing approve)
```

1. `POST /api/v1/webhooks/stripe` — a renewal `invoice.paid` arrives. The subscription
   is already `active` (no pending row), so the backend knows this is a renewal, not a
   first payment.
2. It spawns a **reorder** case: `cases.type = reorder`, `subscription_id` set (all boxes
   group under the plan), `box_sequence` + 1, the next dose rung pre-filled, sticky-claimed
   to the same physician. `cases.status = awaiting_doctor_review`. The renewal invoice id is
   stored unique, so a redelivered event cannot make a duplicate box.
3. Only the monthly plan's in-quarter boxes spawn today (months 2 & 3). Every box that
   starts a new 90-day quarter (monthly month 4+, every 3/6/12-month box) waits for the
   check-in flow — not built yet.
4. The physician signs it through the same approve endpoint (flow 2) → prescription +
   pending pharmacy order → it ships (flow 4). No new screen.

---

## 6. Money in one look

- Charge: full plan price upfront (+ 39.95 priority review if opted), as a Stripe
  subscription that auto-renews per plan cycle
- Show prices: `GET /api/v1/prices` — plans plus the priority fee, all server-owned
- Reject: refund = price minus 30 (the doctor fee, column `plan_prices.doctor_fee_cents`,
  never shown to the patient)
- Renewal invoices: spawn the next box for in-quarter monthly plans (flow 5); every
  quarter-boundary box still waits for the check-in flow

---

## Not built yet (2026-07-19)

1. Outbox worker is off until the live Test Test order passes
2. clinicalDifferenceStatement box on the review screen (waiting on the prescriber group wording)
3. 90-day check-in flow + the date trigger for prepaid 6/12-month boxes (monthly
   in-quarter reorders are built — flow 5; everything at a quarter boundary is not)
4. Prod: RDS must be migrated through 039 and the backend deployed, or the pharmacy
   webhook has nowhere to land
5. E-sign attestation text is a placeholder (waiting on the prescriber group)
