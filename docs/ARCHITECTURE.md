# Architecture

## The one-paragraph version

A patient answers a medical questionnaire and pays. That creates a **case**, which
is the central object in the entire system. The case sits in a queue until a
licensed physician reviews it. If the physician approves, the system writes a
**prescription**, picks a pharmacy that is licensed in the patient's state and
can make the requested formulation, and queues the order. A background worker
transmits the order to that pharmacy's API. The pharmacy ships and calls back
with a tracking number. The patient sees it in their portal. Every state change
along the way fires an email.

Everything else in this codebase exists to support that one sentence.

---

## The case lifecycle

The case is a state machine. Understanding these states is understanding the
product.

```
   draft
     │  patient completes intake
     ▼
awaiting_payment
     │  Stripe webhook confirms payment
     ▼
awaiting_doctor_review  ◄──────────────┐
     │                                 │
     ├── physician requests info ──► awaiting_info
     │                                 │  patient answers
     │                                 └─────────────┘
     │
     ├── physician rejects ──► rejected  (refund issued)
     │
     └── physician approves ──► approved
                                   │  prescription written, order queued
                                   │  outbox worker transmits to pharmacy
                                   │  pharmacy ships, webhook returns tracking
                                   ▼
                               completed
```

Two points that matter more than they look:

**Payment comes before review, not after.** The Stripe webhook is the only thing
that moves a case into the physician queue. If webhooks are not reaching you,
cases silently pile up in `awaiting_payment` and no doctor ever sees them. This
is the single most common way to break the system.

**Rejection is a money event.** A physician rejecting a case triggers a refund.
If you change the pricing model, check the refund path with it.

---

## The three-layer rule

Every feature in this codebase follows the same shape, and nothing is allowed to
skip a layer.

```
HTTP request
    ↓
Handler      internal/<domain>/handler.go     parses and validates input, returns JSON
    ↓
Service      internal/<domain>/service.go     all business rules live here
    ↓
Repository   internal/<domain>/repository.go  talks to the database
    ↓
sqlc         internal/db/                     generated, never edited by hand
    ↓
PostgreSQL
```

The rules are absolute:

- A handler never touches the database. It calls a service.
- A service never touches sqlc. It calls a repository.
- A repository converts generated `db.*` types into domain types before returning.

The reason is testability and blast radius. Business logic that lives in handlers
cannot be tested without faking HTTP, and business logic that lives in SQL cannot
be tested at all.

### Why sqlc and not an ORM

`internal/db/` is **generated code**. You write real SQL in `db/queries/*.sql`,
run `make sqlc-gen`, and get type-safe Go functions out. A typo in a column name
is a compile error, not a 3am production error.

Never edit `internal/db/` by hand. Your changes will be erased the next time
anyone regenerates.

---

## Package map

| Package | Lines | What lives there |
|---|---|---|
| `internal/db` | 7,475 | Generated sqlc code. Do not edit. |
| `internal/cases` | 2,593 | The physician review queue and case state machine |
| `internal/intake` | 2,143 | Questionnaire, eligibility, checkout, patient self-service |
| `internal/admin` | 1,966 | Admin read models across every domain |
| `internal/dto` | 1,616 | Request and response shapes for the HTTP boundary |
| `internal/auth` | 1,488 | JWT, refresh rotation, password reset, OAuth, admin signup |
| `internal/domain` | 1,020 | Core types and business invariants. No I/O. |
| `internal/webhooks` | 930 | Inbound Stripe and pharmacy callbacks |
| `internal/service/messaging` | 869 | Email rendering and delivery, 26 templates |
| `internal/pharmacygateway` | 615 | Pharmacy API clients behind one interface |
| `internal/transmit` | 508 | Builds the outbound order payload |
| `internal/prescribing` | 420 | Picks pharmacy and formulation for a prescription |
| `internal/container` | 502 | Composition root. Wires everything together. |
| `internal/live` | 421 | Real-time admin dashboard snapshot |
| `internal/checkins` | 662 | 90-day patient check-ins that gate refills |
| `internal/messages` | 658 | Patient and clinician messaging with attachments |

Start reading at `internal/container/container.go`. It constructs every
repository, every service and every handler in dependency order, so it is a map
of the whole application in one file.

---

## How a pharmacy order actually leaves the building

This is the part people get wrong, so it is worth spelling out.

1. A physician approves a case.
2. `internal/prescribing` chooses a pharmacy. It filters by **state licensure**
   (the pharmacy must be licensed where the patient lives) and by **formulation
   availability** (the pharmacy must be able to compound what was prescribed),
   then takes the lowest-priority-number candidate. If the patient asked for a
   specific carrier and the primary pharmacy cannot do it, it falls back.
3. A row is written to `pharmacy_orders` with status `queued`. **Nothing has been
   sent yet.** The database is the queue.
4. A background worker, `pharmacy-outbox`, wakes every 30 seconds, picks up
   queued orders, builds the vendor payload in `internal/transmit`, and posts it.
5. The pharmacy later calls `POST /api/v1/webhooks/lifefile/order-status` with
   shipping and tracking. That request is authenticated with HTTP Basic, and the
   password is checked as `SHA-256(presented) == token_hash` against
   `pharmacy_webhook_tokens`. Raw tokens are never stored.

**The safety valve:** the outbox worker does not run at all unless
`LIFEFILE_SUBMIT_ENABLED=true`. While it is false, orders queue up in the
database and go nowhere. This exists so you can run the entire system end to end,
see the orders accumulate, verify they are correct, and only then flip the switch.
Leave it false until you have deliberately decided otherwise.

### Adding a second pharmacy

`pharmacygateway.Gateway` is an interface. A new pharmacy is:

1. A new file in `internal/pharmacygateway/` implementing that interface.
2. A row in the `pharmacies` table with its code, name and integration type.
3. Rows in `pharmacy_states` for every state it is licensed in.
4. A row in `pharmacy_policies` for its refill and box cadence rules.
5. Rows in `formulations` for what it can actually make.

Steps 2 to 5 are data, not code. A pharmacy that behaves differently (allows
refills, ships three months at a time) is a configuration row, not a rewrite.
That was a deliberate design choice and it is worth preserving.

---

## Background workers

Two run continuously, both wired in `container.StartServices`:

| Worker | Interval | Job |
|---|---|---|
| `pharmacy-outbox` | 30 seconds | Transmit queued pharmacy orders |
| `delivery-email-fallback` | 1 hour | Send delivery emails the webhook missed |

The pattern is `worker.NewTickerWorker(name, interval, fn)`. They receive a
context that is cancelled on shutdown, so they stop cleanly. Add new scheduled
work the same way rather than reaching for cron.

---

## Authentication

Four roles, each with its own route group and its own middleware guard:
`/admin`, `/patient`, `/physician`, and public.

- Access tokens are JWTs signed HS256 with `JWT_SECRET`. Short-lived.
- Refresh tokens are **rotating** and stored in the database. Using one
  invalidates it and issues a new one, so a stolen refresh token is usable at
  most once and the theft is detectable.
- Passwords are bcrypt. The `must_change_password` flag forces a reset on first
  login, which is how seeded and admin-created accounts are handled safely.
- Admin accounts cannot be self-registered. `POST /api/v1/auth/admin/signup`
  requires `ADMIN_SECRET_KEY` in the body, which only the operator holds.

Cookies are configured by `COOKIE_DOMAIN`, `COOKIE_SECURE` and `COOKIE_SAMESITE`.
In production set `COOKIE_SECURE=true` and `COOKIE_DOMAIN` to your apex domain so
the four frontends share a session.

---

## Database

25 tables, 52 migrations, applied automatically on container start by
`entrypoint.sh`. Core groups:

- **Identity** — `users`, `refresh_tokens`, `password_reset_tokens`, `email_verification_tokens`
- **People** — `patients`, `physicians`, `physician_licenses`
- **Clinical** — `intakes`, `cases`, `check_ins`, `prescriptions`
- **Commerce** — `plan_prices`, `payments`, `subscriptions`
- **Fulfilment** — `pharmacies`, `pharmacy_states`, `pharmacy_policies`, `pharmacy_orders`, `pharmacy_webhook_tokens`, `formulations`, `dosing_steps`
- **Growth** — `leads`, `messages`, `meta_attribution`, `user_attribution`

Migrations are immutable once applied. To change something, add a new migration.
Never edit an old one that has already run somewhere.

---

## Adding a feature

The full recipe is in [CLAUDE.md](../CLAUDE.md) and it is worth following exactly,
because the container wiring is easy to get subtly wrong. In outline:

migration → query → `make sqlc-gen` → domain type → mapper → repository →
service → handler → DTOs → wire in container → register route → write the
contract doc in `tech-docs/`.

Eleven steps sounds like a lot. It is the same eleven steps every time, and it is
why a codebase this size stays navigable.
