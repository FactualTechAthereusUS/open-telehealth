# Contributing

Pull requests are welcome. A few things that will make yours easy to merge.

## Before you start

Read [CLAUDE.md](CLAUDE.md). It is the real contract for how code is structured
here, and a PR that ignores the three-layer rule will be sent back regardless of
how good the feature is.

## The rules that matter

- **Handlers do not touch the database.** Handler calls service, service calls
  repository, repository calls sqlc. No shortcuts.
- **`internal/db/` is generated.** Edit `db/queries/*.sql` and run
  `make sqlc-gen`. Hand edits get erased.
- **Migrations are immutable.** Once a migration has run anywhere, it is
  history. Change things by adding a new one.
- **No new abstractions without a second implementation.** An interface with one
  implementation that nobody will swap is worse than no interface.
- **Comments explain why, not what.** The names already say what.

## Checks

```bash
go build ./... && go vet ./... && go test ./...
```

`TestLifecycleTemplatesRender` in `internal/service/messaging` fails on a clean
checkout because six marketing templates are missing from the repository. That
failure predates open-sourcing. If your change makes any *other* test fail, that
one is yours.

## Things that would genuinely help

In rough order of how much difference they would make:

1. **A second pharmacy gateway.** The interface is there and only has one
   implementation, which means it has never been proven to be the right
   abstraction. A second one would settle that.
2. **An audit log.** Tamper-evident records of who read and changed which
   patient record. This is the largest compliance gap in the codebase.
3. **Rate limiting** on login and password reset.
4. **Handler tests.** 13 test files for 149 source files. The payment, refund
   and prescription paths are where bugs cost real money.
5. **A reference frontend.** Even a minimal one. The API contracts in
   `tech-docs/` are detailed enough to build against.
6. **PHI redaction in request logging**, so `LOG_REQUESTS=true` is safe to use.
7. **Advisory locks on the background workers**, so the app can run more than
   one replica correctly.

## Security issues

Do not open a public issue for anything that could expose patient data or allow
privilege escalation. Use GitHub's private vulnerability reporting. See
[SECURITY.md](SECURITY.md).

## Licence

Contributions are accepted under the MIT licence, same as the rest of the
project.
