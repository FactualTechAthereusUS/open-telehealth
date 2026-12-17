# Design patterns in this codebase

Where Strategy, Factory, and SOLID actually live in the code. Use this as a map.

## Strategy pattern

> Define a family of algorithms, encapsulate each, make them interchangeable.

In Go, **interfaces are the strategy slot**, **structs are concrete strategies**.

| Interface | Default impl | Lives in | Swap to add… |
|---|---|---|---|
| `auth.AuthProvider` | `auth.JWTProvider` | `internal/auth/jwt.go` | PASETO, Argon2 password hashing, RSA-signed tokens |
| `auth.GoogleAuthProvider` | `auth.googleAuthProvider` | `internal/auth/google_provider.go` | Apple Sign In, GitHub OAuth |
| `messaging.EmailProvider` | `messaging.ResendProvider` | `internal/service/messaging/resend.go` | SendGrid, Postmark, AWS SES |
| `middleware.TokenValidator` | `auth.Service` (the whole service satisfies it) | `internal/middleware/auth.go` | A test stub, an alternate token format |

**To add a new strategy:**

1. Write a new struct in the same package (e.g. `internal/service/messaging/sendgrid.go`).
2. Make it satisfy the interface.
3. In `internal/container/container.go`, swap the constructor: `messaging.NewSendGridProvider(...)` instead of `messaging.NewResendProvider(...)`.
4. **Zero call sites change.** That's the point.

## Factory pattern

> Encapsulate object construction.

Every `New*` function in this codebase is a factory. They:

- Take dependencies as arguments
- Validate them (or return an error if construction can fail)
- Return a fully-wired struct ready to use

| Factory | What it builds | Where |
|---|---|---|
| `auth.NewService(...)` | wires repos + providers + messaging into a Service | `internal/auth/service.go` |
| `auth.NewJWTProvider(secret)` | builds the default AuthProvider | `internal/auth/jwt.go` |
| `messaging.NewService(provider, cfg)` | parses templates, returns Service | `internal/service/messaging/service.go` |
| `user.NewRepository(pool)` | binds a sqlc Queries to a pool | `internal/user/repository.go` |
| `container.New(cfg)` | the **composition root** — orchestrates every other factory | `internal/container/container.go` |

**The container is the only place that knows about every concrete type.** Everywhere else, code depends on interfaces. This is what makes the strategy swaps painless.

## SOLID — concretely

### S — Single Responsibility

Each layer has one job:

- **Handler** (`*_handler.go`): parse HTTP, call service, format response. No business logic.
- **Service** (`service.go`): orchestrate business rules, call repositories. No SQL, no HTTP.
- **Repository** (`repository.go`): translate between domain types and sqlc types. No business rules.
- **Mapper** (`mapper.go`): pure type conversion. No I/O.

If a function spans two layers, split it.

### O — Open/Closed

Add new domains (posts, comments, payments) without modifying existing ones. The container grows; existing services don't change.

Add new email providers without changing the messaging service. Add new auth strategies without changing handlers.

### L — Liskov Substitution

Any `EmailProvider` impl can replace any other. The messaging service doesn't care if it's Resend, SendGrid, or a test stub that just records calls.

This is enforced by the interface contract — if your impl panics on valid input, you've violated Liskov.

### I — Interface Segregation

The middleware needs to validate tokens. It doesn't need the entire `auth.Service`. So it depends on `TokenValidator` (one method), not `auth.Service` (twelve methods):

```go
// internal/middleware/auth.go
type TokenValidator interface {
    ValidateAccessToken(token string) (*domain.AuthClaims, error)
}

func AuthMiddleware(validator TokenValidator) gin.HandlerFunc { ... }
```

`auth.Service` happens to satisfy `TokenValidator`, so the wiring still works — but middleware is now decoupled from auth's internals. You could swap in a tiny stub for tests.

### D — Dependency Inversion

High-level modules don't depend on low-level modules; both depend on abstractions.

- **Handlers depend on `Service` interfaces**, not service structs.
- **Services depend on `Repository` interfaces**, not repository structs.
- **Repositories depend on `*pgxpool.Pool`** (which is an interface in spirit) and the sqlc `DBTX` interface.
- **Auth service depends on `AuthProvider` and `EmailProvider` interfaces**, not concrete impls.

The container is the only thing that knows the concrete types. Everywhere else, the code reads as if the abstractions are the only thing that exist.

## Anti-patterns to avoid

### Don't add interfaces "just in case"

If there's only one implementation and you don't have a real plan to add another (test mocks don't count — you can swap with a struct in tests too), the interface is dead weight. Add it when the second impl arrives, not before.

### Don't add factory factories

Go is not Java. `NewFooFactoryBuilder()` is a code smell. The factory IS the function. If your factory is so complex it needs its own builder, the thing being constructed is too big — split it.

### Don't make every constructor return an error

`NewJWTProvider(secret)` doesn't fail. `NewService(...)` doesn't fail (just stores fields). Only return an error from a constructor when construction can genuinely fail (e.g. parsing templates, opening a DB connection). Otherwise it's noise.

### Don't make Repository do business logic

Repositories convert types and call sqlc. That's it. If you find yourself writing an `if user.Status == "banned"` check in a repository, that belongs in the service.

### Don't expose `db.*` types past the repository

The whole point of the mapper is to keep `db.User` (sqlc-generated, may change with every regenerate) out of the rest of the codebase. If a service or handler ever imports `internal/db`, you've broken the abstraction.
