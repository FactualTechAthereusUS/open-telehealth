# Open Telehealth

A complete, production-tested backend for running a direct-to-consumer telehealth
business: patient intake, asynchronous physician review, payments, prescription
generation, pharmacy transmission, shipment tracking and lifecycle email.

This is not a demo or a tutorial project. It is the real backend of a live
telehealth brand, with every brand name, credential and customer record stripped
out and replaced with placeholders. The architecture, the state machine and the
pharmacy integration are exactly what ran in production.

```
Patient fills a quiz  →  pays  →  a licensed physician reviews the case
→  an approval writes a prescription  →  the prescription is transmitted to a
pharmacy  →  the pharmacy ships  →  the patient tracks it in their portal
```

---

## What you get

| | |
|---|---|
| **Language** | Go 1.24 |
| **HTTP** | gin |
| **Database** | PostgreSQL 16, accessed through sqlc (type-safe SQL, no ORM) |
| **Code** | 149 Go files, ~29,000 lines |
| **Schema** | 52 migrations, 25 tables |
| **API** | 76 endpoints across 4 roles |
| **Email** | 26 responsive HTML templates (Resend) |
| **Payments** | Stripe checkout, subscriptions, refunds, webhooks |
| **Pharmacy** | LifeFile order transmission plus a pluggable gateway interface |
| **Analytics** | PostHog events and Meta Conversions API, both optional |

Four separate audiences are already modelled, each with its own authentication
scope and its own slice of the API:

- **Patients** — intake, checkout, subscription, messages, check-ins, shipments
- **Physicians** — a review queue, case detail, approve / reject / request info
- **Admins** — patients, cases, orders, subscriptions, pharmacy routing, a live dashboard
- **Pharmacies** — inbound order-status webhooks

---

## Run it

If you have never run a backend before, read **[docs/QUICKSTART.md](docs/QUICKSTART.md)**
instead. It assumes no prior knowledge and walks through every step, including
installing Docker.

If you have Docker already:

```bash
git clone https://github.com/FactualTechAthereusUS/open-telehealth.git
```

```bash
cd open-telehealth && cp .env.example .env
```

Open `.env` and set `JWT_SECRET` to any 32+ character string, then:

```bash
docker compose up
```

That starts PostgreSQL, applies all 52 migrations, seeds demo data and serves
the API on `http://localhost:8080`. Confirm it is alive:

```bash
curl http://localhost:8080/health
```

Demo accounts are seeded for you (password `DemoPassw0rd!` for all of them):

| Role | Email |
|---|---|
| Physician | `avery.stone@example.com` |
| Physician | `robin.hale@example.com` |
| Patient | `patient@example.com` |
| Patient | `dana@example.com` |

Delete migrations `010` and `018` before you go anywhere near production. They
exist only so the portals are usable the moment you start the stack.

---

## Make it yours

There are **no real brand names anywhere in this repository**. Every place a
company name, domain or handle would go holds an obvious placeholder, so you can
find and replace them in one pass:

| Placeholder | Replace with |
|---|---|
| `Your Company` | Your company name as it appears to patients |
| `YOUR COMPANY` | Same, where the template uses uppercase |
| `yourcompany` | Your social handle (`instagram.com/yourcompany`, etc.) |
| `yourdomain.com` | Your domain, including the `api.` `patient.` `physician.` subdomains |
| `your-assets-bucket` | Your S3 bucket for email images |
| `github.com/FactualTechAthereusUS/open-telehealth` | Your own module path, via `./scripts/rename.sh` |

```bash
grep -rIl 'Your Company\|yourcompany\|yourdomain.com' . --exclude-dir=.git
```

The only real third-party names you will find are the services this actually
integrates with, and they are meant to be there: Stripe, Resend, PostHog, Meta,
AWS, PostgreSQL, Docker, and LifeFile for the pharmacy gateway. Swap those out
only if you swap the integration.

---

## Documentation

| Document | Read it when |
|---|---|
| **[QUICKSTART.md](docs/QUICKSTART.md)** | You want it running and you are not a developer |
| **[ARCHITECTURE.md](docs/ARCHITECTURE.md)** | You want to understand how the pieces fit |
| **[CONFIGURATION.md](docs/CONFIGURATION.md)** | You are filling in `.env` and want to know what each key does |
| **[PHARMACY.md](docs/PHARMACY.md)** | You are connecting a real pharmacy |
| **[DEPLOYMENT.md](docs/DEPLOYMENT.md)** | You are putting this on a server |
| **[SECURITY.md](SECURITY.md)** | Always, before you handle real patient data |
| **[CLAUDE.md](CLAUDE.md)** | You are extending the code, by hand or with an AI agent |

`tech-docs/` holds the original per-domain API contracts written for frontend
developers. They are detailed and still accurate.

---

## What is NOT included

Be clear-eyed about this before you plan a business around it.

- **No frontend.** This is the API only. You bring your own patient portal,
  physician portal, admin panel and marketing site. Every endpoint is documented
  in `tech-docs/` so a frontend can be built against contracts rather than by
  reading Go.
- **No licences, no compliance, no clinicians.** The software does not make you
  legal. See [SECURITY.md](SECURITY.md) for the list of things you must obtain
  yourself before touching a real patient.
- **One pharmacy integration.** LifeFile is implemented and working. The gateway
  is an interface, so a second pharmacy is a new file rather than a rewrite, but
  that file does not exist yet.
- **Light test coverage.** 13 test files for 149 source files. The pharmacy
  payload builder, prescription routing and dosing logic are covered. Most
  handlers are not.
- **One known failing test.** `TestLifecycleTemplatesRender` in
  `internal/service/messaging` expects six marketing templates
  (`abandoned_cart.html` and friends) that are not in the repository. This
  failure predates open-sourcing and does not affect the server at runtime.
  Either add the templates or delete the test.
- **No monitoring or alerting.** Nothing pages you when a TLS certificate
  expires or a pharmacy webhook stops arriving. Wire up your own.

---

## Licence

MIT. See [LICENSE](LICENSE). Use it, sell it, change it, no attribution
required.

The MIT licence covers the software only. It is not permission to practise
medicine, dispense drugs, or process health data. That is on you.
