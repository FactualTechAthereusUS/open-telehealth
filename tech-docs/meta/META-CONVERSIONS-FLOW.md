# Your Company — Meta Conversions Flow

> Credit a paid signup back to the Meta ad that drove it, without ever sending health
> data. Every diagram arrow is numbered, and the list under it explains the same number.
> Update the diagram in the same commit that changes the flow.
>
> All of it is inert until `META_SEND_CONVERSIONS=true`. Until then every send returns
> instantly with no network call. Flipping it on needs a signed BAA, a consent checkbox
> at checkout, and attorney sign-off.

## The conversion event ladder (what Meta hears)

Column that records the final send: `meta_attribution.sent_to_meta`

```mermaid
stateDiagram-v2
    [*] --> PageView: visits the marketing site
    PageView --> InitiateCheckout: clicks Pay
    InitiateCheckout --> Purchase: Stripe says invoice paid
    Purchase --> [*]: sent_to_meta = true
```

Two events do the real work:

- **InitiateCheckout** — started paying — fired from the checkout call.
- **Purchase** — actually paid — fired from the invoice-paid webhook. This is the one that matters.

---

## The one rule that shapes everything: HIPAA

The marketing site and the medical funnel are one app, so the whole design bends around not leaking health data:

1. **Server-side only.** No Meta pixel on any funnel page — a pixel there would hand Meta the visitor's ids alongside a health URL. Both events fire from the backend.
2. **Generic payload.** We send the plan name, the value, and hashed contact info. Never the molecule, dose, BMI, diagnosis, or any intake answer.
3. **Behind a flag.** Everything is inert under `META_SEND_CONVERSIONS=false`.

---

## 1. From ad click to InitiateCheckout

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser
    participant BE as Backend
    participant ST as Stripe
    participant M as Meta

    B->>BE: land with ad click id
    B->>BE: submit intake
    B->>BE: pay click - checkout complete
    BE->>ST: create customer and subscription
    ST-->>BE: client secret and payment intent id
    BE-->>M: InitiateCheckout event
    BE-->>B: client secret
```

1. Browser lands on the marketing site. The `fbclid` from the ad URL is stored in the `_fbc` cookie and a marketing PageView fires — marketing pages only, never a funnel page.
2. `POST /api/v1/intake/submit` — saves the ad-click ids as first-touch into `user_attribution` (one row per patient, never overwritten). This is the long-term backup.
3. `POST /api/v1/checkout/complete` — fires only on the Pay click. The browser hands over `fbc` and `fbp`; the backend reads the client IP and user agent.
4. Backend asks Stripe to create the customer and subscription. Our row: `subscriptions.status = pending`, `cases.status = awaiting_payment`.
5. Stripe returns the client secret and the payment-intent id (`pi_…`). Backend writes a `meta_attribution` row keyed by that `pi_…` (fbc, fbp, ip, user agent — machine ids only, no PHI), `sent_to_meta = false`.
6. Backend sends the InitiateCheckout event to Meta. Fires only when the flag is on.
7. Backend returns the client secret to the browser, which then confirms the card directly with Stripe.

---

## 2. Purchase fires when the invoice is paid

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser
    participant ST as Stripe
    participant BE as Backend
    participant M as Meta

    B->>ST: confirm card payment
    ST->>BE: webhook invoice paid
    BE->>M: Purchase event after the tx commits
    M-->>BE: matched to the ad click
```

1. Browser confirms the card with Stripe directly — the backend is not involved here.
2. `POST /api/v1/webhooks/stripe` — Stripe says the invoice is paid. Backend verifies the signature, then in one transaction: `subscriptions.status = active`, `cases.status = awaiting_doctor_review`.
3. Only after that transaction commits, and only if the flag is on, a background goroutine fires the Purchase event. **After the commit** so a rolled-back payment never reports a purchase. **Async** so the webhook still answers Stripe fast. The key is the same `pi_…`, sent as `event_id` so Meta dedupes it against the earlier InitiateCheckout.
4. Meta matches the Purchase back to the original ad click. Backend sets `meta_attribution.sent_to_meta = true` and stamps `sent_at`.

To build the Purchase, the backend does three one-row reads, all tied together by `pi_…`:

- `subscriptions` — plan, amount, patient id
- `meta_attribution` (by `pi_…`) — fbc, fbp, ip, user agent
- `patients` — email, phone, name, city, state, zip, all SHA-256 hashed before sending

If there is no `meta_attribution` row, fall back to `user_attribution` (the `fbclid` saved at intake — rescues cross-device or late purchases). If that is empty too, skip — the buyer is organic, nothing to attribute.

The `content_name` comes from `plan_prices.plan_name` — a generic label resolved by product and plan, e.g. "Your Company 3-Month Plan". It never carries the molecule, "weight loss", or "GLP-1", and it does not affect Meta's targeting, so keeping it generic costs nothing.

---

## 3. What we send vs never send

**Send** in the Purchase event:

- Hashed (SHA-256): email, phone, first name, last name, city, state, zip, patient id
- Plain machine ids: fbc, fbp, client ip, user agent
- Value, currency `usd`, the generic `content_name`, and `order_id` = `pi_…`

**Never send:** molecule (sema or tirz), dose, BMI, diagnosis, conditions, or anything from the intake or the physician's view.

---

## 4. Turning it on

The code is done and inert. To go live:

1. **Legal first** — signed BAA covering Pixel and CAPI, the consent checkbox at checkout, a privacy-policy clause, attorney sign-off.
2. **Env** — set `META_PIXEL_ID` and `META_ACCESS_TOKEN`. Backend only; the token never reaches the browser.
3. **Test safely** — set `META_TEST_EVENT_CODE` and watch events land in Meta's Test Events tab without touching real attribution.
4. **Flip** — set `META_SEND_CONVERSIONS=true` and remove the test code for real traffic.

---

## Not built yet (2026-07-19)

1. Consent checkbox at checkout — required before the flag can flip on
2. Signed BAA covering Pixel and CAPI, plus the privacy-policy clause and attorney sign-off
3. Live send is off: `META_SEND_CONVERSIONS=false`, so every event call returns with no network hit
