# Deployment

The application is a single stateless Go binary in a container plus a PostgreSQL
database. That makes it boring to deploy, which is the correct property for
something holding patient data.

Migrations run automatically on container start, from `entrypoint.sh`. The
container waits for the database, applies every pending migration, then serves.

---

## The simplest thing that works

One virtual machine, Docker installed, plus a managed PostgreSQL instance.

1. Provision a small VM (2 vCPU and 2 GB of RAM is plenty to start) and a managed
   Postgres (AWS RDS, Google Cloud SQL, Supabase, Neon, whatever you prefer).
   Use managed Postgres. Backups and point-in-time recovery are not something you
   want to be writing yourself the week you lose data.
2. Put your production configuration in `.env.production` on the VM, outside the
   repository, `chmod 600`.
3. Build and run:

```bash
docker build -t open-telehealth .
```

```bash
docker run -d --name telehealth-api --restart unless-stopped -p 8080:8080 --env-file /path/to/.env.production open-telehealth
```

4. Put a reverse proxy in front of it for TLS. Caddy is the least work, since it
   obtains and renews certificates with no configuration. nginx and HAProxy both
   work fine if you prefer them.

Do not expose port 8080 to the internet directly. Terminate TLS at the proxy and
let it talk to the container over localhost.

---

## TLS renewal, and a warning worth repeating

Automated certificate renewal fails silently more often than anything else in a
small deployment. The usual cause is that the renewal client needs to bind port
80 to prove domain ownership, but the reverse proxy already owns port 80, so
renewal fails every night for months and nobody notices until the certificate
expires and the whole API goes dark.

If you use Caddy, this is handled and you can stop reading. If you use certbot
with nginx or HAProxy:

- Use a method that does not need port 80, such as DNS validation, or
- Use pre and post hooks that stop and restart the proxy around renewal, and
- Make sure a deploy hook copies the renewed certificate into whatever combined
  file your proxy actually reads, because certbot renewing is not the same as
  your proxy picking it up.

Then test it properly:

```bash
certbot renew --dry-run
```

And set an external alert on certificate expiry. Not a calendar reminder, a
monitor.

---

## Continuous deployment

`.github/workflows/deploy.yml` is a **working template** for the pattern of
build to a registry, then restart the container on the target host. Every
account number, role name, instance id and hostname in it is a placeholder.
Replace them before enabling it, or delete the file.

As written, it:

1. Builds an ARM image on an ARM runner, which is faster than emulating
2. Authenticates to AWS via OIDC rather than stored keys
3. Pushes to ECR tagged with the commit SHA, so every deploy traces to code
4. Pulls the new image on the host **before** removing the old container, so a
   failed pull leaves the running service untouched
5. Health-checks through the public hostname, then checks one real endpoint, not
   just the liveness probe

Points 4 and 5 are worth keeping whatever platform you move to. A health check
that only hits `/health` will happily pass while every real endpoint returns 500.

If you would rather not run your own VM, this container deploys unmodified to
Fly.io, Railway, Render, Google Cloud Run or AWS App Runner. The only
requirement is a reachable PostgreSQL and the environment variables.

---

## Before you call it production

- [ ] Demo seed migrations `010` and `018` deleted
- [ ] `JWT_SECRET`, `ADMIN_SECRET_KEY`, `INTERNAL_API_KEY` set to fresh random values
- [ ] Pharmacy webhook token rotated away from the public seeded one
- [ ] `LOG_REQUESTS=false`
- [ ] `COOKIE_SECURE=true` and `COOKIE_DOMAIN` set
- [ ] `ALLOWED_ORIGINS` contains only your real domains
- [ ] Stripe webhook endpoint registered and verified as receiving events
- [ ] Database backups enabled, and a restore actually tested once
- [ ] TLS renewal tested with `--dry-run`
- [ ] Uptime monitoring on `/health` and on one authenticated endpoint
- [ ] An alert on certificate expiry
- [ ] An alert on pharmacy orders stuck in `queued`
- [ ] `LIFEFILE_SUBMIT_ENABLED` deliberately set, not left on a default

---

## Scaling

The API is stateless, so scaling is horizontal: run more containers behind the
load balancer.

The exception is the background workers. `pharmacy-outbox` and
`delivery-email-fallback` are started inside the application process, so running
N containers runs N copies of each worker. At low volume the database writes are
idempotent enough that this is survivable, but it is not correct. Before you
scale past one instance, either move the workers into their own single-replica
deployment or add advisory locks so only one instance runs a given job.
