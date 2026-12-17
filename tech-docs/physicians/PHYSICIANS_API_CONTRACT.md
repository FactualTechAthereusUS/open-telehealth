# Physicians API Contract

All endpoints share the response envelope from [`api-standards.md`](../api-standards.md).

Physicians are created by an admin, who receives a one-time temporary password to
hand to the physician. On first login the physician's user record carries
`must_change_password: true` (surfaced in the login response), and the frontend
should force a password change. Changing (or resetting) the password clears the
flag.

## Contents

- [Quick navigation](#quick-navigation)
- **Auth (physician integration)**
  - [`POST /api/v1/admin/physicians`](#post-apiv1adminphysicians) — admin creates a physician, returns a one-time temp password
  - [`POST /api/v1/auth/login`](#post-apiv1authlogin) — physician login
  - [`POST /api/v1/users/change-password`](#post-apiv1userschange-password) — first-login password change
- **Physician profile**
  - [`GET /api/v1/admin/physicians`](#get-apiv1adminphysicians) — list physicians (admin)
  - [`GET /api/v1/admin/physicians/:id`](#get-apiv1adminphysiciansid) — get one physician (admin)
  - [`GET /api/v1/physicians/me`](#get-apiv1physiciansme) — calling physician's profile
- **Reference**
  - [Temporary password & first-login flow](#temporary-password--first-login-flow)
  - [Data model notes](#data-model-notes)

## Quick navigation

| Endpoint | Auth | Purpose |
|---|---|---|
| [`POST /api/v1/admin/physicians`](#post-apiv1adminphysicians) | **Bearer + admin** | Create a physician (user + profile + licenses), return temp password |
| [`POST /api/v1/auth/login`](#post-apiv1authlogin) | none | Physician login (email + password); returns tokens + `must_change_password` |
| [`POST /api/v1/users/change-password`](#post-apiv1userschange-password) | **Bearer** | Change password; clears `must_change_password`, revokes other sessions |
| [`GET /api/v1/admin/physicians`](#get-apiv1adminphysicians) | **Bearer + admin** | List physicians (paginated) |
| [`GET /api/v1/admin/physicians/:id`](#get-apiv1adminphysiciansid) | **Bearer + admin** | Get one physician by physician id |
| [`GET /api/v1/physicians/me`](#get-apiv1physiciansme) | **Bearer + physician** | Get the calling physician's own profile |

---

## POST /api/v1/admin/physicians

Creates the backing user (role `physician`, `email_verified: true`,
`must_change_password: true`, `auth_provider: email`) with a securely generated
temporary password, then the physician profile and any licenses. The plaintext
temporary password is returned ONCE in the response and is never retrievable
again.

**Auth:** `Authorization: Bearer <access_token>` with role `admin`.

**Request:**
```json
{
  "email": "dr.house@example.com",
  "first_name": "Gregory",
  "last_name": "House",
  "npi": "1234567890",
  "dea": "BH1234567",
  "dea_exp": "2027-01-01T00:00:00Z",
  "credentials": "MD",
  "licenses": [
    { "state": "NY", "license_number": "NY-99887", "expires_at": "2027-06-30T00:00:00Z" },
    { "state": "CA", "license_number": "CA-11223", "expires_at": "2026-12-31T00:00:00Z" }
  ]
}
```

| Field | Required | Rules |
|---|---|---|
| `email` | yes | Valid email; must not already belong to a user |
| `first_name` | no | ≤ 50 chars |
| `last_name` | no | ≤ 50 chars |
| `npi` | yes | ≤ 20 chars; unique across physicians |
| `dea` | no | ≤ 20 chars |
| `dea_exp` | no | RFC3339 timestamp (date portion used) |
| `credentials` | no | ≤ 100 chars |
| `licenses` | no | Array; each item validated (see below) |
| `licenses[].state` | yes (per item) | Exactly 2 chars |
| `licenses[].license_number` | no | ≤ 50 chars |
| `licenses[].expires_at` | no | RFC3339 timestamp (date portion used) |

**Success (201):**
```json
{
  "success": true,
  "status_code": 201,
  "message": "Physician created",
  "data": {
    "physician": {
      "id": "uuid",
      "user_id": "uuid",
      "npi": "1234567890",
      "dea": "BH1234567",
      "dea_exp": "2027-01-01T00:00:00Z",
      "credentials": "MD",
      "status": "active",
      "created_at": "2026-07-03T12:00:00Z",
      "updated_at": "2026-07-03T12:00:00Z",
      "licenses": [
        {
          "id": "uuid",
          "physician_id": "uuid",
          "state": "NY",
          "license_number": "NY-99887",
          "expires_at": "2027-06-30T00:00:00Z",
          "status": "active",
          "created_at": "2026-07-03T12:00:00Z",
          "updated_at": "2026-07-03T12:00:00Z"
        }
      ]
    },
    "temporary_password": "aB3!kD9m@Qr2Xz7t"
  }
}
```

**Error — validation (400):**
```json
{
  "success": false,
  "status_code": 400,
  "message": "Invalid request body",
  "error": {
    "code": "VALIDATION_ERROR",
    "details": "Key: 'CreatePhysicianRequest.NPI' Error:Field validation for 'NPI' failed on the 'required' tag"
  }
}
```

**Error — email already exists (409):**
```json
{
  "success": false,
  "status_code": 409,
  "message": "Email already registered",
  "error": { "code": "EMAIL_ALREADY_EXISTS", "details": "email already exists" }
}
```

**Error — missing token (401):**
```json
{
  "success": false,
  "status_code": 401,
  "message": "Authorization header is required",
  "error": { "code": "UNAUTHORIZED", "details": "Missing Authorization header" }
}
```

**Error — not an admin (403):**
```json
{
  "success": false,
  "status_code": 403,
  "message": "Access denied",
  "error": { "code": "FORBIDDEN", "details": "You do not have permission to access this resource" }
}
```

**cURL:**
```bash
curl -X POST http://localhost:8080/api/v1/admin/physicians \
  -H "Authorization: Bearer <admin_access_token>" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "dr.house@example.com",
    "first_name": "Gregory",
    "last_name": "House",
    "npi": "1234567890",
    "dea": "BH1234567",
    "credentials": "MD",
    "licenses": [{ "state": "NY", "license_number": "NY-99887" }]
  }'
```

---

## POST /api/v1/auth/login

The standard auth login endpoint (full details in
[`../auth/AUTH_API_CONTRACT.md`](../auth/AUTH_API_CONTRACT.md)), documented here
for physician integration. A physician logs in with the email the admin set and
the one-time temporary password. The response's `data.user.must_change_password`
tells the frontend whether to force a password change before proceeding.

**Auth:** none (public).

**Request:**
```json
{ "email": "dr.house@example.com", "password": "aB3!kD9m@Qr2Xz7t" }
```

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Login successful",
  "data": {
    "user": {
      "id": "uuid",
      "email": "dr.house@example.com",
      "role": "physician",
      "status": "active",
      "email_verified": true,
      "must_change_password": true,
      "auth_provider": "email",
      "first_name": "Gregory",
      "last_name": "House",
      "created_at": "2026-07-03T12:00:00Z",
      "updated_at": "2026-07-03T12:00:00Z"
    },
    "tokens": {
      "access_token": "eyJ...",
      "refresh_token": "abc...",
      "expires_in": 86400
    }
  }
}
```

Use `data.tokens.access_token` as the `Authorization: Bearer` token on every
physician/admin route. When `must_change_password` is `true`, route the physician
to a change-password screen before the queue. Rotate the session with
`POST /api/v1/auth/refresh` and end it with `POST /api/v1/auth/logout` (see the
auth contract).

**Errors:** `INVALID_CREDENTIALS` (401), `ACCOUNT_SUSPENDED` (403), `ACCOUNT_BANNED` (403).

**cURL:**
```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{ "email": "dr.house@example.com", "password": "<temp_password>" }'
```

---

## POST /api/v1/users/change-password

Changes the physician's password. On success `must_change_password` is cleared
and every other refresh token for this user is revoked (all other sessions are
logged out). This is the second step of the first-login flow.

**Auth:** `Authorization: Bearer <access_token>`.

**Request:**
```json
{
  "current_password": "aB3!kD9m@Qr2Xz7t",
  "new_password": "NewStr0ng!Pass"
}
```

| Field | Required | Rules |
|---|---|---|
| `current_password` | yes | Must match the current password (the temp password on first login) |
| `new_password` | yes | 8–20 chars; must contain upper, lower, number, and special |

**Success (200):** message-only envelope.

**Errors:** `INCORRECT_PASSWORD` (401), `WEAK_PASSWORD` (400), `UNAUTHORIZED` (401).

**cURL:**
```bash
curl -X POST http://localhost:8080/api/v1/users/change-password \
  -H "Authorization: Bearer <physician_access_token>" \
  -H "Content-Type: application/json" \
  -d '{ "current_password": "<temp_password>", "new_password": "NewStr0ng!Pass" }'
```

---

## GET /api/v1/admin/physicians

Lists physicians, newest first, each with its licenses.

**Auth:** `Authorization: Bearer <access_token>` with role `admin`.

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
  "message": "Physicians retrieved",
  "data": [
    {
      "id": "uuid",
      "user_id": "uuid",
      "npi": "1234567890",
      "dea": "BH1234567",
      "credentials": "MD",
      "status": "active",
      "created_at": "2026-07-03T12:00:00Z",
      "updated_at": "2026-07-03T12:00:00Z",
      "licenses": []
    }
  ]
}
```

**Errors:** `UNAUTHORIZED` (401), `FORBIDDEN` (403).

**cURL:**
```bash
curl "http://localhost:8080/api/v1/admin/physicians?limit=25&offset=0" \
  -H "Authorization: Bearer <admin_access_token>"
```

---

## GET /api/v1/admin/physicians/:id

Fetch a single physician by its physician id (NOT the user id), with licenses.

**Auth:** `Authorization: Bearer <access_token>` with role `admin`.

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Physician retrieved",
  "data": { /* PhysicianResponse with licenses */ }
}
```

**Error — bad id (400):**
```json
{
  "success": false,
  "status_code": 400,
  "message": "Invalid physician id",
  "error": { "code": "VALIDATION_ERROR", "details": "invalid UUID length: 3" }
}
```

**Error — not found (404):**
```json
{
  "success": false,
  "status_code": 404,
  "message": "Physician not found",
  "error": { "code": "PHYSICIAN_NOT_FOUND", "details": "physician not found" }
}
```

**Errors:** `UNAUTHORIZED` (401), `FORBIDDEN` (403).

**cURL:**
```bash
curl "http://localhost:8080/api/v1/admin/physicians/<physician_id>" \
  -H "Authorization: Bearer <admin_access_token>"
```

---

## GET /api/v1/physicians/me

Returns the physician profile (with licenses) belonging to the authenticated
physician. The physician is resolved from the access token's user id.

**Auth:** `Authorization: Bearer <access_token>` with role `physician`.

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Physician retrieved",
  "data": { /* PhysicianResponse with licenses */ }
}
```

**Error — no physician profile for this user (404):**
```json
{
  "success": false,
  "status_code": 404,
  "message": "Physician not found",
  "error": { "code": "PHYSICIAN_NOT_FOUND", "details": "physician not found" }
}
```

**Errors:** `UNAUTHORIZED` (401), `FORBIDDEN` (403 — token belongs to a non-physician).

**cURL:**
```bash
curl "http://localhost:8080/api/v1/physicians/me" \
  -H "Authorization: Bearer <physician_access_token>"
```

---

## Temporary password & first-login flow

1. Admin calls `POST /api/v1/admin/physicians`. The server generates a random
   16-char password satisfying the auth complexity rules (upper, lower, number,
   special) and returns it once as `data.temporary_password`.
2. The backing user is created with `must_change_password: true`.
3. The physician logs in via `POST /api/v1/auth/login` with the temporary
   password. The login response's `data.user.must_change_password` is `true` —
   the frontend should force a password change.
4. The physician calls `POST /api/v1/users/change-password` (or the reset flow).
   On success the flag is cleared (`must_change_password: false`) and all other
   sessions are revoked.

## Data model notes

| Field | Type | Notes |
|---|---|---|
| `physician.status` | enum | `active` \| `inactive` (default `active`) |
| `license.status` | enum | `active` \| `inactive` \| `expired` (default `active`) |
| `npi` | string | Unique across physicians |
| `(physician_id, state)` | — | A physician has at most one license per state |

Deleting a user cascades to its physician profile; deleting a physician cascades
to its licenses.

The physician's `first_name` / `last_name` are **stored on the `physicians` row**
(persisted from the backing user at creation, backfilled by migration 016), so a
physician's core metadata — name, NPI, DEA, credentials — reads from one row.
`email` still lives only on `users` and is attached on read. `users` remains the
identity source of truth; the create path writes the name to both.

## Future scope (NOT yet built — note only)

Planned: let physicians **self-serve their own metadata** from the physician
portal, instead of everything being admin-entered. The intended model is a
**hybrid** — admin still gates *who becomes a physician*, physicians maintain
their *own data*:

- `PATCH /api/v1/physicians/me` — physician updates own editable profile
  (name, phone, credentials, DEA + expiry). **NPI stays admin-only** (unique
  clinical identity — not self-editable). ⚠️ **Name lives in two rows now**
  (`physicians.first_name/last_name` since migration 016, and `users`) — a name
  edit MUST dual-write both, or pick one as the write-target, else they drift.
- `POST /api/v1/physicians/me/licenses` — physician adds a state license. Enters
  as **`pending`/unverified**, NOT trusted for case routing until verified.
- `PATCH /api/v1/physicians/me/licenses/:id` — update a license (number, expiry,
  or retire it).
- Admin verification (e.g. `POST /api/v1/admin/physicians/:id/licenses/:lid/verify`,
  or an NPI-registry check) flips a self-added license to trusted before the
  queue routes cases on that state.

Rationale: licenses renew/expire constantly, so self-service removes admin
round-trips — but because the queue routes cases by licensed state, new licenses
must be verified before they count, or a doctor could self-add a state they
aren't licensed in. See [[physician-self-service-metadata]] (memory).
