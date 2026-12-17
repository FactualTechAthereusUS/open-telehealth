# Auth API Contract

All endpoints share the response envelope from [`api-standards.md`](../api-standards.md).

**Browser session model (cookie-only).** The web SPAs (patient + physician portals) authenticate via the **`bl_session` httpOnly cookie**, not localStorage tokens (XSS-safe). Login and intake set the cookie (the 24h access token); the browser sends it automatically with `credentials: "include"`. On load the SPA re-derives the current user via `GET /users/me` over the cookie; logout clears the cookie and revokes the refresh token. The `tokens` returned in login/refresh response bodies are for non-browser clients only.

## Quick navigation

| Endpoint | Auth | Purpose |
|---|---|---|
| `POST /api/v1/auth/signup` | none | Create a new email/password user, send verification email |
| `POST /api/v1/auth/login` | none | Email/password login — sets the `bl_session` cookie (also returns tokens) |
| `POST /api/v1/auth/google` | none | Sign in with a Google ID token (creates account on first login) |
| `POST /api/v1/auth/refresh` | none (refresh token in body) | Rotate refresh token, return new pair |
| `POST /api/v1/auth/logout` | Bearer or `bl_session` cookie | Revoke refresh token (if sent) + clear the `bl_session` cookie |
| `POST /api/v1/auth/patient/forgot-password` | none | Email a password-reset link if account exists (link points to the **patient** portal) |
| `POST /api/v1/auth/physician/forgot-password` | none | Same flow, but the emailed link points to the **physician** portal (`PHYSICIAN_PORTAL_URL`) |
| `POST /api/v1/auth/reset-password` | none (reset token in body) | Set new password, revoke all sessions |
| `POST /api/v1/auth/verify-email` | none (verification token in body) | Mark email as verified |
| `POST /api/v1/auth/resend-verification` | none | Resend verification email if unverified |
| `POST /api/v1/auth/admin/signup` | none (admin secret in body) | Create an admin user, gated by `ADMIN_SECRET_KEY` |
| `POST /api/v1/patient/change-password` | **patient session** | Change password (patient portal) |
| `POST /api/v1/physician/change-password` | **physician session** | Change password (physician portal) |

---

## POST /api/v1/auth/signup

Create an email/password account. A verification email is sent automatically.

**Request:**
```json
{
  "email": "user@example.com",
  "password": "Hunter2!",
  "first_name": "Ada",
  "last_name": "Lovelace"
}
```

| Field | Required | Rules |
|---|---|---|
| `email` | yes | Valid email |
| `password` | yes | 8–20 chars, must contain upper, lower, number, symbol |
| `first_name` | no | ≤ 50 chars |
| `last_name` | no | ≤ 50 chars |

**Success (201):**
```json
{
  "success": true,
  "status_code": 201,
  "message": "Registration successful. Please check your email to verify your account.",
  "data": {
    "user": {
      "id": "uuid",
      "email": "user@example.com",
      "role": "user",
      "email_verified": false,
      "first_name": "Ada",
      "last_name": "Lovelace"
    },
    "message": "Verification email sent"
  }
}
```

**Errors:** `EMAIL_ALREADY_EXISTS` (409), `WEAK_PASSWORD` (400), `VALIDATION_ERROR` (400).

---

## POST /api/v1/auth/login

**Request:**
```json
{ "email": "user@example.com", "password": "Hunter2!" }
```

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Login successful",
  "data": {
    "user": { /* full UserResponse */ },
    "tokens": {
      "access_token": "eyJ...",
      "refresh_token": "abc...",
      "expires_in": 86400
    }
  }
}
```

**Session cookie:** on success the server also sets the **`bl_session` httpOnly cookie** (the access token, 24h) so browser clients authenticate via the cookie and store no token in localStorage. See the cookie-only session model at the top.

**Errors:** `INVALID_CREDENTIALS` (401), `ACCOUNT_SUSPENDED` (403), `ACCOUNT_BANNED` (403).

---

## POST /api/v1/auth/google

Send the Google `id_token` (NOT `access_token`). On first login, an account is auto-created with the email Google returned. If an email/password account already exists with the same email, returns 409.

**Request:**
```json
{ "id_token": "eyJhbGciOiJSUzI1NiI..." }
```

**Success (200):** same shape as `/login`.

**Errors:** `INVALID_TOKEN` (401), `EMAIL_ALREADY_EXISTS` (409 — email belongs to a password account).

---

## POST /api/v1/auth/refresh

Rotates the refresh token. The old one is revoked; a new pair is returned.

**Request:**
```json
{ "refresh_token": "abc..." }
```

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Tokens refreshed",
  "data": {
    "tokens": {
      "access_token": "eyJ...",
      "refresh_token": "def...",
      "expires_in": 86400
    }
  }
}
```

**Errors:** `INVALID_TOKEN` (401), `TOKEN_EXPIRED` (401), `ACCOUNT_SUSPENDED` (403).

---

## POST /api/v1/auth/logout

Ends the session on the server. Auth: **Bearer token OR the `bl_session` cookie** — send the cookie with `credentials: "include"` so the server can clear it.

Two effects:
1. **Clears the `bl_session` httpOnly cookie** (`Set-Cookie` with a past expiry) — this is what ends a cookie-only session (intake / checkout auto-login).
2. **Revokes the refresh token** if one is sent in the body (password logins have one; cookie-only sessions don't).

`refresh_token` is **optional** — logout still works and clears the cookie with an empty/absent token. Idempotent: an unknown or already-revoked token does not fail the call.

**Request** (`refresh_token` optional):
```json
{ "refresh_token": "abc..." }
```

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Logged out successfully",
  "data": { "message": "Session ended" }
}
```

---

## POST /api/v1/auth/patient/forgot-password

Always returns 200 even if the email doesn't exist (prevents enumeration).

**Portal variants:** the patient portal calls this endpoint; the physician portal calls `POST /api/v1/auth/physician/forgot-password` instead. There is no un-prefixed `/auth/forgot-password` route. Request, response, rate limit, and errors are identical — the only difference is which portal the reset link in the email points to (`PATIENT_PORTAL_URL` vs `PHYSICIAN_PORTAL_URL`; the physician URL falls back to `PATIENT_PORTAL_URL` if unset).

**Request:**
```json
{ "email": "user@example.com" }
```

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "If an account with that email exists, a reset link has been sent."
}
```

**Rate limit:** 3 requests per hour per user. Returns `RATE_LIMITED` (429) above that.

---

## POST /api/v1/auth/reset-password

**Request:**
```json
{
  "token": "reset-token-from-email-link",
  "new_password": "NewPass1!"
}
```

**Success (200):** message-only, no data.

**Side effects:**
- Marks the reset token used.
- Invalidates every other outstanding reset token for this user.
- Revokes every active refresh token (kicks the user off all devices).

**Errors:** `INVALID_TOKEN` / `TOKEN_EXPIRED` (401), `WEAK_PASSWORD` (400).

---

## POST /api/v1/auth/verify-email

**Request:**
```json
{ "token": "verification-token-from-email-link" }
```

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Email verified successfully",
  "data": {
    "user": { "id": "uuid", "email": "user@example.com", "email_verified": true },
    "message": "Welcome!"
  }
}
```

No email is sent on verification — the portal welcome email fires after checkout, alongside the order confirmation (first paid invoice).

---

## POST /api/v1/auth/resend-verification

**Request:**
```json
{ "email": "user@example.com" }
```

**Success (200):** generic message (no enumeration).

**Errors:** `ALREADY_VERIFIED` (409), `RATE_LIMITED` (429).

---

## POST /api/v1/auth/admin/signup

Create an admin user (pre-verified, no email sent). Gated by a server-side secret
sent in the **`X-Admin-Signup-Key` header** (checked against the `ADMIN_SECRET_KEY`
env var). Mostly for bootstrapping the first admin — once you have one, switch to
admin-only invite flows. Full detail in [`../admin/ADMIN_API_CONTRACT.md`](../admin/ADMIN_API_CONTRACT.md).

**Header:** `X-Admin-Signup-Key: <value of ADMIN_SECRET_KEY>`

**Request:**
```json
{
  "email": "admin@example.com",
  "password": "Hunter2!",
  "first_name": "Admin",
  "last_name": "User"
}
```

**Errors:** `FORBIDDEN` (403, missing/wrong header secret), `EMAIL_ALREADY_EXISTS` (409), `WEAK_PASSWORD` (400).

---

## POST /api/v1/patient/change-password · POST /api/v1/physician/change-password

Role-scoped variants of the same handler — each portal calls its own prefix, and
the middleware reads ONLY that role's session cookie. (There is deliberately no
role-agnostic `/users/change-password`: its any-cookie fallback once let a stale
patient session cookie on the shared domain receive a physician's password change.)

**Request:**
```json
{
  "current_password": "Hunter2!",
  "new_password": "NewPass1!"
}
```

**Success (200):** message-only.

**Side effects:** revokes every other refresh token for this user.

**Errors:** `INCORRECT_PASSWORD` (400 — NOT 401, so the client never treats it as an expired session), `WEAK_PASSWORD` (400), `PASSWORD_CHANGE_NOT_ALLOWED` (400 — Google-auth users have no password to change).

---

## Token lifetimes

| Token | TTL | Storage |
|---|---|---|
| Access token (JWT) | 24 hours | **`bl_session` httpOnly cookie** (browser) — set at login/intake |
| Refresh token | 7 days | DB (sha256 hashed), revoked-on-rotate |
| Password reset token | 1 hour | DB (sha256 hashed), single use |
| Email verification token | 24 hours | DB (sha256 hashed), single use |

Configured in `internal/auth/jwt.go` and `internal/auth/service.go`.

---

## Known follow-ups (auth — not built yet)

Today the browser session is a **fixed 24h cookie, no silent refresh**: an active user is logged out 24h after login, and the refresh token created at login is never kept by the browser (it just expires unused in the DB).

1. **Dual-cookie silent refresh (recommended — longer, seamless sessions).** Put the refresh token in its **own httpOnly cookie**, path-scoped to `/auth/refresh`, rotated on every use. When `bl_session` (access) expires, the SPA calls `POST /auth/refresh` with **no body** → the refresh cookie rides along → the server validates + rotates it and sets a fresh `bl_session`. Fully cookie-based (no localStorage); sessions live up to the 7-day refresh life, renewed on use. Changes: login sets the second cookie; `/auth/refresh` reads the token from the cookie (not the body) and sets new cookies; logout clears both cookies.
2. **Role-based idle timeouts.** Physicians see many patients' PHI → prefer a **short** idle timeout (~15–30 min, per HIPAA auto-logoff norms). Patients → longer (hours). Set the token TTL per role.
3. **Absolute session cap ("hard login").** Force a full re-login every N days regardless of activity (track first-login time). Optional, extra safety.
