# Check-ins API Contract (v1)

The **90-day continuation check-in** — a rolling, per-patient mini re-intake that gates the next
box. A ticker opens a `pending` check-in ~6 days before it's due and emails the patient; the patient
fills it in the portal; a physician reviews it. This doc covers the **patient** read + submit and the
**physician** read (queue + history).

All responses use the standard `{ success, status_code, message, data }` / `{ …, error: { code,
details } }` envelope (see `API-STANDARDS.md`). Clients switch on `error.code`, never on `message`.

## Contents

| Endpoint | Auth | Purpose |
|---|---|---|
| [`GET /api/v1/patient/check-in`](#get-apiv1patientcheck-in) | **Bearer/cookie + patient** | The patient's current pending check-in + questions |
| [`POST /api/v1/patient/check-in`](#post-apiv1patientcheck-in) | **Bearer/cookie + patient** | Submit answers to the pending check-in |
| [`GET /api/v1/physician/check-ins`](#get-apiv1physiciancheck-ins) | **Bearer + physician** | Continuation queue (license-scoped card list) |
| [`GET /api/v1/physician/check-ins/:patientId`](#get-apiv1physiciancheck-inspatientid) | **Bearer + physician** | One patient's full check-in history (the modal) |

- [Lifecycle & rules](#lifecycle--rules) · [Question set (v1)](#question-set-v1) · [Shapes](#shapes) · [End-to-end test flow](#end-to-end-test-flow) · [Not yet wired](#not-yet-wired)

## Lifecycle & rules

- `pending` — ticker opened it; the patient can fill it. `GET` returns this.
- `submitted` — patient answered; awaiting the physician's continuation review.
- `reviewed` — physician signed the box off it. Set by the physician flow (not these endpoints).

- **One open check-in per patient** at a time (DB-enforced): at most one `pending`/`submitted` row.
- Questions are **code-defined + versioned** (`schema_version`, currently `1`).
- Answers are stored **self-describing** — each answer snapshots its question text + type, so the record stays readable after the schema changes.

## Question set (v1)

`yes_no` answers are `"yes"` / `"no"`. `show_if` rows only show (and are required) when that answer matches.

| key | question | type | show_if |
|---|---|---|---|
| `height_in` | Current height (inches) | number | — |
| `current_weight_lb` | Current weight (pounds) | number | — |
| `on_glp1` | Currently/recently on a GLP-1? | yes_no | — |
| `last_injection_date` | Date of last injection | date | `on_glp1 = yes` |
| `last_injection_units` | Units of last injection | number | `on_glp1 = yes` |
| `glp1_months` | Months on a GLP-1 | number | `on_glp1 = yes` |
| `health_changes` | New meds / surgery / health change? | yes_no | — |
| `health_changes_detail` | Details | text | `health_changes = yes` |
| `other_notes` | Anything else for the practitioner? | yes_no | — |
| `other_notes_detail` | Details | text | `other_notes = yes` |

---

## GET /api/v1/patient/check-in

Returns the patient's current fillable check-in plus the question set to render. `404` when nothing
is due (treat as "no check-in", like `/patient/prescription`).

**Auth:** `Authorization: Bearer <token>` or the `bl_session_patient` cookie, role `patient`.

**Request body:** none.

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "OK",
  "data": {
    "id": "a1b2c3d4-0000-0000-0000-000000000000",
    "cycle_index": 1,
    "schema_version": 1,
    "status": "pending",
    "due_at": "2026-10-19T00:00:00Z",
    "questions": [
      { "key": "height_in", "question": "Current height (inches)", "type": "number" },
      { "key": "current_weight_lb", "question": "Current weight (pounds)", "type": "number" },
      { "key": "on_glp1", "question": "Are you currently or recently on a GLP-1?", "type": "yes_no" },
      { "key": "last_injection_date", "question": "Date of your last injection", "type": "date", "show_if": { "key": "on_glp1", "equals": "yes" } },
      { "key": "last_injection_units", "question": "Units of your last injection", "type": "number", "show_if": { "key": "on_glp1", "equals": "yes" } },
      { "key": "glp1_months", "question": "How many months have you been on a GLP-1?", "type": "number", "show_if": { "key": "on_glp1", "equals": "yes" } },
      { "key": "health_changes", "question": "Any new medications, surgery, or health change since we last saw you?", "type": "yes_no" },
      { "key": "health_changes_detail", "question": "Please share the details", "type": "text", "show_if": { "key": "health_changes", "equals": "yes" } },
      { "key": "other_notes", "question": "Anything else you'd like your practitioner to know?", "type": "yes_no" },
      { "key": "other_notes_detail", "question": "Please share the details", "type": "text", "show_if": { "key": "other_notes", "equals": "yes" } }
    ]
  }
}
```

**Error — nothing due (404):**
```json
{
  "success": false,
  "status_code": 404,
  "message": "No check-in due",
  "error": { "code": "CHECK_IN_NOT_FOUND", "details": "check-in not found" }
}
```

**Error — no patient record (404):**
```json
{
  "success": false,
  "status_code": 404,
  "message": "Patient not found",
  "error": { "code": "USER_NOT_FOUND", "details": "patient not found" }
}
```

`401 UNAUTHORIZED` (no/invalid session) and `403 FORBIDDEN` (not a patient) come from the auth middleware.

**cURL:**
```bash
curl -s http://localhost:8080/api/v1/patient/check-in \
  -H "Authorization: Bearer $TOKEN"
```

---

## POST /api/v1/patient/check-in

Submits answers to the patient's `pending` check-in (no id in the path — it targets the open one).

**Auth:** `Authorization: Bearer <token>` or the `bl_session_patient` cookie, role `patient`.

**Request body:**
```json
{
  "answers": {
    "height_in": "66",
    "current_weight_lb": "188",
    "on_glp1": "yes",
    "last_injection_date": "2026-07-10",
    "last_injection_units": "20",
    "glp1_months": "6",
    "health_changes": "no",
    "other_notes": "no"
  }
}
```

| Field | Required | Rules |
|---|---|---|
| `answers` | yes | Object of `string → string`. Values are strings (`"66"`, not `66`); `yes_no` = `"yes"`/`"no"`. |
| each active question | yes | Present + non-blank. Active = unconditional, or its `show_if` answer matches. Inactive conditionals are ignored (not stored). |

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Check-in submitted",
  "data": {
    "id": "a1b2c3d4-0000-0000-0000-000000000000",
    "cycle_index": 1,
    "schema_version": 1,
    "status": "submitted",
    "due_at": "2026-10-19T00:00:00Z",
    "submitted_at": "2026-07-27T18:22:04Z",
    "answers": [
      { "key": "height_in", "question": "Current height (inches)", "type": "number", "answer": "66" },
      { "key": "current_weight_lb", "question": "Current weight (pounds)", "type": "number", "answer": "188" },
      { "key": "on_glp1", "question": "Are you currently or recently on a GLP-1?", "type": "yes_no", "answer": "yes" },
      { "key": "last_injection_date", "question": "Date of your last injection", "type": "date", "answer": "2026-07-10" },
      { "key": "last_injection_units", "question": "Units of your last injection", "type": "number", "answer": "20" },
      { "key": "glp1_months", "question": "How many months have you been on a GLP-1?", "type": "number", "answer": "6" },
      { "key": "health_changes", "question": "Any new medications, surgery, or health change since we last saw you?", "type": "yes_no", "answer": "no" },
      { "key": "other_notes", "question": "Anything else you'd like your practitioner to know?", "type": "yes_no", "answer": "no" }
    ]
  }
}
```

**Error — bad body or an active question blank (400):**
```json
{
  "success": false,
  "status_code": 400,
  "message": "Please answer all questions",
  "error": { "code": "VALIDATION_ERROR", "details": "validation failed" }
}
```

**Error — nothing to submit (404):**
```json
{
  "success": false,
  "status_code": 404,
  "message": "No check-in due",
  "error": { "code": "CHECK_IN_NOT_FOUND", "details": "check-in not found" }
}
```

**cURL:**
```bash
curl -s -X POST http://localhost:8080/api/v1/patient/check-in \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"answers":{"height_in":"66","current_weight_lb":"188","on_glp1":"no","health_changes":"no","other_notes":"no"}}'
```

---

## GET /api/v1/physician/check-ins

The physician's continuation queue: **submitted, not-yet-reviewed** check-ins for patients in the
**states the physician is licensed in** (a CA physician never sees a NY patient — PHI). Each item is
the card's basic info; the full Q&A comes from the history endpoint. Empty array if no active
licenses or nothing is queued.

**Auth:** `Authorization: Bearer <token>`, role `physician`.

**Request body:** none.

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "OK",
  "data": [
    {
      "check_in_id": "a1b2c3d4-0000-0000-0000-000000000000",
      "patient_id": "96466cfd-dec2-446d-9a31-52bca8f8d221",
      "patient_name": "Sarah Miller",
      "state": "CA",
      "product": "semaglutide",
      "dose_strength": "0.5mg",
      "box_sequence": 3,
      "cycle_index": 1,
      "submitted_at": "2026-07-27T18:22:04Z",
      "baseline_weight_lb": 190,
      "current_weight_lb": 178,
      "weight_change_lb": -12
    }
  ]
}
```

- `product` / `dose_strength` / `box_sequence` / weight fields are **omitted** when unknown (no subscription, prescription, case, or weight answer yet).
- `weight_change_lb` = `current_weight_lb` − `baseline_weight_lb` (negative = loss).

`401 UNAUTHORIZED` / `403 FORBIDDEN` (wrong role) come from the auth middleware.

**cURL:**
```bash
curl -s http://localhost:8080/api/v1/physician/check-ins \
  -H "Authorization: Bearer $TOKEN"
```

---

## GET /api/v1/physician/check-ins/:patientId

That patient's **full check-in history, newest first** — feeds the scrollable modal. Each entry is a
`CheckInResponse` with its `answers` (no `questions`). Scope-gated: the physician must be licensed in
the patient's state.

**Auth:** `Authorization: Bearer <token>`, role `physician`.

**Request body:** none.

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "OK",
  "data": [
    {
      "id": "a1b2c3d4-0000-0000-0000-000000000000",
      "cycle_index": 2,
      "schema_version": 1,
      "status": "submitted",
      "due_at": "2026-10-19T00:00:00Z",
      "submitted_at": "2026-07-27T18:22:04Z",
      "answers": [
        { "key": "current_weight_lb", "question": "Current weight (pounds)", "type": "number", "answer": "178" },
        { "key": "on_glp1", "question": "Are you currently or recently on a GLP-1?", "type": "yes_no", "answer": "yes" },
        { "key": "health_changes", "question": "Any new medications, surgery, or health change since we last saw you?", "type": "yes_no", "answer": "no" }
      ]
    },
    {
      "id": "b2c3d4e5-0000-0000-0000-000000000000",
      "cycle_index": 1,
      "schema_version": 1,
      "status": "reviewed",
      "due_at": "2026-07-21T00:00:00Z",
      "submitted_at": "2026-04-22T10:05:00Z",
      "answers": [
        { "key": "current_weight_lb", "question": "Current weight (pounds)", "type": "number", "answer": "185" }
      ]
    }
  ]
}
```

**Error — patient outside the physician's licensed states (403):**
```json
{
  "success": false,
  "status_code": 403,
  "message": "Not permitted",
  "error": { "code": "FORBIDDEN", "details": "forbidden" }
}
```

**Error — no such patient (404):**
```json
{
  "success": false,
  "status_code": 404,
  "message": "Patient not found",
  "error": { "code": "USER_NOT_FOUND", "details": "patient not found" }
}
```

**Error — `:patientId` is not a UUID (400):**
```json
{
  "success": false,
  "status_code": 400,
  "message": "Invalid patient id",
  "error": { "code": "VALIDATION_ERROR", "details": "invalid UUID length: 3" }
}
```

**cURL:**
```bash
curl -s http://localhost:8080/api/v1/physician/check-ins/96466cfd-dec2-446d-9a31-52bca8f8d221 \
  -H "Authorization: Bearer $TOKEN"
```

---

## Shapes
```json
// Question
{
  "key": "last_injection_date",
  "question": "Date of your last injection",
  "type": "number|yes_no|date|text",
  "show_if": { "key": "on_glp1", "equals": "yes" }
}
```
```json
// Answer (self-describing)
{
  "key": "current_weight_lb",
  "question": "Current weight (pounds)",
  "type": "number",
  "answer": "188"
}
```
```json
// CheckInResponse
{
  "id": "uuid",
  "cycle_index": 1,
  "schema_version": 1,
  "status": "pending|submitted|reviewed",
  "due_at": "2026-10-19T00:00:00Z",
  "submitted_at": "2026-07-27T18:22:04Z",
  "questions": [Question],
  "answers": [Answer]
}
```
`PhysicianCheckInItemResponse` → the item shape under [`GET /physician/check-ins`](#get-apiv1physiciancheck-ins).

## End-to-end test flow

The ticker isn't wired yet, so seed a `pending` row by hand, then exercise the whole loop. Assumes
`localhost:8080` and a patient id `PID`.

**1. Seed a pending check-in (SQL):**
```sql
INSERT INTO check_ins (patient_id, cycle_index, schema_version, due_at)
VALUES ('96466cfd-dec2-446d-9a31-52bca8f8d221', 1, 1, now() + interval '6 days');
```

**2. Patient reads it** (`$TOKEN` = patient bearer, or send the `bl_session_patient` cookie):
```bash
curl -s http://localhost:8080/api/v1/patient/check-in -H "Authorization: Bearer $TOKEN"
```

**3. Patient submits:**
```bash
curl -s -X POST http://localhost:8080/api/v1/patient/check-in \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"answers":{"height_in":"66","current_weight_lb":"178","on_glp1":"no","health_changes":"no","other_notes":"no"}}'
```

**4. Physician sees it in the queue** (`$DOC` = physician bearer, licensed in the patient's state):
```bash
curl -s http://localhost:8080/api/v1/physician/check-ins -H "Authorization: Bearer $DOC"
```

**5. Physician opens the history (modal):**
```bash
curl -s http://localhost:8080/api/v1/physician/check-ins/96466cfd-dec2-446d-9a31-52bca8f8d221 \
  -H "Authorization: Bearer $DOC"
```

## Not yet wired
- The ticker that opens the `pending` row + sends the day-84 email.
- Case spawned on submit (`case_id` stays null for now).
- Approve / `submitted → reviewed`.
