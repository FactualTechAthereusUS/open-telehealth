# User API Contract

All endpoints share the response envelope from [`api-standards.md`](../api-standards.md). Every endpoint requires `Authorization: Bearer <access_token>`.

## Quick navigation

| Endpoint | Purpose |
|---|---|
| `GET /api/v1/users/me` | Get current user profile |
| `PUT /api/v1/users/me` | Update current user profile (partial) |

---

## GET /api/v1/users/me

**Headers:**
```
Authorization: Bearer <access_token>
```

**Success (200):**
```json
{
  "success": true,
  "status_code": 200,
  "message": "Profile retrieved",
  "data": {
    "id": "uuid",
    "email": "user@example.com",
    "role": "user",
    "status": "active",
    "email_verified": true,
    "auth_provider": "email",
    "first_name": "Ada",
    "last_name": "Lovelace",
    "phone": "+1-555-0100",
    "country": "GB",
    "date_of_birth": "1815-12-10T00:00:00Z",
    "avatar_url": "https://example.com/avatar.png",
    "created_at": "2024-01-01T00:00:00Z",
    "updated_at": "2024-01-15T00:00:00Z"
  }
}
```

Optional fields (`first_name`, `last_name`, `phone`, `country`, `date_of_birth`, `avatar_url`) are omitted when null.

**Errors:** `UNAUTHORIZED` (401), `USER_NOT_FOUND` (404 — token references a deleted user).

---

## PUT /api/v1/users/me

Partial update — send only the fields you want to change. Omitted (or `null`) fields are left untouched.

**Headers:**
```
Authorization: Bearer <access_token>
Content-Type: application/json
```

**Request:**
```json
{
  "first_name": "Ada",
  "last_name": "Lovelace",
  "phone": "+1-555-0100",
  "country": "GB",
  "date_of_birth": "1815-12-10T00:00:00Z",
  "avatar_url": "https://example.com/avatar.png"
}
```

| Field | Rules |
|---|---|
| `first_name` | optional, ≤ 50 chars |
| `last_name` | optional, ≤ 50 chars |
| `phone` | optional, ≤ 20 chars |
| `country` | optional, ≤ 100 chars |
| `date_of_birth` | optional, ISO 8601 |
| `avatar_url` | optional, must be valid URL, ≤ 500 chars |

**Success (200):** same payload as `GET /me` with the updated values.

**Errors:** `VALIDATION_ERROR` (400), `UNAUTHORIZED` (401), `USER_NOT_FOUND` (404).

---

## Notes on email + password

- **Email** is immutable in the starter. Allowing email changes requires re-verification flow — add it as a feature when you need it.
- **Password** is changed via `POST /api/v1/users/change-password` (documented in the auth contract), not this endpoint.
- **Role + status** can only be changed by admins or internal jobs (no user-facing endpoint).
