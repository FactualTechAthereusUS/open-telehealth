# API Standards

Every endpoint in this codebase follows the same response shape. Stick to it for new endpoints — frontend agents rely on it being uniform.

## Request format

```
POST /api/v1/<domain>/<action>
Content-Type: application/json
Authorization: Bearer <access_token>     # only for protected routes
X-Device-Info: <optional device string>   # passed to refresh tokens table

{ "field": "value" }
```

Headers in use:

| Header | When |
|---|---|
| `Authorization: Bearer <token>` | All protected routes |
| `X-API-Key: <key>` | Internal endpoints behind `ApiKeyMiddleware` |
| `X-Device-Info` | Optional. Login/refresh stores it on the refresh token row for session listing |

## Success response

```json
{
  "success": true,
  "status_code": 200,
  "message": "Human readable message",
  "data": { ... }
}
```

- `success`: always `true` on success
- `status_code`: HTTP status, mirrored in the body for clients that don't expose it
- `message`: short user-facing string (safe to surface in UI)
- `data`: endpoint-specific payload, omitted when there's nothing to return

## Error response

```json
{
  "success": false,
  "status_code": 400,
  "message": "Human readable message",
  "error": {
    "code": "VALIDATION_ERROR",
    "details": "first_name must not exceed 50 characters"
  }
}
```

- `error.code` is from the `dto.ErrCode*` constants in `internal/dto/response.go`. Frontend switches on this string, NOT on `message`.
- `error.details` is the underlying technical reason (safe to log, sometimes safe to surface).

## HTTP status code guide

| Range | Used for |
|---|---|
| 200 | Successful read or update |
| 201 | Successful create |
| 400 | Validation failure (bad input) |
| 401 | Missing or invalid auth |
| 403 | Authenticated but not allowed (wrong role, suspended, etc.) |
| 404 | Resource not found |
| 409 | Conflict (email already exists, already verified) |
| 429 | Rate limited |
| 500 | Internal error / unhandled panic |

## Error codes (current set)

See `internal/dto/response.go` for the authoritative list. Add new codes there, never invent strings ad-hoc in handlers.

Common ones:

| Code | Meaning |
|---|---|
| `VALIDATION_ERROR` | Request body failed schema validation |
| `INVALID_CREDENTIALS` | Login email/password mismatch |
| `INVALID_TOKEN` / `TOKEN_EXPIRED` | Bad or expired access/refresh/reset token |
| `EMAIL_ALREADY_EXISTS` | Signup with an email that's taken |
| `EMAIL_NOT_VERIFIED` | Action requires verified email |
| `WEAK_PASSWORD` | Password fails complexity rules (see `internal/auth/jwt.go` `ValidatePassword`) |
| `UNAUTHORIZED` / `FORBIDDEN` | Missing token / wrong role |
| `ACCOUNT_SUSPENDED` / `ACCOUNT_BANNED` | Account state blocks login |
| `RATE_LIMITED` | Too many of this action recently |
| `INTERNAL_ERROR` | Unhandled — investigate the panic log |

## Documenting a new endpoint

When you add an endpoint, add it to the matching `tech-docs/<domain>/<DOMAIN>_API_CONTRACT.md` with:

1. Method + path
2. Auth required? (none / Bearer / Bearer + role)
3. Request body schema (with binding rules)
4. Success response (full payload example)
5. Error responses (full payload example for each `error.code` it can produce)
6. cURL example

Frontend agents read these contracts. If a contract is wrong, the frontend will be wrong — keep them honest.
