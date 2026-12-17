# Intake API Contract

All endpoints share the response envelope from [`api-standards.md`](../api-standards.md).

This is the patient acquisition funnel: an anonymous visitor fills the multi-step
intake **entirely in the browser**, submits it once, pays, and lands in the patient
portal — while their case enters the physician's review queue. There is **no
server-side draft** and **no safety-flag engine**: the whole assessment lives in the
browser until submit, and a licensed physician reviews the raw answers and prescribes.

Scope: GLP-1 only (`product: "glp1"`). The strict clinical tables model only the two
GLP-1 molecules; other products have no backend.

## Contents

- [Data flow (behind the scenes)](#data-flow-behind-the-scenes)
- [Cookies & sessions](#cookies--sessions)
- [`POST /api/v1/intake/check-email`](#post-apiv1intakecheck-email) — screen-1 fail-fast email availability
- [`POST /api/v1/intake/submit`](#post-apiv1intakesubmit) — provision the account + case, auto-login
- [`PUT /api/v1/patients/me/intake`](#put-apiv1patientsmeintake) — edit the intake before payment
- [`GET /api/v1/prices`](#get-apiv1prices) — public, server-owned plan prices (what the checkout charges)
- [`POST /api/v1/checkout/complete`](#post-apiv1checkoutcomplete) — create the Stripe charge, return the client secret
- [`GET /api/v1/patients/me/case`](#get-apiv1patientsmecase) — the patient's own case
- [Setting a password](#setting-a-password) — securing the auto-provisioned account
- [Case lifecycle & status](#case-lifecycle--status)
- [Leads / retargeting](#leads--retargeting)
- [Answers → clinical column mapping](#answers--clinical-column-mapping)
- [Enums & data model](#enums--data-model)

---

## Data flow (behind the scenes)

Read this first — it explains what the two API calls actually do.

**1. The intake is collected client-side.** Every question the visitor answers is
written to the browser's `localStorage` (key `yourcompany-intake`). The only server call
during the funnel is **one** request when they leave the first screen —
`POST /intake/check-email` (email fail-fast + [lead capture](#leads--retargeting)).
No account, no case, no session cookie until submit. A refresh or a return days later
resumes from `localStorage` on the same browser.

**2. Submit provisions everything in one call.** When the visitor finishes and
submits, the frontend sends the **entire** answer set once to `POST /intake/submit`.
The server, in a single transaction:

```
reject if the email already exists          → 409, before any charge
create  users        (login account, no password yet)
create  patients     (medical + shipping profile)
create  intakes      (raw answers as JSONB + promoted into typed clinical columns)
create  cases        status = "awaiting_payment"
issue   bl_session   (HttpOnly auto-login cookie)
```

The visitor is now a real, logged-in patient with an **unpaid** case. No molecule is
chosen and no eligibility is judged here — `product` is provisionally
`sema_injectable` and `flag_status` is `none`.

**3. Checkout charges the card upfront (real Stripe).** The (already logged-in) patient
pays on the checkout page. `POST /checkout/complete` looks up the **server-owned** price
for `(product, plan)`, creates a Stripe customer + subscription (the first invoice is a
PaymentIntent), records a **pending** subscription with the shipping address, and returns
the **client secret**. Authenticated by the `bl_session` cookie, it:

```
lookup  plan_prices   (server-owned amount — the browser never sends a price)
create  Stripe customer + subscription (default_incomplete → first-invoice PaymentIntent)
create  subscriptions (status = "pending", + stripe customer/subscription/payment_intent ids)
update  patients      (shipping address, when sent)
return  { client_secret }        ← the case is NOT advanced here
```

The browser then confirms the charge inside Stripe's Payment Element (card data never
touches our servers). **The case does not move yet** — payment only counts once Stripe
confirms it via a signed webhook.

**4. The Stripe webhook confirms payment.** Stripe calls `POST /api/v1/webhooks/stripe`
(no JWT — verified by the `Stripe-Signature` header). On `invoice.paid` for the first
invoice it flips the subscription **pending → active** and moves the case
`awaiting_payment → awaiting_doctor_review`, atomically. This — not the browser — is what
makes a payment count.

**5. A physician reviews.** The case surfaces in the doctor's queue (see
[`CASES_API_CONTRACT.md`](../cases/CASES_API_CONTRACT.md)) as
`awaiting_doctor_review`. The physician reads every answer and decides — approve
(writes the prescription), reject (refunds the charge minus the $30 doctor fee), or
request more info. All clinical judgment is manual (no auto-flagging).

```
  browser (localStorage)          ── no server calls ──
        │  submit
        ▼
  POST /intake/submit  ──▶ users + patients + intakes + case(awaiting_payment) + bl_session
        │  pay
        ▼
  POST /checkout/complete ──▶ Stripe sub + subscription(pending) → { client_secret }
        │  browser confirms charge in Stripe's Payment Element
        ▼
  POST /webhooks/stripe (invoice.paid) ──▶ subscription → active + case → awaiting_doctor_review
        │
        ▼
  physician queue  ──▶ approve / reject(refund − $30) / request-info
```

---

## Cookies & sessions

| Cookie | Set by | Purpose |
|---|---|---|
| `bl_session` | `POST /intake/submit` | HttpOnly JWT access token → auto-login. `AuthMiddleware` accepts it as a Bearer alternative for every patient route (checkout, `/patients/me/*`). |

Send `credentials: "include"` on `submit`, `checkout/complete`, and `/patients/me/*`
so the cookie is set and replayed. Prod (cross-subdomain): `COOKIE_DOMAIN=.yourdomain.com`,
`COOKIE_SECURE=true`, `COOKIE_SAMESITE=none`. Local: empty domain, insecure, Lax.

There is **no `bl_draft` cookie** — the funnel is anonymous and client-side until submit.

---

## POST /api/v1/intake/check-email

Screen-1 call, two jobs in one trip (see [Leads / retargeting](#leads--retargeting)):
1. **Fail-fast** — is this email already registered? Routes a returning customer to
   log in *before* filling the whole form.
2. **Lead capture** — records the email (+ name) as an `open` lead so mid-funnel
   abandoners can be chased later. Best-effort — never blocks job 1.

Public. Called when the visitor leaves the first screen.

**Auth:** none.

**Body:** (`first_name` optional, only enriches the lead)

```json
{ "email": "dana@example.com", "first_name": "Dana" }
```

**Success (200):**

```json
{ "success": true, "status_code": 200, "message": "OK", "data": { "available": false } }
```

`available: false` → an account already exists (front-end shows "log in instead" and
blocks); `available: true` → free to proceed. A lead is upserted only when the email
is **not** already a registered account.

> Deliberately reveals whether an email is registered (a UX-over-privacy product
> choice). The authoritative duplicate check still runs at submit (`409`), so this
> endpoint is an optimization, not a security boundary.

**Errors:**
- `400 VALIDATION_ERROR` — missing/empty email.

---

## POST /api/v1/intake/submit

Provisions the patient account + case from the full client-side intake and logs the
patient in. Public (no token) — the patient becomes authenticated *as a result* of
this call.

**Auth:** none.

**Body:** the complete camelCase answer set (see
[mapping](#answers--clinical-column-mapping)) under `answers`:

```json
{
  "answers": {
    "product": "glp1",
    "firstName": "Dana", "lastName": "Lee",
    "email": "dana@example.com", "phone": "(555) 555-5555",
    "sexAtBirth": "female", "dob": "1990-04-12", "state": "Texas",
    "heightFt": 5, "heightIn": 6, "weightLbs": 190, "goalWeightLbs": 160,
    "glp1Contra": ["none"], "weightConditions": ["high_blood_pressure"],
    "pancreatitisSet": ["none"], "pregnancySet": ["none"],
    "priorGlp1": false,
    "allergies": "", "currentMedications": "", "otherConditions": ""
  }
}
```

Required for a valid submission: `product == "glp1"`, a parseable `dob`, a resolvable
`state`, and complete identity (`firstName`, `lastName`, `email`, `sexAtBirth`).

**Optional `attribution`** — the first-touch ad-click blob the browser captured on
landing (from `attribution.ts`). Persisted to `user_attribution` (first-touch only —
never overwritten) as the long-term backup for Meta attribution on cross-device or
>7-day-later purchases. **Contains no PHI.** The write is best-effort: a failure here
never fails the submit.

```jsonc
{
  "answers": { "...": "..." },
  "attribution": {
    "fbclid": "IwAR_xK9...", "gclid": null, "ttclid": null,
    "utm_source": "fb", "utm_medium": "paid", "utm_campaign": "1202443...",
    "utm_content": null, "utm_term": null, "utm_id": null,
    "affiliate_ref": null,
    "landing_url": "https://yourdomain.com/?fbclid=...",
    "landing_referer": "https://l.facebook.com/",
    "landing_at": "2026-07-16T09:14:00Z"    // defaults to now if omitted
  }
}
```

**Success (200):** sets the `bl_session` cookie and returns the account + case + token.

```json
{
  "success": true,
  "status_code": 200,
  "message": "Intake submitted",
  "data": {
    "user": {
      "id": "uuid", "email": "dana@example.com", "role": "patient",
      "status": "active", "email_verified": true, "password_set": false,
      "first_name": "Dana", "last_name": "Lee", "created_at": "..."
    },
    "case": {
      "id": "uuid", "status": "awaiting_payment", "type": "new",
      "product": "sema_injectable", "plan": "monthly",
      "flag_status": "none", "submitted_at": "..."
    },
    "tokens": { "access_token": "<jwt>", "refresh_token": "", "expires_in": 86400 }
  }
}
```

`product`/`plan` are provisional (molecule confirmed by the physician at approval;
real plan recorded at checkout). `access_token` is also carried by the `bl_session`
cookie — the token in the body is a convenience for non-cookie clients.

**Errors:**
- `400 VALIDATION_ERROR` — incomplete assessment (missing identity, unparseable dob, unresolvable state, or `product != "glp1"`).
- `409 EMAIL_ALREADY_EXISTS` — an account with this email exists (they should log in instead).

---

## PUT /api/v1/patients/me/intake

Edit-before-payment. A patient who already submitted (and is thus logged in) can go
back through the funnel and re-submit; this **updates** their existing case instead of
creating a duplicate. Editing is allowed only while the case is `awaiting_payment` —
once paid, it's locked.

**Auth:** `bl_session` cookie or Bearer, role `patient`.

**Body:** the full answer set, same shape as [`/intake/submit`](#post-apiv1intakesubmit).

```json
{ "answers": { "product": "glp1", "firstName": "Dana", "...": "..." } }
```

Updates the logged-in patient's `users` (name/phone/dob) + `patients` identity + the
`intakes` answers (clinical columns re-derived), and keeps the case's `assigned_state`
in sync if the patient changed states. **Email is immutable here** — it's the account
key; a changed email in the body is ignored.

**Success (200):** the updated case summary (same shape as submit's `case`).

**Errors:**
- `400 VALIDATION_ERROR` — incomplete assessment (same rules as submit).
- `409 CASE_ALREADY_DECIDED` — the case is past `awaiting_payment` (already paid / in the doctor's queue) → locked, can't edit.
- `404 CASE_NOT_FOUND` / `PATIENT_NOT_FOUND` — no editable case for this account.
- `401` / `403` — missing/invalid session or non-patient role.

> The frontend decides create vs update from a `submittedAt` flag in its store: the
> first finish calls `POST /intake/submit`; any later finish calls this `PUT`. The flag
> is cleared at checkout-complete, so a brand-new intake creates again.

---

## GET /api/v1/prices

The public, server-owned price list. The checkout displays these so **what's shown is
exactly what's charged** — the browser never computes or sends a price. Sourced from the
`plan_prices` table (seeded from [`pricing-routing.md`](../../docs/pricing-routing.md)).

**Auth:** none (prices are public).

**Success (200):** `data` is an **object** — `plans[]` (one row per active `(product, plan)`)
plus the flat, server-owned add-on fees. Amounts are in **cents**. `renewal_price_cents` is
present **only for the monthly plan** (its higher recurring rate). The **doctor fee is not
exposed** — it's internal economics (never shown to the customer); the refund math reads it
server-side.

```json
{
  "success": true, "status_code": 200, "message": "OK",
  "data": {
    "plans": [
      { "product": "sema_injectable", "plan": "monthly",      "cycle_months": 1,  "price_cents": 24900, "renewal_price_cents": 29900 },
      { "product": "sema_injectable", "plan": "three_month",  "cycle_months": 3,  "price_cents": 71100 },
      { "product": "sema_injectable", "plan": "six_month",    "cycle_months": 6,  "price_cents": 142200 },
      { "product": "sema_injectable", "plan": "twelve_month", "cycle_months": 12, "price_cents": 238800 },
      { "product": "tirz_injectable", "plan": "monthly",      "cycle_months": 1,  "price_cents": 29900, "renewal_price_cents": 39900 },
      { "product": "tirz_injectable", "plan": "three_month",  "cycle_months": 3,  "price_cents": 101700 },
      { "product": "tirz_injectable", "plan": "six_month",    "cycle_months": 6,  "price_cents": 179400 },
      { "product": "tirz_injectable", "plan": "twelve_month", "cycle_months": 12, "price_cents": 339600 }
    ],
    "priority_review_fee_cents": 3995
  }
}
```

| Field | Notes |
|---|---|
| `plans[]` | One entry per active `(product, plan)`. |
| `price_cents` | Total charged upfront for the plan (in cents). |
| `renewal_price_cents` | Monthly plan only — the recurring price after the promotional first month. Omitted for multi-month plans. |
| `cycle_months` | Billing-cycle length: `1 / 3 / 6 / 12`. |
| `priority_review_fee_cents` | The **"front of the line"** upsell fee. Flat (not per-plan), so it sits beside `plans[]`. **Display only** — the checkout renders this, but the charge always uses the server's own value; the client only sends the `priority_review` opt-in flag. |

---

## POST /api/v1/checkout/complete

Creates the **real** upfront Stripe charge for the patient's chosen plan and returns the
**client secret** the browser confirms it with. The patient is already provisioned + logged
in from submit. This looks up the server-owned price, ensures a Stripe customer, creates a
subscription (`default_incomplete` — the first invoice is a PaymentIntent), records a
**pending** subscription, and **captures the shipping address**. It **does NOT advance the
case** — the [Stripe webhook](#data-flow-behind-the-scenes) does, after the charge is
confirmed.

**Auth:** `bl_session` cookie **or** `Authorization: Bearer <access_token>`, role `patient`.

**Body:**

```json
{
  "product": "sema_injectable",
  "plan": "monthly",
  "ship_street": "123 Main St",
  "ship_apt": "4B",
  "ship_city": "Austin",
  "ship_zip": "78701",
  "priority_review": false,
  "fbc": "fb.1.1721145600000.IwAR_xK9...",
  "fbp": "fb.1.1721145600000.9876543210"
}
```

| Field | Required | Notes |
|---|---|---|
| `product` | yes | `sema_injectable \| tirz_injectable` |
| `plan` | yes | `monthly \| three_month \| six_month \| twelve_month` |
| `ship_street` | no\* | Street address. The delivery address is persisted on the patient **only when this is non-empty**. |
| `ship_apt` | no | Apartment/suite (may be empty). |
| `ship_city` | no\* | City. |
| `ship_zip` | no\* | 5-digit ZIP. |
| `priority_review` | no | `true` opts into the **"front of the line"** upsell — a one-time fee added to the first invoice. Defaults to `false` when omitted. **The client sends only the opt-in flag; the amount is server-owned** (never sent by, or trusted from, the browser). Read the display amount from [`GET /prices`](#get-apiv1prices) → `priority_review_fee_cents`. |
| `fbc` | no | Meta click id, resolved in the browser (`_fbc` cookie, else rebuilt from the stored `fbclid`). |
| `fbp` | no | Meta browser id (`_fbp` cookie only — no fallback exists). |

**Meta attribution (`fbc`/`fbp`):** when `fbc` is present, the server writes a
`meta_attribution` row keyed by the Stripe **payment-intent id**, storing `fbc`/`fbp`
plus the **IP and User-Agent it reads off the request** (never client-sent). That row is
what the later `invoice.paid` webhook reads to fire the Meta **Purchase** event — the
webhook only knows "`pi_…` paid" and has no browser to ask. An **InitiateCheckout**
event also fires here, server-side. Both are **no-ops unless `META_SEND_CONVERSIONS=true`**,
and both carry only value + a generic plan label — never the molecule, dose, or any
intake answer. Omitting `fbc` simply skips attribution; checkout works normally.

\* Optional at the API layer — a `product`+`plan`-only body still succeeds and leaves any existing
address untouched (backward-compatible during rollout). The checkout UI, however, requires
street/city/zip before enabling **Continue to payment**. **`ship_state` is intentionally NOT sent** —
the backend keeps the code-normalized 2-letter state captured at intake, because routing and
pharmacy eligibility depend on it.

**Success (200):** the Stripe client secret. The case stays `awaiting_payment` until the webhook.

```json
{
  "success": true,
  "status_code": 200,
  "message": "Checkout started",
  "data": { "client_secret": "pi_..._secret_..." }
}
```

The browser mounts Stripe's Payment Element with this `client_secret` and calls
`confirmPayment`. Card data never touches our servers (PCI SAQ A).

**Errors:**
- `400 VALIDATION_ERROR` — unknown `plan`/`product`, or the patient's case is not in `awaiting_payment` (already paid / no payable case).
- `404 CASE_NOT_FOUND` — the patient has no case.
- `404 PLAN_PRICE_NOT_FOUND` — no active price for the `(product, plan)`.
- `401 UNAUTHORIZED` / `403 FORBIDDEN` — missing/invalid session, or non-patient role.

> Idempotency: the Stripe call uses key `checkout_<case_id>`, so a retry/double-click returns
> the same PaymentIntent instead of charging twice.

---

## GET /api/v1/patients/me/case

The logged-in patient's own case + identity + weight snapshot (drives the patient
dashboard).

**Auth:** `bl_session` cookie or Bearer, role `patient`.

**Success (200):**

```json
{
  "success": true, "status_code": 200, "message": "OK",
  "data": {
    "case": { "id": "uuid", "status": "awaiting_doctor_review", "product": "sema_injectable", "plan": "monthly", "flag_status": "none", "submitted_at": "..." },
    "patient": { "first_name": "Dana", "last_name": "Lee", "email": "dana@example.com", "ship_state": "TX", "joined_at": "..." },
    "weight": { "start_lb": 190, "current_lb": 190, "goal_lb": 160 }
  }
}
```

`current_lb == start_lb` until a weight-tracking backend exists; `goal_lb` comes from
the intake answers.

---

## GET /api/v1/patient/shipments

The patient's full order history, newest first (drives the portal's Order History
list). One row per pharmacy order, joined with the product it ships.

**Auth:** `bl_session` cookie or Bearer, role `patient`.

**Success (200):**

```json
{
  "success": true, "status_code": 200, "message": "OK",
  "data": [
    {
      "id": "uuid",
      "product": "semaglutide",
      "strength": "5mg/mL",
      "pharmacy": "lifefile",
      "transmit_status": "sent",
      "fulfillment_status": "shipped",
      "tracking_number": "1Z...",
      "shipped_at": "2026-07-08T00:00:00Z",
      "created_at": "2026-07-05T00:00:00Z"
    }
  ]
}
```

- Empty array until the first order exists.
- `fulfillment_status` / `tracking_number` / `shipped_at` stay null until the
  pharmacy pushes updates.
- The single-current-shipment view stays at `GET /api/v1/patient/shipment`.

---

## GET + PUT /api/v1/patient/shipping-address

The current delivery address — what the next pharmacy send ships to (the transmit
worker reads the patient row fresh at send time, so an update applies to the next
box automatically).

**Auth:** `bl_session` cookie or Bearer, role `patient`.

**GET success (200):**

```json
{
  "success": true, "status_code": 200, "message": "OK",
  "data": { "street": "1428 Valencia St", "apt": "3B", "city": "San Francisco", "state": "CA", "zip": "94110" }
}
```

**PUT request** (state is deliberately absent — it drives pharmacy
licensing/routing, so a state move goes through support):

```json
{ "street": "1428 Valencia St", "apt": "3B", "city": "San Francisco", "zip": "94110" }
```

- `street` (required, ≤120), `apt` (optional, ≤40), `city` (required, ≤80),
  `zip` (required, 5 digits).
- **PUT success (200):** same shape as GET, with the preserved `state`.

---

## PUT /api/v1/patient/profile

Rename the patient. Updates the clinical record (`patients`) and the auth
account (`users`) in one transaction so the portal, prescriptions, and emails
all agree. Email / phone / DOB are support-only changes.

**Auth:** `bl_session` cookie or Bearer, role `patient`.

**Request:**

```json
{ "first_name": "Vishal", "last_name": "Singh" }
```

Both required, ≤50 chars.

**Success (200):**

```json
{
  "success": true, "status_code": 200, "message": "Profile updated",
  "data": { "first_name": "Vishal", "last_name": "Singh" }
}
```

---

## GET /api/v1/patient/billing-history

The patient's charge history (drives the portal's Billing History list).

**Auth:** `bl_session` cookie or Bearer, role `patient`.

**Success (200):**

```json
{
  "success": true, "status_code": 200, "message": "OK",
  "data": {
    "items": [
      { "amount_cents": 29900, "date": "2026-08-18T00:00:00Z", "status": "upcoming" },
      { "amount_cents": 107090, "date": "2026-07-18T00:00:00Z", "status": "paid", "receipt_url": "https://invoice.stripe.com/..." }
    ]
  }
}
```

- `paid` rows come from the `payments` table — one row per paid Stripe invoice,
  written by the `invoice.paid` webhook. `amount_cents` is the real charged total
  (including one-time addons). `receipt_url` is Stripe's hosted receipt page.
- The `upcoming` row (first, at most one) is derived from the active
  subscription's `current_period_end` + recurring `amount_cents`; absent when
  there is no active subscription or no renewal date yet.
- History starts from when the payments table shipped — older invoices are not
  backfilled.

---

## Setting a password

Checkout-provisioned accounts have **no password** (`password_set: false` on
`GET /users/me`). Two ways to secure the account:

- **In-session (fresh signup, still logged in):** the dashboard lets the patient set a
  password directly — the live `bl_session` is proof enough.
- **Later / other device / logged out:** `POST /auth/setup-password/request`
  `{ "email": "..." }` emails a one-time token link (only for a passwordless
  auto-provisioned account; silent no-op otherwise → always `200`, anti-enumeration).
  The link is consumed by `POST /auth/reset-password`.

See [`AUTH_API_CONTRACT.md`](../auth/AUTH_API_CONTRACT.md) for the auth endpoints.

---

## Case lifecycle & status

```
(client-side form) ──submit──▶ awaiting_payment ──checkout+webhook──▶ awaiting_doctor_review ──physician──▶ approved / rejected
                    account created,             charge confirmed,               doctor reviews
                    logged in                    enters queue                    raw answers
```

| Status | Meaning | Set by |
|---|---|---|
| `awaiting_payment` | account + case created, not yet paid (**editable** via `PUT /patients/me/intake`) | `POST /intake/submit` |
| `awaiting_doctor_review` | charge confirmed, sitting in the physician queue | Stripe webhook (`invoice.paid`), **not** `/checkout/complete` |
| `awaiting_info` / `awaiting_patient_response` | physician needs / requested more info | physician decision |
| `approved` / `rejected` / `completed` | terminal (reject refunds the charge minus the $30 doctor fee) | physician / fulfillment |

> The `draft` status still exists in the enum but is **unreachable** in this flow —
> cases are created directly as `awaiting_payment`.

---

## Leads / retargeting

Because the funnel is client-side and the account is only created at submit, a visitor
who bails mid-form leaves **no `users`/`patients` row**. To retarget those abandoners we
capture the email early, in its own table, before any account exists.

**`leads` table** — one row per email that started the funnel:

| Column | Purpose |
|---|---|
| `email` (unique), `first_name` | who to contact |
| `status` | `open` (started, not converted) → `converted` (became a patient) |
| `last_step` | *(nullable)* personalization hook — which step they reached; empty for now |
| `answers` (JSONB) | *(nullable)* personalization hook — partial answers; empty for now |
| `created_at` / `updated_at` / `converted_at` | timing |

**Lifecycle:**
- **Capture** — `POST /intake/check-email` upserts an `open` lead (piggybacked on the screen-1 email check; best-effort).
- **Convert** — `POST /intake/submit` marks that email's lead `converted`.
- **Chase** *(not built yet)* — a background worker or admin action emails `open` leads older than N hours ("finish your assessment"). `last_step`/`answers` are reserved so those emails can be personalized later without a schema change.

> This is the **capture foundation only**. The sender is deliberately deferred —
> captured leads are time-sensitive (you can't retroactively collect people who
> already left), but sending can be added anytime on top of this table.

## Answers → clinical column mapping

At submit the camelCase answers are stored raw in `intakes.answers` (JSONB) **and**
promoted into the typed clinical columns the physician review screen reads:

| Answer(s) | Column(s) |
|---|---|
| `heightFt`*12 + `heightIn` | `height_in` |
| `weightLbs` | `weight_lb` |
| — (recomputed server-side, `703·w/in²`) | `bmi` |
| `glp1Contra: ["mtc","men2","hypersensitivity"]` | `mtc_history` / `men2_history` (yes/no) + `hypersensitivity_glp1` (+ substance) |
| `weightConditions` (`diabetes`→`type2_diabetes`; `none` dropped) | `comorbidities[]` |
| `pancreatitisSet` | `active_pancreatitis` / `pancreatitis_history` / `type1_diabetes` / `dka_history` |
| `pregnancySet` | `pregnant_or_breastfeeding` / `trying_to_conceive` |
| `priorGlp1` (+ `lastInjectionDate`, `monthsOnGlp1`) | `glp1_use` (+ `glp1_last_injection_date`, `glp1_months_on_therapy`) |
| `currentMedications` / `allergies` / `otherConditions` / `pastSurgeries` | free-text columns (physician reads) |
| `state` (full name or 2-letter) | normalized to USPS on `patients.ship_state` + `cases.assigned_state` |

Identity fields (`firstName`, `lastName`, `email`, `phone`, `dob`, `sexAtBirth`,
`state`) become the `users` + `patients` rows.

---

## Enums & data model

- **Case status:** `draft` (unused), `awaiting_payment`, `awaiting_doctor_review`, `awaiting_info`, `awaiting_patient_response`, `approved`, `rejected`, `completed`.
- **Product:** `sema_injectable`, `tirz_injectable` (submit sets `sema_injectable` provisionally; physician confirms at approval).
- **Plan:** `monthly`, `three_month`, `six_month`, `twelve_month`.
- **Flag status:** `none` (always, until the flag engine is reintroduced), `red`, `yellow`.

**Rows created at submit:** `users` (role `patient`, no password) · `patients`
(1:1 to the user) · `intakes` (answers JSONB + clinical columns, linked to the
patient) · `cases` (1 per submission, `awaiting_payment`) · `user_attribution`
(first-touch ad click, only when `attribution` is sent).
**Rows created at checkout:** `subscriptions` (status `pending`, with the Stripe
customer/subscription/payment_intent ids + the snapshot amount and doctor fee) ·
`meta_attribution` (keyed by the payment-intent id, only when `fbc` is sent).
**On the Stripe webhook (`invoice.paid`):** the subscription flips `pending → active`
and the case advances `awaiting_payment → awaiting_doctor_review`. On a physician
**reject**, the subscription is refunded (`price − doctor_fee`) and marked `refunded`.
