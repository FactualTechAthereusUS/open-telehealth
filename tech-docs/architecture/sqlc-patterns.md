# sqlc patterns

The starter uses sqlc in **pgx/v5 native mode** (`sql_package: "pgx/v5"` in `sqlc.yaml`). That means the generated code uses `*pgxpool.Pool` and `pgx`-native types, not `database/sql`.

## How sqlc maps Postgres types to Go

| Postgres type | NOT NULL → | NULL → |
|---|---|---|
| `VARCHAR(n)`, `TEXT` | `string` | `*string` |
| `BOOLEAN` | `bool` | `*bool` |
| `INTEGER`, `INT4` | `int32` | `*int32` |
| `BIGINT`, `INT8` | `int64` | `*int64` |
| `TIMESTAMPTZ` | `time.Time` (via override) | `pgtype.Timestamptz` (override blocks pointer-emission) |
| `DATE` | `pgtype.Date` | `pgtype.Date` (Valid field gates null) |
| `UUID` | `uuid.UUID` | `*uuid.UUID` |
| `DECIMAL(p,s)`, `NUMERIC` | `string` | `*string` |
| `BYTEA` | `[]byte` | `[]byte` |

The pointer-for-null behavior comes from `emit_pointers_for_null_types: true`. The `uuid.UUID` and `time.Time` mappings come from the type overrides at the bottom of `sqlc.yaml`.

> **Gotcha**: when there's a type override, sqlc keeps the override's exact type for nullable columns too. So `nullable TIMESTAMPTZ` → `pgtype.Timestamptz` (not `*time.Time`), because `pgtype.Timestamptz` already has a `Valid` field for null. Use `mapper.PgTimestamptzToTimePtr` in the mapper to bridge to `*time.Time` in domain types.

## Mapper helpers (when you need them)

In `internal/mapper/mapper.go`:

| When you have | Call | Get |
|---|---|---|
| `*time.Time` (going INTO a query for a DATE column) | `mapper.TimePtrToPgDate(t)` | `pgtype.Date` |
| `pgtype.Date` (coming OUT of a row) | `mapper.PgDateToTimePtr(d)` | `*time.Time` |
| `*time.Time` (for a TIMESTAMPTZ NULL column) | `mapper.TimePtrToPgTimestamptz(t)` | `pgtype.Timestamptz` |
| `*string` (for a VARCHAR NULL column) | `mapper.StringPtrToPgText(s)` | `pgtype.Text` |
| DECIMAL string from a row | `mapper.DecimalStringToFloat(s)` | `float64` |
| `float64` going INTO a DECIMAL column | `mapper.FloatToDecimalString(f)` | `string` |
| `*uuid.UUID` for a UUID NULL column | `mapper.UUIDPtrToPgUUID(u)` | `pgtype.UUID` |

You usually don't need the pgtype helpers because `emit_pointers_for_null_types` makes most things plain `*T`. The pgtype helpers only come up for `DATE` and a few others where pgx doesn't have a built-in pointer mapping.

## Naming gotchas

sqlc transforms snake_case column names to PascalCase, but it does NOT special-case acronyms. Watch out for:

| Column | sqlc field |
|---|---|
| `ip_address` | `IpAddress` (NOT `IPAddress`) |
| `avatar_url` | `AvatarUrl` (NOT `AvatarURL`) |
| `id_token` | `IdToken` (NOT `IDToken`) |

In your domain types, use the Go-idiomatic names (`IPAddress`, `AvatarURL`) — the mapper bridges the gap.

## Common query patterns

### Single row that may not exist

```sql
-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1 AND deleted_at IS NULL;
```

In the repository:

```go
u, err := r.q.GetUserByEmail(ctx, email)
if err != nil {
    if errors.Is(err, pgx.ErrNoRows) {
        return nil, domain.ErrUserNotFound
    }
    return nil, err
}
```

Always map `pgx.ErrNoRows` to a domain error. Don't leak it past the repository.

### List with pagination

```sql
-- name: ListPostsByUser :many
SELECT * FROM posts
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;
```

`emit_empty_slices: true` (in `sqlc.yaml`) ensures sqlc returns `[]` instead of `nil` when there are no rows — safer for JSON encoding.

### Partial update (COALESCE pattern)

```sql
-- name: UpdateUser :one
UPDATE users SET
    first_name = COALESCE($2, first_name),
    last_name  = COALESCE($3, last_name),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;
```

This way you can pass `nil` for fields the caller isn't changing.

### Soft delete

Use `deleted_at TIMESTAMPTZ NULL` instead of `DELETE`. Add `WHERE deleted_at IS NULL` to every read query, and use `idx_xxx ... WHERE deleted_at IS NULL` partial indexes to keep them fast.

### Returning row count from updates

```sql
-- name: RevokeAllRefreshTokensByUserID :execrows
UPDATE refresh_tokens SET revoked_at = NOW()
WHERE user_id = $1 AND revoked_at IS NULL;
```

`:execrows` returns `int64` (rows affected). Use `:exec` if you don't care.

## Transactions

sqlc's `WithTx` lets you run the same query methods inside a transaction:

```go
tx, err := pool.Begin(ctx)
if err != nil { return err }
defer tx.Rollback(ctx)

qtx := r.q.WithTx(tx)
// ... use qtx instead of r.q for every call inside this transaction

return tx.Commit(ctx)
```

Wrap multi-statement workflows (e.g. "deduct from user balance + add position") in a transaction. Otherwise concurrent writes will corrupt state.

## Don't do this

- **Don't edit anything in `internal/db/`.** It's regenerated from `db/queries/*.sql` every time you run `make sqlc-gen`.
- **Don't call sqlc methods from the service layer.** Always go through the Repository — the service shouldn't know `db.Queries` exists.
- **Don't leak `pgx.ErrNoRows`.** Map it to `domain.Err*NotFound` in the repository.
- **Don't use `SELECT *` in joins.** sqlc can't always infer the result struct cleanly. List columns explicitly when joining.
