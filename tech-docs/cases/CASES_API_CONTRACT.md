# Cases API Contract

All endpoints share the response envelope from [`api-standards.md`](../api-standards.md).

These are the physician's case endpoints: the **queue** (Screen 1), the **review
cockpit** (Screen 2), and the **decision** actions. A physician sees only cases in
states they hold an **active** license for — the queue is a shared pool filtered
by license, not one queue per doctor. Each case was stamped by the safety-flag
engine at creation with a `flag_status` (🔴/🟡/✅) and a frozen `flag_snapshot`.

## Contents

- [Queue model](#queue-model)
- [`GET /api/v1/cases`](#get-apiv1cases) — the physician's queue (filtered, sorted, with counts)
- [`GET /api/v1/cases/:id`](#get-apiv1casesid) — a single case
- [`GET /api/v1/cases/:id/review`](#get-apiv1casesidreview) — the review cockpit (flags + intake + eligibility + suggested Rx)
- [`POST /api/v1/cases/:id/approve`](#post-apiv1casesidapprove) — approve → creates the signed prescription
- [`POST /api/v1/cases/:id/reject`](#post-apiv1casesidreject) — reject with a coded reason
- [`POST /api/v1/cases/:id/request-info`](#post-apiv1casesidrequest-info) — send back for more info
- [Decision rules](#decision-rules)
- [Enums & data model](#enums--data-model)

## Queue model

- **Who sees what:** a case with `assigned_state = "TX"` is visible only to
  physicians with an active `TX` license. A physician with no active licenses
  gets an empty queue (`200`, all counts `0`).
- **Which cases:** only actively reviewable cases — `status` in `awaiting_doctor_review` or
  `awaiting_patient_response`. Approved/rejected/completed and
  `awaiting_info` (waiting on the patient) are excluded.
- **Sort order** (top to bottom):
  1. 🔴 red-flagged first
  2. new cases (`awaiting_doctor_review`), oldest first
  3. returned from request-info (`awaiting_patient_response`)
  4. refills (`type = refill`)

  within each group, oldest `submitted_at` first.

---

## GET /api/v1/cases

Returns the calling physician's queue with bucket counts.

**Auth:** `Authorization: Bearer <access_token>` with role `physician`.

**Query params:**

| Param | Required | Default | Notes |
|---|---|---|---|
| `limit` | no | 50 | Capped at 200; non-numeric/negative falls back to default |
| `offset` | no | 0 | Non-numeric/negative falls back to 0 |

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Queue retrieved",
  "data": {
    "counts": { "total": 5, "red": 2, "yellow": 1 },
    "items": [
      {
        "id": "uuid",
        "patient_name": "Owen D.",
        "age": 47,
        "sex": "male",
        "product": "tirz_injectable",
        "bmi": 33.1,
        "state": "TX",
        "flag_status": "red",
        "flag_summary": "MTC/MEN2 history",
        "type": "new",
        "status": "awaiting_doctor_review",
        "submitted_at": "2026-07-05T09:00:00Z"
      }
    ]
  }
}
```

Field notes:
- `patient_name` is first name + last initial (`"Owen D."`) for queue privacy.
- `bmi` is omitted when the case has no intake (e.g. a refill).
- `flag_summary` is the leading flag's one-line summary (reds first); omitted when there are no flags.
- `counts` are for the physician's whole filtered queue, independent of `limit`/`offset`.

**Errors:** `UNAUTHORIZED` (401), `FORBIDDEN` (403 — token is not a physician).

**cURL:**
```bash
curl "http://localhost:8080/api/v1/cases?limit=25&offset=0" \
  -H "Authorization: Bearer <physician_access_token>"
```

---

## GET /api/v1/cases/:id

Fetch a single case by id, including the full frozen `flag_snapshot`. This is the
raw case row; for the physician's working screen use
[`GET /cases/:id/review`](#get-apiv1casesidreview), which adds grouped intake,
eligibility, and the prescribing pre-fill.

**Auth:** `Authorization: Bearer <access_token>` with role `physician`.

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Case retrieved",
  "data": {
    "id": "uuid",
    "patient_id": "uuid",
    "intake_id": "uuid",
    "type": "new",
    "status": "awaiting_doctor_review",
    "assigned_state": "TX",
    "product": "tirz_injectable",
    "plan": "twelve_month",
    "flag_status": "red",
    "flag_snapshot": {
      "status": "red",
      "flags": [
        {
          "level": "red",
          "code": "mtc_men2_history",
          "summary": "MTC/MEN2 history",
          "reject_code": "absolute_contraindication_mtc_men2"
        }
      ]
    },
    "submitted_at": "2026-07-05T09:00:00Z",
    "created_at": "2026-07-05T09:00:00Z",
    "updated_at": "2026-07-05T09:00:00Z"
  }
}
```

Nullable fields (`reviewed_by`, `reviewed_at`, `decision`, `reject_reason_code`,
`reject_reason_text`, `physician_note`) are omitted until a decision is made.

**Error — bad id (400):**
```json
{
  "success": false,
  "status_code": 400,
  "message": "Invalid case id",
  "error": { "code": "VALIDATION_ERROR", "details": "invalid UUID length: 3" }
}
```

**Error — not found (404):**
```json
{
  "success": false,
  "status_code": 404,
  "message": "Case not found",
  "error": { "code": "CASE_NOT_FOUND", "details": "case not found" }
}
```

**Errors:** `UNAUTHORIZED` (401), `FORBIDDEN` (403).

**cURL:**
```bash
curl "http://localhost:8080/api/v1/cases/<case_id>" \
  -H "Authorization: Bearer <physician_access_token>"
```

---

## GET /api/v1/cases/:id/review

The physician's working screen: the case, the identified patient, the eligibility
summary, the frozen safety flags, the intake grouped into clinical sections, and a
**freshly-computed** suggested prescription. Nothing here is stored — the pre-fill
is recomputed on every call (doses/pharmacies can change), unlike the frozen flags.

**Auth:** `Authorization: Bearer <access_token>` with role `physician`. A physician
**not** licensed in the case's `assigned_state` gets `404 CASE_NOT_FOUND` (cases in
other states are not enumerable).

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Case review retrieved",
  "data": {
    "case": {
      "id": "uuid", "product": "sema_injectable", "plan": "three_month",
      "type": "new", "status": "awaiting_doctor_review", "flag_status": "yellow",
      "submitted_at": "2026-07-05T09:00:00Z"
    },
    "patient": { "name": "Owen Daniels", "age": 47, "sex": "male", "state": "TX" },
    "eligibility": {
      "bmi": 33.1, "height_in": 70, "weight_lb": 231,
      "qualifies": true, "comorbidities": ["high_blood_pressure"]
    },
    "flags": [
      { "level": "yellow", "code": "prior_glp1", "summary": "Prior/current GLP-1 use — match dose" }
    ],
    "intake": {
      "contraindications": [ { "label": "MTC history", "value": "no" } ],
      "glp1_history":      [ { "label": "Prior/current GLP-1 use", "value": "yes" } ],
      "meds_and_history":  [ { "label": "Current medications", "value": "—" } ],
      "vitals":            [ { "label": "BMI", "value": "33.1" } ]
    },
    "suggested": {
      "molecule": "semaglutide",
      "pharmacy": "lifefile",
      "carrier": "pyridoxine_b6",
      "sku": "Semaglutide/Pyridoxine B6 1.5mg-8mg/mL injectable",
      "dose": {
        "label": "Month 1", "drug_name": "SE1.5-Semaglutide/Pyridoxine",
        "strength": "1.5mg-8mg/mL", "qty_ml": 1, "days_supply": 28,
        "sig": "Weeks 1–4: inject 0.21 mg (14 units) subcutaneously once weekly."
      },
      "ladder": [ { "label": "Month 1", "drug_name": "...", "strength": "...", "qty_ml": 1, "days_supply": 28, "sig": "..." } ],
      "alternatives": [ { "pharmacy": "partner_b", "carrier": "glycine", "sku": "..." } ]
    }
  }
}
```

Field notes:
- `intake` sections are flat `{ label, value }` lists so the frontend renders them without knowing the schema. `"—"` means the patient left it blank.
- `eligibility.qualifies` mirrors the BMI rule (≥30, or 27–29.9 with a qualifying comorbidity).
- `suggested` is **`null`** when no pharmacy serves the patient's state or no dose ladder is configured — the doctor still reviews the case, just without an auto-fill.
- `dose` is the default **start** rung (`ladder[0]`); `ladder` is the full titration menu; `alternatives` are other eligible pharmacies the physician may switch to.

**Errors:** `CASE_NOT_FOUND` (404 — missing, or not in the physician's states), `VALIDATION_ERROR` (400 — bad id), `UNAUTHORIZED` (401), `FORBIDDEN` (403).

**cURL:**
```bash
curl "http://localhost:8080/api/v1/cases/<case_id>/review" \
  -H "Authorization: Bearer <physician_access_token>"
```

---

## POST /api/v1/cases/:id/approve

Approves the case: builds the prescription from the suggested Rx, **e-signs it**,
and — in one transaction — creates the prescription row and marks the case
`approved`. Both land together or neither does.

**Auth:** `Authorization: Bearer <access_token>` with role `physician` (licensed in the case's state).

**Request body** (optional — an empty body is valid):
```json
{ "dose_step_index": 0 }
```

| Field | Required | Notes |
|---|---|---|
| `dose_step_index` | no | Index into the review's `ladder` to override the default **start** dose (e.g. a prior-GLP-1 patient starting on a higher rung). Omit to use the lowest rung. Out-of-range → `400`. |

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Case approved",
  "data": {
    "case": { "id": "uuid", "status": "approved", "decision": "approved",
      "reviewed_by": "physician-uuid", "reviewed_at": "2026-07-07T14:02:00Z" },
    "prescription": {
      "id": "uuid", "case_id": "uuid",
      "molecule": "semaglutide", "strength": "1.5mg-8mg/mL", "carrier": "pyridoxine_b6",
      "sig": "Weeks 1–4: inject 0.21 mg ...", "quantity": 1, "days_supply": 28,
      "pharmacy": "lifefile", "pharmacy_product_id": "202468305",
      "esign_signed_at": "2026-07-07T14:02:00Z",
      "esign_content_hash": "9f3c1a7b...e2"
    }
  }
}
```

The `esign_content_hash` is a SHA-256 over the signed clinical content — proof the
prescription hasn't been altered since the physician signed it.

**Errors:**

| Status | Code | When |
|---|---|---|
| 404 | `CASE_NOT_FOUND` | Case missing, or physician not licensed in its state |
| 409 | `CASE_ALREADY_DECIDED` | Case is no longer `awaiting_doctor_review` |
| 422 | `RED_FLAG_LOCKED` | Case has a red flag — approval is blocked |
| 422 | `NO_ELIGIBLE_PHARMACY` | No pharmacy serves the patient's state |
| 400 | `VALIDATION_ERROR` | Bad case id, or `dose_step_index` out of range |

**cURL:**
```bash
curl -X POST "http://localhost:8080/api/v1/cases/<case_id>/approve" \
  -H "Authorization: Bearer <physician_access_token>" \
  -H "Content-Type: application/json" -d '{}'
```

---

## POST /api/v1/cases/:id/reject

Rejects the case with a coded reason.

**Auth:** `Authorization: Bearer <access_token>` with role `physician` (licensed in the case's state).

**Request body:**
```json
{ "reason_code": "bmi_below_threshold", "reason_text": "BMI 26, no comorbidity", "note": "Advised lifestyle program." }
```

| Field | Required | Notes |
|---|---|---|
| `reason_code` | **yes** | A `reject_reason_code` value (see data model) |
| `reason_text` | no | Free-text detail |
| `note` | no | Physician note |

**Success (200):** `{ "data": { "case": { "status": "rejected", "decision": "rejected", ... } } }` (no `prescription`).

**Errors:** `VALIDATION_ERROR` (400 — missing `reason_code` / bad id), `CASE_NOT_FOUND` (404), `CASE_ALREADY_DECIDED` (409), `UNAUTHORIZED`/`FORBIDDEN`.

---

## POST /api/v1/cases/:id/request-info

Sends the case back for more information (status → `awaiting_info`).

**Auth:** `Authorization: Bearer <access_token>` with role `physician` (licensed in the case's state).

**Request body** (optional):
```json
{ "note": "Please confirm your current medications." }
```

**Success (200):** `{ "data": { "case": { "status": "awaiting_info", "decision": "request_info", ... } } }`.

**Errors:** `CASE_NOT_FOUND` (404), `CASE_ALREADY_DECIDED` (409), `VALIDATION_ERROR` (400), `UNAUTHORIZED`/`FORBIDDEN`.

---

## Decision rules

All three decision endpoints share these rules:

- **State authorization** — the physician must hold an active license in the case's
  `assigned_state`, or it's `404 CASE_NOT_FOUND` (same as a missing case — other
  states aren't enumerable).
- **One decision only** — the case must be `awaiting_doctor_review`. A second decision returns
  `409 CASE_ALREADY_DECIDED`.
- **Red flag locks approval only** — a red-flagged case can be **rejected** or sent
  to **request-info**, but **not approved** (`422 RED_FLAG_LOCKED`). Reject/request-info
  are how a physician clears a red-flagged case.
- On success the case is stamped with `reviewed_by` (physician id), `reviewed_at`,
  and `decision`.

---

## Enums & data model

| Field | Values |
|---|---|
| `flag_status` | `none` \| `red` \| `yellow` |
| `status` | `awaiting_doctor_review` \| `awaiting_info` \| `awaiting_patient_response` \| `approved` \| `rejected` \| `completed` |
| `type` | `new` \| `refill` |
| `product` | `sema_injectable` \| `tirz_injectable` (oral is a later phase) |
| `plan` | `monthly` \| `three_month` \| `six_month` \| `twelve_month` |
| `decision` | `approved` \| `rejected` \| `request_info` |
| `reject_reason_code` | `bmi_below_threshold` \| `absolute_contraindication_mtc_men2` \| `absolute_contraindication_hypersensitivity` \| `absolute_contraindication_pregnancy_breastfeeding` \| `absolute_contraindication_active_pancreatitis` \| `absolute_contraindication_type1_diabetes` \| `state_not_served` \| `glp1_dose_mismatch` \| `incomplete_intake` \| `other` |

**`flag_snapshot`** is the frozen output of the safety-flag engine at case
creation — `{ status, flags[] }`, where each flag has `level`, `code`, `summary`,
and (on reds) a pre-filled `reject_code`. It is never recomputed on read.
