# Configuration

Every setting lives in `.env`. The full annotated list is in
[`.env.example`](../.env.example); this page explains what each group unlocks and
what breaks when you get it wrong.

The server boots with only the first group filled in. Everything else switches a
feature on when you provide it and stays dormant when you do not. You can run the
entire patient and physician flow with no Stripe account, no email provider and
no pharmacy.

---

## Required to boot

| Key | Notes |
|---|---|
| `JWT_SECRET` | **At least 32 characters.** Signs every login token. Generate with `openssl rand -base64 48`. If this is short or guessable, anyone can forge a session for any user, including admins. Changing it logs everyone out. |
| `DB_*` | Connection details. The defaults match `docker-compose.yml`, so leave them alone if you use Docker. |
| `SERVER_PORT` | Defaults to 8080. |

That is genuinely all. Everything below is optional.

---

## Frontends and CORS

This API expects four separate frontends. `ALLOWED_ORIGINS` is a comma-separated
allowlist and a browser origin that is not on it will be refused.

| Key | Typical production value |
|---|---|
| `FRONTEND_URL` | `https://yourdomain.com` |
| `PATIENT_PORTAL_URL` | `https://patient.yourdomain.com` |
| `PHYSICIAN_PORTAL_URL` | `https://physician.yourdomain.com` |
| `BACKEND_URL` | `https://api.yourdomain.com` |
| `ALLOWED_ORIGINS` | all four of the above, comma separated, no spaces |

The portal URLs are not decoration. They are used to build the links inside
emails, so a wrong `PATIENT_PORTAL_URL` means every password-reset link your
patients receive points at the wrong place.

### Cookies

| Key | Local | Production |
|---|---|---|
| `COOKIE_SECURE` | `false` | `true` |
| `COOKIE_DOMAIN` | empty | `.yourdomain.com` (leading dot) |
| `COOKIE_SAMESITE` | `lax` | `lax` |

The leading dot on `COOKIE_DOMAIN` is what lets all four subdomains share one
session. Without it, logging into the patient portal does not authenticate you
on the physician portal, which is usually what you want anyway, but be
deliberate about it.

---

## Admin access

| Key | What it does |
|---|---|
| `ADMIN_SECRET_KEY` | Required in the body of `POST /api/v1/auth/admin/signup`. Without it, nobody can create the first admin. |
| `INTERNAL_API_KEY` | Guards internal-only endpoints such as cron triggers. |

There is deliberately no seeded admin account. You create the first one yourself
using the key, then create the rest from inside the admin panel. Treat
`ADMIN_SECRET_KEY` like a root password, because that is effectively what it is.

---

## Email (Resend)

Sign up at **https://resend.com**, verify your sending domain, and take an API key.

| Key | Notes |
|---|---|
| `RESEND_API_KEY` | Leave empty and the server still runs, logging one warning; emails are simply not sent. **Required when `APP_ENV=production`** — the server refuses to start without it, because a live system that cannot send a password reset is broken. |
| `FROM_EMAIL` | Must be on a domain you verified with Resend. Also required when `APP_ENV=production`. |
| `EMAIL_COMPANY_NAME`, `EMAIL_COMPANY_ADDRESS` | Printed in the footer of every email. Most jurisdictions require a real postal address on commercial mail. |
| `SUPPORT_EMAIL` | Where patients are told to reply. |
| `EMAIL_ASSETS_BASE_URL` | **Easy to get wrong.** Templates build image URLs as `<base>/<section>/<file>`. If this is empty, every image URL becomes relative and every image in every email breaks. Point it at any public static host. |

The 26 templates live in `internal/service/messaging/templates/`. A `-preview/`
copy sits beside them for opening in a browser while you edit.

---

## Payments (Stripe)

| Key | Where to get it |
|---|---|
| `STRIPE_SECRET_KEY` | Stripe dashboard. Use `sk_test_...` while developing. |
| `STRIPE_WEBHOOK_SECRET` | From `stripe listen`, see below. |
| `STRIPE_PRODUCT_ID` | One generic Product; prices are managed in `plan_prices`. |

**Webhooks are not optional.** The Stripe webhook is the only thing that moves a
paid case into the physician review queue. Without it, patients pay and nothing
happens. Locally, run:

```bash
stripe listen --forward-to localhost:8080/api/v1/webhooks/stripe
```

That prints a `whsec_...` value. Put it in `STRIPE_WEBHOOK_SECRET`. In production
you register the endpoint in the Stripe dashboard instead and use the signing
secret it gives you there.

Healthcare businesses usually need explicit approval from Stripe before
processing live payments. Start that conversation early; it is not instant.

---

## File storage (S3)

Used for message attachments only. Uploads and downloads both use presigned URLs,
so **the bucket must be private**. Making it public exposes patient-uploaded
documents to the internet.

| Key | Notes |
|---|---|
| `S3_BUCKET`, `S3_REGION` | Your private bucket. |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | An IAM user scoped to that one bucket. Not your root keys. |
| `S3_ENDPOINT` | Only for MinIO or LocalStack. Leave empty for real AWS. |
| `UPLOAD_MAX_BYTES` | Default 25 MiB. |

---

## Pharmacy

See [PHARMACY.md](PHARMACY.md). The important one:

```
LIFEFILE_SUBMIT_ENABLED=false
```

While this is false, approved orders queue in the database and are never
transmitted. Setting it to true sends real prescriptions to a real pharmacy. Do
not flip it to find out what happens.

---

## Analytics (optional)

| Key | Notes |
|---|---|
| `POSTHOG_API_KEY`, `POSTHOG_PROJECT_ID`, `POSTHOG_HOST` | Product analytics. |
| `META_PIXEL_ID`, `META_ACCESS_TOKEN` | Meta Conversions API for ad attribution. |
| `META_SEND_CONVERSIONS` | Keep `false` while testing. Events are computed but not transmitted. |
| `META_TEST_EVENT_CODE` | Routes events to Meta's test view instead of live data. |

Be careful what you send to an advertising platform from a healthcare product.
Conversion events that reveal a medical condition are a privacy problem and, in
several jurisdictions, a legal one. Review exactly which fields leave your server.

---

## A note on where secrets live

`.env` is in `.gitignore` and must stay there. On a real server, prefer your
platform's secret store (AWS Secrets Manager, SSM Parameter Store, Doppler,
whatever you use) over a file on disk. If you do use a file, keep it outside the
repository and `chmod 600` it.

Never commit a `.env`. If you ever do, treat every key in it as compromised and
rotate all of them, because Git history is forever and public repositories are
scraped within minutes.
