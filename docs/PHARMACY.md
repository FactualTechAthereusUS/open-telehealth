# Connecting a pharmacy

This is the part that turns the software into a business. Everything else is
forms and emails; this is where a prescription becomes a package.

---

## How the gateway is designed

`internal/pharmacygateway` defines one interface. Each pharmacy is one
implementation of it. The rest of the application never knows which pharmacy it
is talking to, which is why adding a second one does not mean rewriting the
first.

One implementation ships: **LifeFile**. LifeFile is an order-management API that
a large number of United States compounding pharmacies sit behind. If your
pharmacy uses it, the integration already exists and you only need credentials.
If your pharmacy uses something else, you write one new file.

Everything that differs between pharmacies and is *not* protocol lives in the
database instead of in code:

| Table | What it decides |
|---|---|
| `pharmacies` | Which pharmacies exist and which integration each uses |
| `pharmacy_states` | Which states each one is licensed to ship to |
| `pharmacy_policies` | Refill rules and box or shipment cadence |
| `formulations` | What each one can actually compound, and in what priority order |
| `dosing_steps` | Dose schedules, which differ by vial size per pharmacy |

So "this pharmacy allows refills and ships three months at a time" is a row, not
a code change. Preserve that property when you extend it.

---

## Credentials you need from your pharmacy

Ask your pharmacy contact for these. They will know what you mean.

| `.env` key | What it is |
|---|---|
| `LIFEFILE_BASE_URL` | The API host they tell you to use. Test and production hosts usually differ. |
| `LIFEFILE_API_USERNAME` / `_PASSWORD` | API credentials, not the portal login you use in a browser. |
| `LIFEFILE_VENDOR_ID` | Identifies you to them. |
| `LIFEFILE_LOCATION_ID` | Which of their locations fills your orders. |
| `LIFEFILE_API_NETWORK_ID` | Their network identifier. |
| `LIFEFILE_PRACTICE_ID` | Your prescribing practice. |

You also need to give *them* something: a webhook URL and a token, so they can
tell you when an order ships.

---

## The safety switch

```
LIFEFILE_SUBMIT_ENABLED=false
```

While this is false, the `pharmacy-outbox` worker does not run. Approved cases
still write prescriptions, still create `pharmacy_orders` rows, still build the
full outbound payload. They simply are not transmitted.

This is the single most useful feature for getting a pharmacy integration right.
You can run your whole funnel, approve real-looking cases, and then read the
queued orders straight out of the database to check that names, addresses,
doses, quantities and prescriber details are all correct, before a single thing
leaves your server.

```sql
SELECT id, pharmacy_code, status, payload FROM pharmacy_orders ORDER BY created_at DESC LIMIT 5;
```

There is also `LIFEFILE_TEST_MODE=true`, which overwrites the outbound patient
identity with the vendor's pre-flagged test patient. That lets you exercise a
genuine live send that the pharmacy will not compound or ship. Use it for the
first real transmission.

Recommended order:

1. `SUBMIT_ENABLED=false` — build orders, read them in the database, verify every field
2. `SUBMIT_ENABLED=true` with `TEST_MODE=true` — real send, flagged test patient
3. `TEST_MODE=false` — live

Do not skip step 2.

---

## Receiving shipment callbacks

The pharmacy calls:

```
POST /api/v1/webhooks/lifefile/order-status
```

with HTTP Basic authentication. The server never stores the raw password. It
stores `SHA-256(password)` in `pharmacy_webhook_tokens` and compares hashes.

**The token seeded by migration `022` is public.** Its hash is literally in this
repository. Rotate it before you accept a single real callback:

```bash
openssl rand -hex 32
```

Give that value to the pharmacy as the Basic auth password, then store its hash:

```bash
printf '%s' "YOUR_NEW_TOKEN" | shasum -a 256
```

and update the `token_hash` column for that pharmacy and environment.

Tokens are scoped per pharmacy and per environment, so a staging token cannot
authenticate a production callback.

---

## Writing a second gateway

1. Create `internal/pharmacygateway/<yourpharmacy>.go` implementing the
   `Gateway` interface. Use `lifefile.go` as the reference.
2. Insert a row into `pharmacies` with a new `code` and `integration`.
3. Insert its licensed states into `pharmacy_states`.
4. Insert a `pharmacy_policies` row for its refill and cadence rules.
5. Insert `formulations` rows for what it can make, with a `priority` that
   decides whether it is primary or a fallback.
6. Register it in the container alongside the existing gateway.

Routing then picks it up automatically. `internal/prescribing` filters
candidates by state licensure and formulation availability, then takes the
lowest priority number, so a correctly configured second pharmacy becomes a
working fallback with no further code.

---

## What to watch once it is live

- **Queued orders that never leave.** If `pharmacy_orders` is growing and
  nothing moves to sent, the worker is not running. Check
  `LIFEFILE_SUBMIT_ENABLED`.
- **Webhooks that stop arriving.** Orders will sit as shipped-but-untracked and
  patients will email you asking where their package is. Alert on it.
- **State licensure drift.** Pharmacies add and drop states. If
  `pharmacy_states` is stale you will route a prescription somewhere it cannot
  legally be filled.
