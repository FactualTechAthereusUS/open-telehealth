# Subscription — API Contract

> The patient's paid plan — one per patient. Created at checkout, kept current by Stripe.
> All responses use the shared envelope in [API-STANDARDS.md](../API-STANDARDS.md).

## Statuses

- `pending` — created at checkout, not paid yet.
- `active` — payment confirmed; the live plan.
- `past_due` — a renewal charge failed.
- `paused` — plan paused (no charges, no shipments).
- `canceled` — stopped; no more renewals.
- `refunded` — first charge refunded (a physician rejected the case).

---

## GET /api/v1/patients/me/subscription

- Returns the logged-in patient's own plan (drives the patient dashboard).
- **Auth:** `bl_session` cookie or Bearer, role `patient`.
- **Request body:** none.

**Success — 200:**

```json
{
  "success": true, "status_code": 200, "message": "OK",
  "data": {
    "id": "uuid",
    "product": "sema_injectable",
    "plan": "monthly",
    "status": "active",
    "amount_cents": 29900,
    "started_at": "2026-07-01T00:00:00Z",
    "current_period_end": "2026-08-01T00:00:00Z",
    "card_last4": "4242",
    "card_brand": "visa"
  }
}
```

**Fields:**

- `product` — `sema_injectable` or `tirz_injectable`.
- `plan` — `monthly` / `quarterly` / `biannual` / `annual`.
- `amount_cents` — recurring price in cents (server-owned).
- `current_period_end` — next charge date. Omitted until a renewal is set (UI shows `—`).
- `card_last4` / `card_brand` — the saved card. Omitted until the card is saved at checkout.
  Display-safe — never the full card number.

**Errors:**

- `404 CASE_NOT_FOUND` — the patient has not checked out yet (frontend treats this as "no plan").

```json
{
  "success": false, "status_code": 404, "message": "Not found",
  "error": { "code": "CASE_NOT_FOUND", "details": "subscription not found" }
}
```

- `401 UNAUTHORIZED` — missing or invalid session.

**cURL:**

```bash
curl http://localhost:8080/api/v1/patients/me/subscription \
  -b "bl_session=<jwt>"
```

---

## GET /api/v1/admin/subscriptions

- Returns all subscriptions for the admin console.
- **Auth:** Bearer token, role `admin`.
- **Query params:**
  - `limit` — default `50`, max `200`.
  - `offset` — default `0`.

**Success — 200:**

```json
{
  "success": true, "status_code": 200, "message": "OK",
  "data": {
    "items": [
      {
        "id": "uuid",
        "patient_id": "uuid",
        "patient_name": "Dana Lee",
        "plan": "monthly",
        "status": "active",
        "started_at": "2026-07-01T00:00:00Z"
      }
    ],
    "summary": { "total": 120, "active": 98, "past_due": 4 }
  }
}
```

**Fields:**

- `items[]` — one row per subscription: id, patient, plan, status, start date.
- `summary` — counts: `total`, `active`, `past_due`.

**Errors:**

- `401 UNAUTHORIZED` — missing or invalid token.
- `403 FORBIDDEN` — authenticated but not an admin.

**cURL:**

```bash
curl "http://localhost:8080/api/v1/admin/subscriptions?limit=50&offset=0" \
  -H "Authorization: Bearer <admin_token>"
```

---

## See also

- Created at checkout → [INTAKE_API_CONTRACT.md](../intake/INTAKE_API_CONTRACT.md).
- Turned active, card saved, refunded → [STRIPE-DATA-FLOW.md](../stripe/STRIPE-DATA-FLOW.md).
