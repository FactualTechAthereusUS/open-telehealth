# Admin API Contract


This doc covers the **admin bootstrap chain**: how the very first admin creates
itself (gated by a server-side secret, no pre-existing account needed), and how
that admin then provisions physician logins. It exists so the whole
admin → physician flow can be exercised end-to-end without a UI.

> **Testing note — no email step.** Admin creation marks the account
> `email_verified: true` and sends **no** email. Physicians are created the same
> way (`email_verified: true`, no email). Login never checks `email_verified`
> anyway (only `suspended`/`banned` block it), so you can create and immediately
> log in — no inbox needed. (Public patient self-signup still uses
> `email_verified: false` + a verification email.)

## Contents

- [Quick navigation](#quick-navigation)
- [`POST /api/v1/auth/admin/signup`](#post-apiv1authadminsignup) — bootstrap an admin via the secret key
- [`POST /api/v1/auth/login`](#post-apiv1authlogin) — admin login (get the bearer token)
- [`POST /api/v1/admin/physicians`](#post-apiv1adminphysicians) — admin creates a physician login
- [Full end-to-end test flow](#full-end-to-end-test-flow)

## Quick navigation

| Endpoint | Auth | Purpose |
|---|---|---|
| [`POST /api/v1/auth/admin/signup`](#post-apiv1authadminsignup) | **`X-Admin-Signup-Key` header** | Create an admin user; no token required |
| [`POST /api/v1/auth/login`](#post-apiv1authlogin) | none | Admin login; returns tokens |
| [`POST /api/v1/admin/physicians`](#post-apiv1adminphysicians) | **Bearer + admin** | Create a physician (user + profile + licenses), returns temp password |
| [`GET /api/v1/admin/physicians`](#post-apiv1adminphysicians) | **Bearer + admin** | List physicians — see [physicians contract](../physicians/PHYSICIANS_API_CONTRACT.md) |

The physician-side detail (temp-password first-login flow, list/get, data model)
lives in [`../physicians/PHYSICIANS_API_CONTRACT.md`](../physicians/PHYSICIANS_API_CONTRACT.md).
This doc only carries what's needed to drive the admin flow.

---

## POST /api/v1/auth/admin/signup

Creates an admin user (`role: admin`). This is the bootstrap endpoint — it needs
no existing account, so it is gated by a **server-side secret** instead. The
caller must present the secret in the **`X-Admin-Signup-Key` header**, which is
checked against the `ADMIN_SECRET_KEY` environment variable (see `.env`). If the
server has no secret configured, or it doesn't match, the request is rejected
`403` (the gate is checked before the body is even parsed).

This is a **bootstrap-only** gate, not a per-request API key — every other admin
route uses the Bearer JWT from login. Lock it down (IP-allowlist) or remove it
before real production.

The backing user is created **pre-verified** (`email_verified: true`,
`auth_provider: email`) and **no email is sent** — there's nothing to verify.

**Auth:** the `X-Admin-Signup-Key` header is the gate (no token).

**Header:**

| Header | Required | Value |
|---|---|---|
| `X-Admin-Signup-Key` | yes | Must equal the server's `ADMIN_SECRET_KEY` |

**Request body:**
```json
{
  "email": "admin@telehealth.com",
  "password": "Str0ng!AdminPass",
  "first_name": "Site",
  "last_name": "Admin"
}
```

| Field | Required | Rules |
|---|---|---|
| `email` | yes | Valid email; must not already belong to a user |
| `password` | yes | 8–20 chars (login-time complexity rules also apply on change) |
| `first_name` | no | ≤ 50 chars |
| `last_name` | no | ≤ 50 chars |

**Success (201):**
```json
{
  "success": true,
  "status_code": 201,
  "message": "Admin registration successful.",
  "data": {
    "user": {
      "id": "uuid",
      "email": "admin@telehealth.com",
      "role": "admin",
      "status": "active",
      "email_verified": true
    },
    "message": "Admin account created (pre-verified)"
  }
}
```

**Error — bad/absent secret key (403):**
```json
{
  "success": false,
  "status_code": 403,
  "message": "Invalid secret key",
  "error": { "code": "FORBIDDEN", "details": "The provided secret key is invalid" }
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

**Error — validation (400):** standard `VALIDATION_ERROR` envelope (e.g.
weak-length password, malformed email). A missing/wrong `X-Admin-Signup-Key`
header returns `403`, not `400` — the gate is checked before the body.


---

## POST /api/v1/auth/login

Standard login (full detail in [`../auth/AUTH_API_CONTRACT.md`](../auth/AUTH_API_CONTRACT.md)),
shown here because it's step 2 of the admin flow. Log in with the admin email +
password from signup. Use `data.tokens.access_token` as the `Authorization:
Bearer` token on every `/admin/*` route.

**Auth:** none (public).

**Request:**
```json
{ "email": "admin@telehealth.com", "password": "Str0ng!AdminPass" }
```

**Success (200):** returns `data.user` (with `role: admin`) and
`data.tokens.access_token` / `refresh_token` / `expires_in`.

**Errors:** `INVALID_CREDENTIALS` (401), `ACCOUNT_SUSPENDED` (403), `ACCOUNT_BANNED` (403).

**cURL:**
```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{ "email": "admin@telehealth.com", "password": "Str0ng!AdminPass" }'
```

---

## POST /api/v1/admin/physicians

The admin provisions a physician's login: creates the backing user (`role:
physician`, `email_verified: true`, `must_change_password: true`) with a
securely-generated **temporary password returned once**, plus the physician
profile and licenses. Full request/response schema, field rules, and the
physician's first-login flow are in the
[physicians contract](../physicians/PHYSICIANS_API_CONTRACT.md#post-apiv1adminphysicians).

**Auth:** `Authorization: Bearer <admin_access_token>` with role `admin`.

**Minimal cURL (for the test flow):**
```bash
curl -X POST http://localhost:8080/api/v1/admin/physicians \
  -H "Authorization: Bearer <admin_access_token>" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "dr.house@example.com",
    "first_name": "Gregory",
    "last_name": "House",
    "npi": "1234567890",
    "credentials": "MD",
    "licenses": [{ "state": "NY", "license_number": "NY-99887" }]
  }'
```
The response's `data.temporary_password` is what you hand the physician for their
first login. It is never retrievable again.

---

## Full end-to-end test flow

Drives admin bootstrap → physician provisioning → physician login. Assumes the
server is on `localhost:8080` and `ADMIN_SECRET_KEY` in `.env` is
`change-this-long-random-string`.

**1. Bootstrap the admin** (no token needed; secret in the header):
```bash
curl -s -X POST http://localhost:8080/api/v1/auth/admin/signup \
  -H "Content-Type: application/json" \
  -H "X-Admin-Signup-Key: change-this-long-random-string" \
  -d '{ "email": "admin@telehealth.com", "password": "Str0ng!AdminPass" }'
```

**2. Log in as admin, capture the access token** (no email verification needed):
```bash
ADMIN_TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{ "email": "admin@telehealth.com", "password": "Str0ng!AdminPass" }' \
  | jq -r '.data.tokens.access_token')
```

**3. Create a physician, capture the temp password:**
```bash
TEMP_PW=$(curl -s -X POST http://localhost:8080/api/v1/admin/physicians \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{ "email": "dr.house@example.com", "first_name": "Gregory",
        "last_name": "House", "npi": "1234567890", "credentials": "MD",
        "licenses": [{ "state": "NY", "license_number": "NY-99887" }] }' \
  | jq -r '.data.temporary_password')
echo "temp password: $TEMP_PW"
```

**4. Log in as the physician** (response has `must_change_password: true`):
```bash
curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d "{ \"email\": \"dr.house@example.com\", \"password\": \"$TEMP_PW\" }"
```

**5. (Optional) Physician changes password** — see the
[physicians contract](../physicians/PHYSICIANS_API_CONTRACT.md#post-apiv1userschange-password).

After step 4 you have a working physician token, which is what the case queue /
review endpoints require (`GET /api/v1/cases`, `GET /api/v1/cases/:id/review`).

> **Prod caution:** `ADMIN_SECRET_KEY` is the only thing standing between the
> public internet and admin creation. Use a long random value and rotate the
> seeded temp passwords. The bootstrap endpoint stays routable in all
> environments — the secret is the gate.
