# Meta Pixel + CAPI Integration Guide (Go + React + Stripe)

> Generic, reusable, end-to-end guide for adding Meta ad-attribution tracking
> to **any** product with a Go backend, a React frontend, and Stripe payments.
> Follow top to bottom — every step is implementation-ready.
>
> **Audience:** any developer or AI coding agent. Replace the placeholders
> (listed in Section 0) with your product's real values and the rest is
> copy-paste-adapt.
>
> **What you get after following this:** every paid signup that came from a
> Meta ad gets credited back to the ad in Meta Ads Manager — even when the
> Pixel was blocked by Safari/Brave/ad-blockers, and even when the user
> bought 30+ days after the click or on a different device.

---

## 0. Placeholders used in this guide

Replace these wherever they appear before running any code:

| Placeholder | Meaning | Example |
|---|---|---|
| `{YOUR_DOMAIN}` | Your product's primary domain | `mycoolapp.com` |
| `{PIXEL_ID}` | Numeric Meta Pixel ID | `123456789012345` |
| `{ACCESS_TOKEN}` | CAPI access token from Meta | `EAAxxxxx...` |
| `{TEST_EVENT_CODE}` | Optional Test Events code (dev only) | `TEST12345` |
| `{USERS_TABLE}` | Your users table name | `users` |
| `{API_BASE}` | Your API base path | `/api/v1` |
| `{FRONTEND_APP_PATH}` | Your React app root in repo | `src/` |
| `{BACKEND_APP_PATH}` | Your Go app root in repo | `internal/` |

---

## 1. What this integration actually does

Five phases, end to end:

1. **Landing** — user clicks a Meta ad → arrives at your site with `?fbclid=...&utm_*=...` in the URL. You capture all of it into `localStorage` (because cookies get blocked, localStorage doesn't).
2. **Signup** — when the user creates an account, you copy that attribution blob from `localStorage` into a `user_attribution` row in your DB. This is your **first-touch backup** for cross-device or >7-day-later purchases.
3. **Checkout** — when the user clicks "Pay", you resolve the best `fbc` value you can (cookie → localStorage fallback) and write a `meta_attribution` row keyed by the Stripe checkout session ID.
4. **Payment webhook** — Stripe tells you the payment succeeded. You look up `meta_attribution`, fall back to `user_attribution` if needed, and fire a **Meta Conversions API (CAPI)** Purchase event from your backend.
5. **Meta-side attribution** — Meta receives the event, matches it back to the original ad click via the `fbc` value, and updates the campaign's ROAS in Ads Manager.

The browser-side Pixel `Purchase` event still fires too (if not blocked), but the backend CAPI is the authoritative one. Both share the same `event_id` so Meta dedupes them.

---

## Conceptual walkthrough — read this first

> If you've never built ad attribution before, read this section before touching any code. It explains **WHY** every piece below exists, in plain English with analogies. Once it clicks here, the rest of the guide is just typing.
>
> Every "Clarification" callout below is a real "wait, but..." question that came up when this system was first explained — they're embedded right where they belong, so future-you doesn't trip on the same thing.

---

### Step 1 — The problem we're solving

You spend $1000 on Facebook/Instagram ads. Some people see the ad, click, land on your site, and eventually buy. Some don't.

The question Meta needs to answer: *"Which of today's buyers came from my ad?"*

Meta needs this answer for two reasons:
1. **To show you ROI** in Ads Manager — "your $1000 made you $5000".
2. **To train its algorithm** — when you tell Meta "this click became a buyer", it gets smarter about who to show your ads to next.

**The catch:** the click happens on Facebook. The purchase happens on your site, often days later, sometimes on a different device. Meta has no way to connect them unless **you** tell Meta.

So everything in this system exists to answer one question:

> **"Hey Meta, this purchase that just happened? Here's proof it came from the ad click you sent me on Tuesday."**

That "proof" is a tiny piece of data we carefully carry from landing → signup → checkout → purchase, then ship to Meta.

---

### Step 2 — The tiny piece of data: `fbclid`

When someone clicks a Meta ad, Meta tags the destination URL with a unique click ID before sending them to your site:

```
https://yoursite.com/?fbclid=IwAR_xK9pQ8mN2vL5...
```

Think of `fbclid` like a numbered baggage tag at the airport. Meta keeps a matching record on their side: *"fbclid `IwAR_xK9...` = the 'Holiday Sale' ad clicked by user XYZ at 3pm Tuesday."* Our job is to grab the tag on landing, hold onto it through the user's journey, and hand it back to Meta when they pay.

#### 💡 Clarification — Meta also appends UTMs

The real landing URL looks more like:
```
?fbclid=IwAR_xK9...&utm_source=fb&utm_medium=paid&utm_campaign=120244355...&utm_content=...
```

- `fbclid` → what **Meta** uses to attribute the click on their side.
- `utm_*` → what **you** use for your own internal analytics ("which campaign / creative drove this?").

We capture both. `fbclid` is critical for Meta. UTMs are for your dashboards.

#### 💡 Clarification — `fbclid` is per-CLICK, not per-AD

This trips people up:

- Same ad, 1000 different people clicking → **1000 different `fbclid` values**.
- Same person clicking the same ad twice → **2 different `fbclid` values**.

It's like movie tickets. The movie (ad) is the same, but every ticket (click) has a unique serial number. Meta's internal table looks like:

```
fbclid: IwAR_xK9...  →  ad_id: 123,  user: Sarah, time: 3:02pm
fbclid: IwAR_aB2c...  →  ad_id: 123,  user: Mike,  time: 3:03pm
fbclid: IwAR_zZ9y...  →  ad_id: 456,  user: Sarah, time: 4:15pm
```

`utm_campaign` is the same for everyone clicking the same campaign (useful for your own grouping), but `fbclid` is unique per click (useful for identifying individual users).

---

### Step 3 — Meta's Pixel and the cookies it writes

The Meta Pixel is a small JS snippet you paste into your site's root HTML (see Section 7a). When it runs on landing, it does two things:

**1. Reads `fbclid` from the URL → writes `_fbc` cookie:**
```
_fbc = fb.1.1745220000000.IwAR_xK9...
       │  │  │             │
       │  │  │             └─ the fbclid from the URL
       │  │  └─ landing timestamp (Unix milliseconds)
       │  └─ format version (always 1)
       └─ "facebook"
```

This is the exact format Meta expects when we eventually send the purchase back. **We don't build this string ourselves — the Pixel does it for us** (most of the time).

**2. Generates a random browser ID → writes `_fbp` cookie:**
```
_fbp = fb.1.1745220000000.9876543210
                          └─ random number, NOT the fbclid
```

`_fbp` gets written on every visitor, even people who didn't come from an ad. It's basically a browser fingerprint — helps Meta match purchases to users even when `fbclid` is missing (e.g., they came back later by typing your URL directly).

#### 💡 Clarification — why does the Pixel run "automatically"?

Because **YOU put the `<script>` tag in your root HTML** (e.g. `index.html` for Vite, `app/layout.tsx` for Next.js). That file wraps every page in your app, so the browser sees the script tag on every page load.

The inline snippet you paste isn't the actual Pixel code — its job is to inject another `<script src="https://connect.facebook.net/en_US/fbevents.js">` tag, which makes the browser download the real Pixel code from Meta's CDN and run it.

**Two-step dance, two-fold benefit:**
- The snippet you paste is stable forever (you never need to redeploy to update it).
- Meta can update the actual Pixel logic on their CDN anytime, without you doing anything.

**Analogy:** the snippet you paste is a delivery address label. It says *"send the real package from Meta's address to my house."* The actual package (`fbevents.js`) lives on Meta's servers and gets fetched fresh on every page load.

#### 💡 Clarification — is the timestamp the click time or the landing time?

The **landing time** — specifically, the moment the Pixel script executes in the user's browser. By the time it runs, the click already happened 1-3 seconds ago (browser navigation takes time).

```
3:02:00 pm  →  Sarah clicks the ad on Facebook
3:02:01 pm  →  Browser starts navigating to yoursite.com
3:02:02 pm  →  Pixel script runs, captures Date.now()  ← THIS goes into _fbc
3:02:02 pm  →  Writes _fbc = fb.1.{3:02:02 in ms}.{fbclid}
```

The 1-3 second gap is meaningless for attribution. Meta just needs an approximate "when did this journey happen" anchor.

---

### Step 4 — Why the Pixel alone isn't enough; our localStorage backup

The Pixel cookies work great... until they don't. Four common failure modes:

1. **Safari ITP** deletes `_fbc` after 24 hours, `_fbp` after 7 days. A user who lands Monday and buys Friday → cookies are already gone.
2. **Brave** blocks `connect.facebook.net` entirely → the Pixel script never even downloads.
3. **uBlock / AdBlock** ship with filter lists that include Meta's domains → same result.
4. **Cross-device** — cookies don't travel between phone and laptop.

The root cause: **all four failure modes happen because the user's browser doesn't trust `facebook.net`.** But the user IS on YOUR domain. Anything *your* JavaScript does is "first-party" — browsers and blockers don't touch it.

So the fix is dead simple:

> **Run our own tiny first-party script on landing that does the same thing the Pixel does — but stores everything under our roof.**

That's `attribution.store.ts` (see Section 6b). When the user lands, it:

1. Reads `fbclid`, all UTMs, `ref`, `gclid`, `ttclid`, etc. from the URL.
2. Reads `document.referrer`.
3. Records `Date.now()` as the landing timestamp.
4. Bundles all of that into JSON and dumps it into `localStorage` under the key `korsola_attribution`.

```js
localStorage.korsola_attribution = {
  "source":      "meta",
  "timestamp":   1745220000000,
  "fbclid":      "IwAR_xK9...",
  "utm_source":  "fb",
  "utm_campaign": "120244355...",
  "landing_url": "https://yoursite.com/?fbclid=...",
  ...
}
```

#### 💡 Clarification — why isn't OUR code blocked too?

Browsers and ad blockers ban code based on **WHERE it loads from**, not what it does. Their blocklists are literally just lists of domains: `connect.facebook.net`, `google-analytics.com`, etc.

| Code | Loaded from | Browser sees it as | Blocked? |
|---|---|---|---|
| Meta Pixel (`fbevents.js`) | `connect.facebook.net` | "third-party tracker from Facebook" | YES (Brave, uBlock, Safari ITP) |
| Our `attribution.store.ts` | `yoursite.com` (your own bundle) | "first-party code from the site I'm visiting" | NO |

Our script ships with the rest of your React bundle, served from your own domain. To the browser, it's indistinguishable from your "Add to Cart" button or your login form. **No blocker on Earth blocks a site's own code** — that would break every website on the internet.

So even when the user has uBlock, Brave shields, Safari ITP all cranked to max — our script still runs, still reads `fbclid` from the URL, still saves it. We get the data; Meta's Pixel doesn't.

**The one unfixable exception: Brave strips `fbclid` from the URL itself, before any JavaScript runs.** So even our code can't read it — there's nothing to read. That's the "Brave blind spot" in the Known Limits section.

#### 💡 Clarification — synthesizing `_fbc` from localStorage at checkout time

At checkout, we look for the `_fbc` cookie first. If it's missing (Safari deleted it, Pixel was blocked), we fall back to localStorage and **build the `_fbc` value ourselves**:

```js
const cookie = readCookie('_fbc');        // ❌ missing
const attr   = localStorage.korsola_attribution; // ✅ has fbclid + timestamp

const fbc = `fb.1.${attr.timestamp}.${attr.fbclid}`;
// → "fb.1.1745220000000.IwAR_xK9..."  — identical format to what Pixel writes
```

Meta has no idea we synthesized it — and accepts it happily because the `fbclid` inside is **real**. This is why Section 11 has the rule **"Never fabricate `_fbc` from thin air"** — only synthesize when a real `fbclid` was actually captured. Faking a `fbclid` would drop your Event Match Quality and Meta would silently filter your events.

---

### Step 5 — The cross-device problem and `user_attribution`

Scenario localStorage **cannot** solve:

```
Mon 9am  — Sarah on iPhone, scrolling Instagram
          → taps the ad, lands on yoursite.com
          → iPhone's localStorage saves fbclid ✅

Mon 9pm  — Sarah is home on her MacBook
          → types "yoursite.com" into Chrome
          → signs up, pays $99

Question: does the MacBook know about the fbclid?
Answer:   NO. localStorage is per-device. fbclid is stuck on the iPhone.
```

This is super common — people research on phones, buy on laptops. Our attribution would die here.

**The fix:** the moment the user signs up, we copy their localStorage attribution into a database row tied to their `user_id`.

```sql
INSERT INTO user_attribution (user_id, fbclid, ...) VALUES (...)
ON CONFLICT (user_id) DO NOTHING   -- first-touch only, NEVER overwrite
```

Once it's in the database, the device they buy from later doesn't matter. As long as they log into the same account, we can pull their original fbclid via `user_id`.

#### Why "first-touch only"?

`ON CONFLICT DO NOTHING` enforces that **only the very first ad click** ever gets recorded for a user.

Imagine Sarah:
- April: clicks a "Free Trial" ad → signs up → we save THAT fbclid.
- May: clicks a "Holiday Sale" ad → already has an account → DB ignores the new fbclid.
- May: she upgrades to Pro tier.

The credit for that May purchase should go to the **April ad** that originally hooked her, not the May ad that just nudged a returning customer. That's "first-touch attribution".

(There are other models — "last-touch", "multi-touch" — but first-touch is simplest and works fine until you're spending big money across multiple channels.)

---

### Step 6 — The checkout moment and `meta_attribution` (the "sticky note")

When the user clicks "Pay", a critical thing happens: Stripe gives us a `payment_intent_id` (e.g. `pi_3Qxxxx`). **That ID is the only piece of context the future webhook will have.**

#### The hotel receptionist analogy

Imagine you're a hotel receptionist. A guest walks up and says "I want a room."
- You can see them clearly.
- You know what they look like (User-Agent).
- You know their name (user_id).
- You see a note in their hand from a referral agent (fbc).
- You see the taxi they arrived in (IP address).

You hand them the key to **Room 305**. They go upstairs.

**10 minutes later, the room service computer pings you:** *"Room 305 just ordered a $99 bottle of wine. Send a thank-you note to whoever referred them."*

Problem: you can't see the guest anymore. They're upstairs. The computer only told you "Room 305" — nothing else.

**Two options:**

- **Without `meta_attribution`:** you panic, scramble through guest records trying to figure out who Room 305 is.
- **With `meta_attribution`:** when you handed them the key 10 minutes ago, you also wrote a sticky note: *"Room 305 = Sarah, referred by IwAR_xK9..., arrived in taxi 1.2.3.4, wearing Mozilla/5.0..."* and stuck it on the wall. Now you just read the note.

#### Mapping the analogy back to code

| Hotel | Code |
|---|---|
| Hotel receptionist | Backend at checkout time |
| Guest | The user |
| Room 305 number | `pi_3Qxxxx` (Stripe payment intent ID) |
| Sticky note on the wall | `meta_attribution` row |
| Room service ping | Stripe webhook |

The frontend resolves the freshest possible data — `_fbc` (cookie or localStorage fallback), `_fbp` (cookie only), plus the request's IP and User-Agent on the server — and writes it to a `meta_attribution` row keyed by `pi_3Qxxxx`. When the webhook fires later with only "pi_3Qxxxx paid," we look up the row and have everything.

#### 💡 Clarification — why TWO tables? Isn't `user_attribution` enough?

They store **different snapshots, taken at different moments, for different purposes:**

| Table | When written | Contains | Missing | Purpose |
|---|---|---|---|---|
| `user_attribution` | Signup (once forever) | fbclid, UTMs, referer, landing URL | fbp, IP, UA | "Where did this PERSON originally come from?" |
| `meta_attribution` | Each checkout attempt | fbc, fbp, IP, UA | UTMs (not needed for CAPI) | "What's this CURRENT session look like?" |

The `fbclid` appears in both — that's the only overlap. But Meta wants **more than just fbclid**:

| Data | In `user_attribution`? | Why we need it fresh |
|---|---|---|
| `fbclid` | ✅ yes | Doesn't change — signup-time copy is fine |
| `fbp` (random browser ID) | ❌ no | Tied to current browser, must be live (only the Pixel can mint a new one) |
| `client_ip` | ❌ no | Tied to current network, must be live |
| `client_user_agent` | ❌ no | Tied to current device, must be live |

If we only had `user_attribution`, we'd send Meta a 3-week-old `fbp` from Sarah's iPhone while she's actually paying from her MacBook → "this session data doesn't match anything we know" → low Event Match Quality → mediocre attribution.

So:
- `meta_attribution` = **freshest possible snapshot**, taken the moment they pay (happy path).
- `user_attribution` = **long-term memory**, rescues us when `meta_attribution` is missing (Safari >7d, cross-device).

#### What if there's NO `fbc` at checkout?

Example: Sarah on iPhone Safari, signed up Monday, buys 10 days later. By checkout time:
- `_fbc` cookie → deleted by Safari ITP (24h limit).
- localStorage → wiped by Safari ITP (7-day limit).
- Frontend sends `fbc: null`.

Backend sees empty `fbc` → **does NOT write a `meta_attribution` row** (no point, no useful data). Stripe session still created normally — she can still pay.

Then the webhook fires: looks for `meta_attribution` → empty → falls back to `user_attribution`. That's the rescue path in Step 7.

---

### Step 7 — The CAPI fire, fallback tree, and the `event_id` dedup trick

The Stripe webhook arrives: *"pi_3Qxxxx paid $99."* In an async goroutine (so Meta's API latency can't timeout the webhook ACK to Stripe), we run this decision tree:

```
Does meta_attribution row exist for pi_3Qxxxx?
       │
   ┌───┴───┐
   YES     NO
   │       │
   │       ▼
   │   Does user_attribution have a fbclid?
   │       │
   │   ┌───┴───┐
   │   YES     NO
   │   │       │
   │   ▼       ▼
   │  Synthesize  SKIP CAPI
   │  fbc from    (genuinely organic — nothing to attribute)
   │  DB fbclid
   │   │
   ▼   ▼
Build payload → POST to Meta CAPI
```

Three terminal outcomes:

| Path | Triggered when | What we send |
|---|---|---|
| **Happy path** | User had `_fbc` at checkout → row exists | Fresh fbc + fbp + IP + UA from `meta_attribution` |
| **Rescue path** | No row, but user signed up with a fbclid | Synthesize fbc from `user_attribution.fbclid` + `landing_at` |
| **Skip** | No row AND no fbclid at signup either | Genuinely organic, don't fabricate anything |

#### What CAPI actually is

Just a `POST https://graph.facebook.com/v18.0/{PIXEL_ID}/events` from our backend, with a JSON body describing the event.

```
POST https://graph.facebook.com/v18.0/{PIXEL_ID}/events
Authorization: Bearer {ACCESS_TOKEN}
Body: { "data": [{ ...event details... }] }
```

**Server-to-server.** The user's browser is not involved. No JavaScript. Ad blockers can't touch it. Brave can't block it. Safari ITP doesn't apply. The only thing that can stop it is a missing internet connection on our server.

**This is the whole reason CAPI exists** — to bypass the fragile browser layer entirely.

#### PII hashing rule

Hash personal data with SHA-256 (after trim + lowercase). Leave machine data plain.

| Hash (SHA-256) | Send plain |
|---|---|
| `em` (email) | `fbc` |
| `ph` (phone — digits only) | `fbp` |
| `fn`, `ln` (first/last name) | `client_ip_address` |
| `country` | `client_user_agent` |
| `external_id` (your user UUID) | |

**Normalization is crucial:** `"Sarah@Example.com "` → trim → `"sarah@example.com"` → hash. Phone: digits only, no `+` / spaces / dashes. If we don't normalize, our hash won't match Meta's hash → match fails silently.

Why hash? Privacy + compliance. We never send Meta Sarah's literal email — we send a scrambled version. Meta runs the same hash on their side (since they know Sarah's email from her Facebook account). Hashes match → same person identified, without plain PII ever being transmitted.

#### The `event_id` deduplication trick

The browser-side Pixel ALSO fires a `Purchase` event when Sarah lands on the success page (assuming Pixel isn't blocked). So Meta could potentially receive **TWO purchase events for the same payment**:

```
1. From backend CAPI:    event_id = "pi_3Qxxxx"
2. From browser Pixel:   event_id = "pi_3Qxxxx"   ← same value!
```

When Meta sees two events with the same `event_id`, it goes *"these are the same purchase reported through two channels"* and counts it as ONE conversion.

**Without matching `event_id`:** 2× conversions in Ads Manager, broken ROAS.
**With matching `event_id`:** 1 conversion, correctly attributed.

That's why the success page does:

```ts
window.fbq('track', 'Purchase',
  { value: 99, currency: 'USD' },
  { eventID: 'pi_3Qxxxx' }    // ← MUST equal what backend sent to CAPI
);
```

We use the Stripe payment intent ID as `event_id` because:
- Stripe guarantees it's globally unique.
- Both the frontend (after Stripe redirect) and backend (in the webhook) can easily access it.
- If our webhook retries and fires CAPI twice, Meta sees the same `event_id` and dedupes.

---

### The complete picture

```
PHASE A  Ad click   →  Meta appends ?fbclid=...&utm_*=... to URL
PHASE B  Landing    →  Pixel writes _fbc, _fbp cookies (if not blocked)
                       Our JS writes localStorage.korsola_attribution (always works)
PHASE C  Signup     →  user_attribution row written (permanent, first-touch only)
PHASE D  Checkout   →  meta_attribution row written (per-session, freshest data)
PHASE E  Payment    →  Stripe webhook → backend (async goroutine)
                       Look up meta_attribution → fall back to user_attribution
                       If both empty, skip (organic)
                       Otherwise, build payload, POST to Meta CAPI
PHASE F  Meta side  →  Matches event to original click via fbc
                       Dedupes with browser-side Pixel via event_id
                       Updates Ads Manager ROAS ✅
```

**Six phases. Three storage layers (cookies → localStorage → DB). One fallback tree. One dedup trick.** That's the whole system.

Once this clicks, the rest of the guide is just typing — you know exactly why every file exists and what it's defending against.

---

## 2. Prerequisites — set up Meta side first

These are clicks in Meta's admin UIs. Do them once per product.

### 2a. Create the Meta Pixel

1. Go to **Meta Events Manager** → https://business.facebook.com/events_manager
2. Click **Connect Data Sources** → **Web** → **Meta Pixel** → **Connect**.
3. Name it (e.g. `{YOUR_DOMAIN} Pixel`) and enter your website URL.
4. Skip the "Set up with Partner" wizard — we install manually.
5. Copy the **Pixel ID** (numeric, 15-16 digits). This is `{PIXEL_ID}`.

### 2b. Generate a CAPI access token

1. In Events Manager, open the Pixel you just created.
2. **Settings** tab → scroll to **Conversions API** → **Generate access token**.
3. Copy the token. This is `{ACCESS_TOKEN}`. **Treat it like a password** — backend-only, never expose to the frontend.

### 2c. (Optional, dev only) Grab a Test Events code

1. In Events Manager, open your Pixel → **Test events** tab.
2. Copy the test code shown (`TEST12345` format). This is `{TEST_EVENT_CODE}`.
3. While this code is included in CAPI payloads, events appear in the Test Events tab **instead of** counting toward real ad attribution. Remove it before production.

### 2d. Verify domain (for iOS 14.5+ Aggregated Event Measurement)

1. **Business Settings** → **Brand Safety** → **Domains** → **Add `{YOUR_DOMAIN}`**.
2. Pick a verification method (DNS TXT record is simplest).
3. After verified, in Events Manager → **Aggregated Event Measurement** → rank `Purchase` as event #1 of 8 for your domain.

---

## 3. Environment variables

Add to your backend's env file (`.env`, `.env.production`, or your secret manager):

```bash
META_PIXEL_ID=123456789012345
META_ACCESS_TOKEN=EAAxxxxx...
META_TEST_EVENT_CODE=             # leave empty in prod; set TEST12345 in dev
META_API_VERSION=v18.0            # bump as Meta releases new versions
```

Add to your frontend's env (Vite: `.env`, Next: `.env.local`):

```bash
VITE_META_PIXEL_ID=123456789012345        # public — safe to expose
# or NEXT_PUBLIC_META_PIXEL_ID=...
```

**The CAPI access token is NEVER exposed to the frontend.** Only the Pixel ID is public.

---

## 4. Architecture: what lives where

```
  ┌────────────┐    ┌────────────┐    ┌─────────────────┐    ┌──────────────────┐
  │  COOKIES   │    │ localStore │    │ user_attribution│    │ meta_attribution │
  │ (Pixel)    │    │  (our JS)  │    │      (DB)       │    │       (DB)       │
  └────────────┘    └────────────┘    └─────────────────┘    └──────────────────┘
  written by Meta    written by us,    written at             written at
  Pixel on landing,  parallel &        signup (permanent      checkout time
  blocked if Pixel   independent of    first-touch)           (per session)
  is blocked         Pixel
```

| Layer | Written when | Keyed by | Survives | Role |
|---|---|---|---|---|
| Cookies (`_fbc`, `_fbp`) | Pixel script runs on landing | Browser session | ~90d (Safari: 24h/7d) | Primary identifier for CAPI |
| `localStorage.korsola_attribution` | Our JS runs on landing | Browser/origin | Until cleared / 7d in Safari ITP | Fallback when cookies blocked |
| `user_attribution` table | Account INSERT | `user_id` | Forever | First-touch backup for cross-device & >7d purchases |
| `meta_attribution` table | Checkout session create | `provider_session_id` | Forever | Authoritative `fbc`+`fbp`+IP+UA for THIS purchase |

---

## 5. Database migrations

Two tables. Postgres SQL — adapt types if you use MySQL/SQLite.

### 5a. `user_attribution` — first-touch, per-user

```sql
-- migrations/{N}_create_user_attribution.up.sql
CREATE TABLE user_attribution (
    user_id          UUID PRIMARY KEY REFERENCES {USERS_TABLE}(id) ON DELETE CASCADE,
    fbclid           TEXT,
    gclid            TEXT,
    ttclid           TEXT,
    utm_source       TEXT,
    utm_medium       TEXT,
    utm_campaign     TEXT,
    utm_content      TEXT,
    utm_term         TEXT,
    utm_id           TEXT,
    affiliate_ref    TEXT,
    landing_url      TEXT,
    landing_referer  TEXT,
    landing_at       TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_attribution_fbclid       ON user_attribution(fbclid)       WHERE fbclid       IS NOT NULL;
CREATE INDEX idx_user_attribution_utm_campaign ON user_attribution(utm_campaign) WHERE utm_campaign IS NOT NULL;
CREATE INDEX idx_user_attribution_affiliate    ON user_attribution(affiliate_ref) WHERE affiliate_ref IS NOT NULL;
```

```sql
-- migrations/{N}_create_user_attribution.down.sql
DROP TABLE IF EXISTS user_attribution;
```

### 5b. `meta_attribution` — per-checkout-session

```sql
-- migrations/{N+1}_create_meta_attribution.up.sql
CREATE TABLE meta_attribution (
    id                    BIGSERIAL PRIMARY KEY,
    provider              TEXT NOT NULL,                -- "stripe"
    provider_session_id   TEXT NOT NULL,                -- Stripe checkout session ID or payment intent ID
    user_id               UUID REFERENCES {USERS_TABLE}(id) ON DELETE SET NULL,
    fbc                   TEXT NOT NULL,
    fbp                   TEXT,
    client_ip_address     TEXT,
    client_user_agent     TEXT,
    sent_to_meta          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at               TIMESTAMPTZ,
    UNIQUE (provider, provider_session_id)
);

CREATE INDEX idx_meta_attribution_user_id ON meta_attribution(user_id);
```

```sql
-- migrations/{N+1}_create_meta_attribution.down.sql
DROP TABLE IF EXISTS meta_attribution;
```

Run with `migrate -database "$DATABASE_URL" -path db/migrations up` (or your equivalent).

---

## 6. Frontend implementation (React + TypeScript)

### 6a. Install the Meta Pixel snippet

Add this to your root HTML (`index.html` for Vite, `app/layout.tsx` for Next.js App Router, or `_document.tsx` for Pages Router). **Replace `{PIXEL_ID}`.**

```html
<!-- Meta Pixel base code -->
<script>
  !function(f,b,e,v,n,t,s)
  {if(f.fbq)return;n=f.fbq=function(){n.callMethod?
  n.callMethod.apply(n,arguments):n.queue.push(arguments)};
  if(!f._fbq)f._fbq=n;n.push=n;n.loaded=!0;n.version='2.0';
  n.queue=[];t=b.createElement(e);t.async=!0;
  t.src=v;s=b.getElementsByTagName(e)[0];
  s.parentNode.insertBefore(t,s)}(window, document,'script',
  'https://connect.facebook.net/en_US/fbevents.js');
  fbq('init', '{PIXEL_ID}');
  fbq('track', 'PageView');
</script>
<noscript>
  <img height="1" width="1" style="display:none"
    src="https://www.facebook.com/tr?id={PIXEL_ID}&ev=PageView&noscript=1"/>
</noscript>
```

This script writes the `_fbc` and `_fbp` cookies whenever the URL has `?fbclid=...`.

#### 💡 Clarification — the `_fbc` race condition (and the fix)

The Pixel snippet above downloads `fbevents.js` **asynchronously**. Meanwhile your `captureAttribution()` call (Section 6b) runs synchronously on app boot and strips `?fbclid=...` from the URL via `history.replaceState`. Race outcome on slow connections or instant CTA-click users:

```
t=0ms   page parses → Pixel snippet queues fbq('init')
t=5ms   React mounts → captureAttribution() strips fbclid from URL
t=200ms fbevents.js finishes downloading → fbq('init') runs → reads URL → no fbclid → no _fbc cookie written
```

Fix: write `_fbc` synchronously in the same root HTML, **before** `fbevents.js` loads. This block runs in <1ms:

```html
<script>
  (function () {
    var m = location.search.match(/[?&]fbclid=([^&]+)/);
    var fbclid = m && decodeURIComponent(m[1]);
    if (fbclid && !document.cookie.match(/(?:^|; )_fbc=/)) {
      var maxAge = 90 * 24 * 60 * 60; // 90 days
      document.cookie =
        '_fbc=fb.1.' + Date.now() + '.' + fbclid +
        '; path=/; max-age=' + maxAge + '; SameSite=Lax';
    }
  })();
</script>
```

Place this **above** the Pixel snippet. Brave/Safari ITP still wipe the cookie later — those cases are covered by the localStorage fallback in `getFbc()`.

### 6b. Attribution store — capture on landing

Create [{FRONTEND_APP_PATH}shared/stores/attribution.store.ts](src/shared/stores/attribution.store.ts):

```ts
// Captures all ad-click query params on landing and stores in localStorage.
// Runs independently of the Meta Pixel — so it works even when Pixel is blocked.

const STORAGE_KEY = 'korsola_attribution';

export interface AttributionData {
  source: 'meta' | 'affiliate' | 'organic';
  timestamp: number;
  fbclid?: string;
  gclid?: string;
  ttclid?: string;
  utm_source?: string;
  utm_medium?: string;
  utm_campaign?: string;
  utm_content?: string;
  utm_term?: string;
  utm_id?: string;
  affiliateId?: string;
  landing_url?: string;
  landing_referer?: string;
}

export function captureAttribution(): void {
  if (typeof window === 'undefined') return;

  const url = new URL(window.location.href);
  const p = url.searchParams;

  const fbclid = p.get('fbclid') || undefined;
  const gclid = p.get('gclid') || undefined;
  const ttclid = p.get('ttclid') || undefined;
  const affiliateId = p.get('ref') || undefined;

  // Bail if nothing tracking-related is present — don't overwrite existing data.
  if (!fbclid && !gclid && !ttclid && !affiliateId && !p.get('utm_source')) {
    return;
  }

  const source: AttributionData['source'] = fbclid
    ? 'meta'
    : affiliateId
      ? 'affiliate'
      : 'organic';

  const data: AttributionData = {
    source,
    timestamp: Date.now(),
    fbclid,
    gclid,
    ttclid,
    utm_source:   p.get('utm_source')   || undefined,
    utm_medium:   p.get('utm_medium')   || undefined,
    utm_campaign: p.get('utm_campaign') || undefined,
    utm_content:  p.get('utm_content')  || undefined,
    utm_term:     p.get('utm_term')     || undefined,
    utm_id:       p.get('utm_id')       || undefined,
    affiliateId,
    landing_url:     window.location.href,
    landing_referer: document.referrer || undefined,
  };

  localStorage.setItem(STORAGE_KEY, JSON.stringify(data));

  // Cosmetic only — clean the address bar. Data is already saved to localStorage.
  // Strip ONLY params we own. Each tracker strips only its own params:
  // `ref` belongs to the affiliate platform's snippet (it reads it on landing),
  // so we delete our params selectively instead of wiping the whole query string.
  const OWNED_PARAMS = [
    'fbclid', 'gclid', 'ttclid',
    'utm_source', 'utm_medium', 'utm_campaign',
    'utm_content', 'utm_term', 'utm_id', '_attr',
  ];
  OWNED_PARAMS.forEach((k) => p.delete(k));
  const qs = p.toString();
  const cleanUrl = `${url.origin}${url.pathname}${qs ? '?' + qs : ''}${url.hash}`;
  window.history.replaceState({}, '', cleanUrl);
}

export function getAttribution(): AttributionData | null {
  if (typeof window === 'undefined') return null;
  const raw = localStorage.getItem(STORAGE_KEY);
  return raw ? JSON.parse(raw) : null;
}

export function getFbc(): string | undefined {
  // 1st: read _fbc cookie
  const cookieFbc = readCookie('_fbc');
  if (cookieFbc) return cookieFbc;

  // 2nd: synthesize from localStorage
  const attr = getAttribution();
  if (attr?.fbclid && attr?.timestamp) {
    return `fb.1.${attr.timestamp}.${attr.fbclid}`;
  }

  return undefined;
}

export function getFbp(): string | undefined {
  // _fbp can ONLY come from the cookie — it's a random ID minted by the Pixel script.
  // If the cookie is missing, no fallback is possible.
  return readCookie('_fbp');
}

function readCookie(name: string): string | undefined {
  if (typeof document === 'undefined') return undefined;
  const match = document.cookie.match(new RegExp(`(^| )${name}=([^;]+)`));
  return match ? decodeURIComponent(match[2]) : undefined;
}
```

Call `captureAttribution()` once at app boot — in your root component's `useEffect`, or in `main.tsx` before `ReactDOM.render`:

```tsx
// main.tsx or App.tsx
import { captureAttribution } from './shared/stores/attribution.store';

captureAttribution();
```

### 6c. Signup — pass attribution to backend

In your signup form (`Signup.tsx`, `GoogleLogin.tsx`, or wherever you POST to `/auth/signup`):

```tsx
import { getAttribution } from '@/shared/stores/attribution.store';

async function handleSignup(email: string, password: string) {
  const attr = getAttribution();

  const body = {
    email,
    password,
    attribution: attr
      ? {
          fbclid:          attr.fbclid          ?? null,
          gclid:           attr.gclid           ?? null,
          ttclid:          attr.ttclid          ?? null,
          utm_source:      attr.utm_source      ?? null,
          utm_medium:      attr.utm_medium      ?? null,
          utm_campaign:    attr.utm_campaign    ?? null,
          utm_content:     attr.utm_content     ?? null,
          utm_term:        attr.utm_term        ?? null,
          utm_id:          attr.utm_id          ?? null,
          affiliate_ref:   attr.affiliateId     ?? null,
          landing_url:     attr.landing_url     ?? null,
          landing_referer: attr.landing_referer ?? null,
          landing_at:      new Date(attr.timestamp).toISOString(),
        }
      : undefined,
  };

  await fetch('{API_BASE}/auth/signup', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}
```

For Google OAuth, do the same after the OAuth callback returns — POST the attribution alongside the ID token to `/auth/google`.

### 6d. Checkout — resolve `fbc` and POST

In your checkout button component (e.g. `TierCard.tsx` / `PricingCard.tsx`):

```tsx
import { getFbc, getFbp, getAttribution } from '@/shared/stores/attribution.store';

async function handleCheckout(tierId: string) {
  const fbc = getFbc();
  const fbp = getFbp();
  const attr = getAttribution();

  const body = {
    tier_id:     tierId,
    fbc:         fbc ?? null,
    fbp:         fbp ?? null,
    landing_url: attr?.landing_url ?? null,
  };

  const res = await fetch('{API_BASE}/checkout/session', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'include',
    body: JSON.stringify(body),
  });

  const { checkout_url } = await res.json();
  window.location.href = checkout_url;
}
```

**Browser-side Purchase event** (fires on the success page after Stripe redirects back):

```tsx
// pages/checkout/success.tsx or wherever your post-payment page is
import { useEffect } from 'react';

declare global {
  interface Window { fbq?: (...args: unknown[]) => void }
}

export default function CheckoutSuccess({ eventId, value, currency }: {
  eventId: string; value: number; currency: string;
}) {
  useEffect(() => {
    window.fbq?.('track', 'Purchase',
      { value, currency },
      { eventID: eventId }   // MUST match the event_id the backend sends to CAPI
    );
  }, [eventId, value, currency]);

  return <div>Payment successful</div>;
}
```

`eventId` must equal the Stripe `payment_intent.id` (or your chosen idempotency key) — same value the backend uses when firing CAPI. This is how Meta dedupes the two channels.

#### 💡 Clarification — keep `value` in sync between Pixel and CAPI

`event_id` dedupes the two events, but Meta also requires their **`value` and `currency`** to match — otherwise it accepts the first one received and silently drops the second. Mismatches happen any time the customer pays a different amount than your sticker price:

| Scenario | List price | Actual charge | What to send |
|---|---|---|---|
| Coupon (e.g. 30% off first month) | $97 | $67.90 | Both fire **$67.90** |
| Top-up | depends on tier | actual tier price | Both fire actual price |
| Paid trial ($1 today, $137 day-3) | $138 committed | $1 charged at checkout | Both fire **$138** (the committed value, not the trial fee) |

The cleanest pattern: on the **backend**, when creating the Stripe Checkout Session, append the expected charge to the `success_url`:

```go
SuccessURL: "https://{YOUR_DOMAIN}/checkout/success?session_id={CHECKOUT_SESSION_ID}&amount_cents=6790&currency=usd"
```

The browser success page reads those params and fires Pixel with them:

```ts
const params = new URLSearchParams(window.location.search);
window.fbq?.('track', 'Purchase',
  { value: Number(params.get('amount_cents')) / 100, currency: params.get('currency') },
  { eventID: params.get('session_id') }
);
```

Backend CAPI fires with the same numbers from its own source of truth. Both channels agree; Meta dedupes cleanly.

---

## 7. Backend implementation (Go)

### 7a. Signup handler — persist `user_attribution`

In your auth service (e.g. [{BACKEND_APP_PATH}auth/service.go](internal/auth/service.go)):

```go
type AttributionInput struct {
    Fbclid         *string `json:"fbclid"`
    Gclid          *string `json:"gclid"`
    Ttclid         *string `json:"ttclid"`
    UtmSource      *string `json:"utm_source"`
    UtmMedium      *string `json:"utm_medium"`
    UtmCampaign    *string `json:"utm_campaign"`
    UtmContent     *string `json:"utm_content"`
    UtmTerm        *string `json:"utm_term"`
    UtmID          *string `json:"utm_id"`
    AffiliateRef   *string `json:"affiliate_ref"`
    LandingURL     *string `json:"landing_url"`
    LandingReferer *string `json:"landing_referer"`
    LandingAt      time.Time `json:"landing_at"`
}

type SignupRequest struct {
    Email       string            `json:"email"`
    Password    string            `json:"password"`
    Attribution *AttributionInput `json:"attribution"`
}

func (s *AuthService) Signup(ctx context.Context, req SignupRequest) (*User, error) {
    user, err := s.createUser(ctx, req.Email, req.Password)
    if err != nil {
        return nil, err
    }

    // Fire-and-forget — signup must succeed even if attribution write fails.
    if req.Attribution != nil {
        go func() {
            ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
            defer cancel()
            if err := s.repo.InsertUserAttribution(ctx, user.ID, req.Attribution); err != nil {
                log.Printf("user_attribution insert failed user_id=%s err=%v", user.ID, err)
            }
        }()
    }

    return user, nil
}
```

Repository method (DB-enforced first-touch via `ON CONFLICT DO NOTHING`):

```go
func (r *Repo) InsertUserAttribution(ctx context.Context, userID uuid.UUID, a *AttributionInput) error {
    _, err := r.db.ExecContext(ctx, `
        INSERT INTO user_attribution (
            user_id, fbclid, gclid, ttclid,
            utm_source, utm_medium, utm_campaign, utm_content, utm_term, utm_id,
            affiliate_ref, landing_url, landing_referer, landing_at
        ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
        ON CONFLICT (user_id) DO NOTHING
    `, userID,
        a.Fbclid, a.Gclid, a.Ttclid,
        a.UtmSource, a.UtmMedium, a.UtmCampaign, a.UtmContent, a.UtmTerm, a.UtmID,
        a.AffiliateRef, a.LandingURL, a.LandingReferer, a.LandingAt,
    )
    return err
}
```

### 7b. Checkout handler — create Stripe session + write `meta_attribution`

```go
type CheckoutRequest struct {
    TierID     uuid.UUID `json:"tier_id"`
    Fbc        *string   `json:"fbc"`
    Fbp        *string   `json:"fbp"`
    LandingURL *string   `json:"landing_url"`
}

func (s *PaymentService) CreateCheckoutSession(c *gin.Context, userID uuid.UUID, req CheckoutRequest) (string, error) {
    tier, err := s.repo.GetTier(c.Request.Context(), req.TierID)
    if err != nil { return "", err }

    // 1. Create the Stripe Checkout Session.
    params := &stripe.CheckoutSessionParams{
        Mode:               stripe.String(string(stripe.CheckoutSessionModePayment)),
        SuccessURL:         stripe.String("https://{YOUR_DOMAIN}/checkout/success?session_id={CHECKOUT_SESSION_ID}"),
        CancelURL:          stripe.String("https://{YOUR_DOMAIN}/checkout/cancel"),
        ClientReferenceID:  stripe.String(userID.String()),
        LineItems: []*stripe.CheckoutSessionLineItemParams{{
            Price:    stripe.String(tier.StripePriceID),
            Quantity: stripe.Int64(1),
        }},
        PaymentIntentData: &stripe.CheckoutSessionPaymentIntentDataParams{
            Metadata: map[string]string{
                "user_id": userID.String(),
                "tier_id": tier.ID.String(),
            },
        },
    }
    session, err := s.stripe.CheckoutSessions.New(params)
    if err != nil { return "", err }

    // 2. If fbc reached us, persist meta_attribution.
    if req.Fbc != nil && *req.Fbc != "" {
        clientIP := c.ClientIP()                      // honors X-Forwarded-For
        clientUA := c.Request.UserAgent()

        // Use the PaymentIntent ID (created with the session) as the dedup key.
        // Stripe attaches it as session.PaymentIntent.
        var piID string
        if session.PaymentIntent != nil {
            piID = session.PaymentIntent.ID
        }
        if piID == "" {
            piID = session.ID   // fallback if PI not yet expanded
        }

        if err := s.repo.InsertMetaAttribution(c.Request.Context(), &MetaAttributionInput{
            Provider:          "stripe",
            ProviderSessionID: piID,
            UserID:            userID,
            Fbc:               *req.Fbc,
            Fbp:               req.Fbp,
            ClientIPAddress:   clientIP,
            ClientUserAgent:   clientUA,
        }); err != nil {
            log.Printf("meta_attribution insert failed pi=%s err=%v", piID, err)
            // Non-fatal — checkout proceeds.
        }
    }

    return session.URL, nil
}
```

### 7c. Stripe webhook — verify, process, then async CAPI fire

```go
func (s *PaymentService) HandleStripeWebhook(c *gin.Context) {
    payload, err := io.ReadAll(c.Request.Body)
    if err != nil { c.AbortWithStatus(400); return }

    sigHeader := c.GetHeader("Stripe-Signature")
    event, err := webhook.ConstructEvent(payload, sigHeader, s.stripeWebhookSecret)
    if err != nil { c.AbortWithStatus(400); return }

    switch event.Type {
    case "payment_intent.succeeded":
        var pi stripe.PaymentIntent
        if err := json.Unmarshal(event.Data.Raw, &pi); err != nil {
            c.AbortWithStatus(400); return
        }

        // Process the payment synchronously (activate subscription, send email, etc.)
        if err := s.processPayment(c.Request.Context(), &pi); err != nil {
            log.Printf("processPayment failed pi=%s err=%v", pi.ID, err)
            c.AbortWithStatus(500); return
        }

        // Fire Meta CAPI async — Meta latency must not block the webhook ACK.
        go s.fireMetaCAPIForPayment(pi.ID)
    }

    c.Status(200)
}
```

### 7d. CAPI fire — lookup, fallback, build payload, POST

[{BACKEND_APP_PATH}payment/meta_capi.go](internal/payment/meta_capi.go):

```go
package payment

import (
    "bytes"
    "context"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "fmt"
    "io"
    "log"
    "net/http"
    "os"
    "strings"
    "time"
)

type capiEvent struct {
    EventName    string                 `json:"event_name"`
    EventTime    int64                  `json:"event_time"`
    EventID      string                 `json:"event_id"`
    ActionSource string                 `json:"action_source"`
    UserData     map[string]interface{} `json:"user_data"`
    CustomData   map[string]interface{} `json:"custom_data"`
}

type capiPayload struct {
    Data          []capiEvent `json:"data"`
    TestEventCode string      `json:"test_event_code,omitempty"`
}

func (s *PaymentService) fireMetaCAPIForPayment(paymentIntentID string) {
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    // 1. Load the payment (for value, currency, user_id).
    payment, err := s.repo.GetPaymentByProviderID(ctx, "stripe", paymentIntentID)
    if err != nil {
        log.Printf("component=meta_capi pi=%s error=payment_not_found", paymentIntentID)
        return
    }

    // 2. Look up meta_attribution.
    meta, err := s.repo.GetMetaAttribution(ctx, "stripe", paymentIntentID)
    fbcSource := "meta_attribution"

    var fbc, fbp, clientIP, clientUA string

    if err == nil && meta != nil {
        fbc, fbp = meta.Fbc, derefString(meta.Fbp)
        clientIP, clientUA = derefString(meta.ClientIPAddress), derefString(meta.ClientUserAgent)
    } else {
        // 3. Fallback: synthesize fbc from user_attribution.
        userAttr, uerr := s.repo.GetUserAttribution(ctx, payment.UserID)
        if uerr != nil || userAttr == nil || userAttr.Fbclid == nil || *userAttr.Fbclid == "" {
            log.Printf("component=meta_capi pi=%s user_id=%s status=skipped reason=no_fbclid",
                paymentIntentID, payment.UserID)
            return
        }
        fbc = fmt.Sprintf("fb.1.%d.%s", userAttr.LandingAt.UnixMilli(), *userAttr.Fbclid)
        fbcSource = "user_attribution_fallback"
    }

    // 4. Load user PII.
    user, err := s.repo.GetUser(ctx, payment.UserID)
    if err != nil {
        log.Printf("component=meta_capi pi=%s error=user_not_found", paymentIntentID)
        return
    }

    // 5. Build payload.
    userData := map[string]interface{}{
        "em":          hashSHA256(strings.ToLower(strings.TrimSpace(user.Email))),
        "external_id": hashSHA256(user.ID.String()),
        "fbc":         fbc,
    }
    if user.Phone != nil       { userData["ph"]      = hashSHA256(normalizePhone(*user.Phone)) }
    if user.FirstName != nil   { userData["fn"]      = hashSHA256(strings.ToLower(*user.FirstName)) }
    if user.LastName != nil    { userData["ln"]      = hashSHA256(strings.ToLower(*user.LastName)) }
    if user.Country != nil     { userData["country"] = hashSHA256(strings.ToLower(*user.Country)) }
    if fbp != ""               { userData["fbp"]                = fbp }
    if clientIP != ""          { userData["client_ip_address"]  = clientIP }
    if clientUA != ""          { userData["client_user_agent"]  = clientUA }

    payload := capiPayload{
        Data: []capiEvent{{
            EventName:    "Purchase",
            EventTime:    time.Now().Unix(),
            EventID:      paymentIntentID,    // shared with browser-side Pixel for dedup
            ActionSource: "website",
            UserData:     userData,
            CustomData: map[string]interface{}{
                "value":    payment.AmountUSD,
                "currency": payment.Currency,
            },
        }},
        TestEventCode: os.Getenv("META_TEST_EVENT_CODE"),
    }

    // 6. POST to Meta.
    body, _ := json.Marshal(payload)
    url := fmt.Sprintf("https://graph.facebook.com/%s/%s/events",
        os.Getenv("META_API_VERSION"), os.Getenv("META_PIXEL_ID"))

    req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
    req.Header.Set("Authorization", "Bearer "+os.Getenv("META_ACCESS_TOKEN"))
    req.Header.Set("Content-Type", "application/json")

    resp, err := http.DefaultClient.Do(req)
    if err != nil {
        log.Printf("component=meta_capi pi=%s status=http_error err=%v", paymentIntentID, err)
        return
    }
    defer resp.Body.Close()
    respBody, _ := io.ReadAll(resp.Body)

    if resp.StatusCode >= 300 {
        log.Printf("component=meta_capi pi=%s status=meta_error http=%d body=%s",
            paymentIntentID, resp.StatusCode, string(respBody))
        return
    }

    // 7. Mark sent — only if we used the meta_attribution path. On fallback,
    //    no row exists to mark; Meta's own event_id dedup handles retries.
    if fbcSource == "meta_attribution" {
        _ = s.repo.MarkMetaAttributionSent(ctx, "stripe", paymentIntentID)
    }

    log.Printf("component=meta_capi pi=%s event_id=%s fbc_source=%s status=ok",
        paymentIntentID, paymentIntentID, fbcSource)
}

func hashSHA256(s string) string {
    h := sha256.Sum256([]byte(s))
    return hex.EncodeToString(h[:])
}

func normalizePhone(p string) string {
    // Strip everything except digits, lowercase.
    var b strings.Builder
    for _, r := range p {
        if r >= '0' && r <= '9' { b.WriteRune(r) }
    }
    return b.String()
}

func derefString(p *string) string { if p == nil { return "" }; return *p }
```

Repository helpers you'll need (sketch — adapt to your sqlc/ORM):

```go
func (r *Repo) GetMetaAttribution(ctx context.Context, provider, sessionID string) (*MetaAttribution, error)
func (r *Repo) GetUserAttribution(ctx context.Context, userID uuid.UUID) (*UserAttribution, error)
func (r *Repo) MarkMetaAttributionSent(ctx context.Context, provider, sessionID string) error
```

---

## 8. Payload reference

### 8a. Frontend → `POST {API_BASE}/auth/signup`

```json
{
  "email": "user@example.com",
  "password": "...",
  "attribution": {
    "fbclid":          "IwAR_xxx",
    "gclid":           null,
    "ttclid":          null,
    "utm_source":      "fb",
    "utm_medium":      "paid",
    "utm_campaign":    "120244355206720272",
    "utm_content":     "120244355206690272",
    "utm_term":        "120244355206700272",
    "utm_id":          "120244355206720272",
    "affiliate_ref":   "REFCODE-123",
    "landing_url":     "https://{YOUR_DOMAIN}/?fbclid=...",
    "landing_referer": "https://facebook.com/",
    "landing_at":      "2026-04-19T10:00:00Z"
  }
}
```

Omit `attribution` entirely for organic sign-ups.

### 8b. Frontend → `POST {API_BASE}/checkout/session`

```json
{
  "tier_id":     "550e8400-e29b-41d4-a716-446655440000",
  "fbc":         "fb.1.1745220000000.IwAR_xxx",
  "fbp":         "fb.1.1745220000000.1234567890",
  "landing_url": "https://{YOUR_DOMAIN}/?fbclid=..."
}
```

**Resolution priority for each field:**

| Field | Source priority |
|---|---|
| `fbc` | **1st:** `_fbc` cookie → **2nd:** synthesized as `fb.1.{localStorage.timestamp}.{localStorage.fbclid}` → **else:** `null` |
| `fbp` | `_fbp` cookie only — **no fallback possible** (random browser ID, only Pixel can mint it) |
| `landing_url` | `localStorage.landing_url` |

### 8c. Backend → Meta Conversions API

```json
{
  "data": [{
    "event_name":    "Purchase",
    "event_time":    1745220500,
    "event_id":      "pi_3Qxxxx",
    "action_source": "website",
    "user_data": {
      "em":                "<sha256(lowercased email)>",
      "ph":                "<sha256(digits-only phone)>",
      "fn":                "<sha256(lowercased first_name)>",
      "ln":                "<sha256(lowercased last_name)>",
      "country":           "<sha256(lowercased country code)>",
      "external_id":       "<sha256(user_id)>",
      "fbc":               "fb.1.{ts}.IwAR_xxx",
      "fbp":               "fb.1.{ts}.12345",
      "client_ip_address": "1.2.3.4",
      "client_user_agent": "Mozilla/5.0..."
    },
    "custom_data": {
      "value":    99.99,
      "currency": "USD"
    }
  }],
  "test_event_code": "TEST12345"
}
```

`test_event_code` is dev-only — omit in production.

---

## 9. Webhook fallback decision tree

```
payment_intent.succeeded webhook
         │
         ▼
meta_attribution row exists for payment_intent_id?
         │
   ┌─────┴─────┐
   YES         NO
   │           │
   │           ▼
   │    user_attribution.fbclid populated?
   │           │
   │     ┌─────┴─────┐
   │     YES         NO
   │     │           │
   │     ▼           ▼
   │   synthesize   skip —
   │   fbc from     organic
   │   DB fbclid    purchase
   │   + landing_at
   │     │
   ▼     ▼
use fbc → build Purchase event → POST to Meta CAPI
```

Log line distinguishes the two success paths: `fbc_source=meta_attribution` vs `fbc_source=user_attribution_fallback`. Grep either in prod logs to measure how often the fallback saves a conversion.

---

## 10. Coverage matrix

| User scenario | CAPI fires? | Source of `fbc` |
|---|---|---|
| Normal Chrome, no blockers | ✅ | `_fbc` cookie → `meta_attribution` |
| iOS Safari, same-day purchase | ✅ | localStorage synthesis → `meta_attribution` |
| iOS Safari, purchase > 7 days after landing | ✅ | `user_attribution` fallback |
| Ad-blocker (Chrome + uBlock), same-day | ✅ | localStorage synthesis → `meta_attribution` |
| Cross-device (land on mobile, buy on desktop) | ✅ | `user_attribution` fallback |
| Brave | ❌ (click-level) / ✅ (UTM-level) | No `fbclid` to work with — see Section 13 |
| Organic / direct | correctly unattributed | — |

---

## 11. Rules & guardrails

| Rule | Why |
|---|---|
| **Never fabricate `_fbc`** from thin air | Only synthesize when a real `fbclid` was captured. Meta penalizes fabricated values — Event Match Quality (EMQ) drops and events get filtered out silently. |
| **First-touch only** on `user_attribution` | DB-enforced via `ON CONFLICT DO NOTHING`. Re-login or return-visit must not overwrite. |
| **Additive signals, never subtractive** | Every field you send today keeps going. Don't drop `fbp`, `IP`, `UA`, hashed PII when adding something new. |
| **Use `c.ClientIP()`, not `RemoteAddr`** | Respects `X-Forwarded-For` from Cloudflare / ALB / any proxy. Raw `RemoteAddr` is the proxy's IP, not the user's. |
| **Shared `event_id` Pixel ↔ CAPI** | Both channels must emit the SAME `event_id` (use the Stripe `payment_intent.id`) so Meta dedupes to one Purchase. |
| **Hash PII, leave machine data plain** | SHA-256 (hex): `em`, `ph`, `fn`, `ln`, `country`, `db`, `external_id`. Plain text: `fbc`, `fbp`, `client_ip_address`, `client_user_agent`. |
| **Trim & lowercase before hashing** | `Email@Example.com ` → `email@example.com` → hash. Phone: digits only, no `+` / spaces / dashes. |
| **Never expose CAPI access token to the frontend** | Backend env var only. Frontend gets the Pixel ID (public). |

---

## 12. Verification & debugging

### 12a. End-to-end test in dev

1. Set `META_TEST_EVENT_CODE=TEST12345` in your backend env.
2. Open Events Manager → your Pixel → **Test Events** tab.
3. In a clean browser, visit: `https://{YOUR_DOMAIN}/?fbclid=TEST_FBCLID_123&utm_source=fb&utm_campaign=test`
4. Sign up, then complete a checkout (use Stripe test card `4242 4242 4242 4242`).
5. Within ~30 seconds, you should see:
   - A `PageView` event from the browser Pixel.
   - A `Purchase` event from your backend CAPI (look for "Server" tag).
   - Both with the same `event_id` — meaning Meta dedupes correctly.
6. **Remove `META_TEST_EVENT_CODE` before deploying to prod.**

### 12b. Logs to grep

| Symptom | Grep for | What it means |
|---|---|---|
| No CAPI event for a paying user | `component=meta_capi pi=<intent_id>` | If silent, no ad-click signal reached us at any layer |
| Want to see fallback kick in | `fbc_source=user_attribution_fallback` | Signup-time DB saved a conversion after cookie + localStorage both expired |
| Event fired but Meta says "unattributed" | Inspect the `user_data` block — are `em`, `ph`, `external_id` all being sent? | Low EMQ — add more hashed PII fields |
| Duplicate Purchase counts in Ads Manager | Compare `event_id` across browser Pixel and backend CAPI | Both must share `event_id` for Meta to dedupe |
| `meta_attribution` row missing for a paid user | Check frontend console — was `fbc` resolved at checkout? | Cookie + localStorage both empty → expected behavior (fallback handles it) |

### 12c. Event Match Quality (EMQ)

In Events Manager → your Pixel → **Overview** → **Event Match Quality**. Target: **7.0+ out of 10**. Each additional hashed user-data field raises EMQ. If yours drops below 6.0, you're likely missing `ph`, `fn`/`ln`, or `external_id`.

---

## 13. Known limits

### The Brave / privacy-browser blind spot

Brave (and some configurations of Firefox + uBlock) strip `fbclid` from the URL before any JavaScript runs. Same ad click:

| Browser | Landing URL |
|---|---|
| Chrome | `?fbclid=IwY2xj...&ref=REFCODE-123&utm_source=fb&utm_campaign=…` |
| Brave  | `?ref=REFCODE-123&utm_source=fb&utm_campaign=…` (no `fbclid`) |

- **Click-level Meta attribution: impossible for Brave.** Nothing to hash into `fbc`.
- **Source attribution: works fine.** UTMs + affiliate `ref=` survive, so internal ROAS by campaign / creative / affiliate stays correct. Only Meta's own dashboard can't credit the click.
- Industry-wide unfixable — no ad network has a solution for browsers that strip click IDs.

### Do-not-enable list

| Feature | Why not |
|---|---|
| **Any platform's "native Meta Pixel" auto-injection** (Whop, Shopify apps, Webflow native, etc.) | They fire events without your `event_id`, so Meta can't dedupe against your CAPI → double-counted purchases. Keep attribution backend-controlled. |
| **Server-side proxying of `fbevents.js`** via a first-party subdomain (e.g. `px.{YOUR_DOMAIN}`) | Larger scope — TLS cert, CORS, infra. Only worth it if your EMQ plateaus below 7.0 with no other levers left. |
| **Multi-touch attribution** | First-touch via `user_attribution` is sufficient for most ad-spend scales. Revisit only when running multiple ad channels (Meta + Google + TikTok) at high spend and needing fractional credit. |

---

## 14. Implementation checklist (for the AI agent or developer)

Tick each as you go:

- [ ] **Section 2**: Pixel created, CAPI access token generated, domain verified, Purchase ranked #1 in Aggregated Event Measurement.
- [ ] **Section 3**: Env vars added to backend (`META_PIXEL_ID`, `META_ACCESS_TOKEN`, `META_API_VERSION`) and frontend (`VITE_META_PIXEL_ID` / equivalent).
- [ ] **Section 5**: Both migrations run successfully — `user_attribution` and `meta_attribution` tables exist.
- [ ] **Section 6a**: Pixel base script in root HTML; verified `_fbp` cookie appears on any visit, `_fbc` appears when `?fbclid=...` is in URL.
- [ ] **Section 6b**: `attribution.store.ts` created, `captureAttribution()` called at app boot, `localStorage.korsola_attribution` appears when landing with tracking params.
- [ ] **Section 6c**: Signup form sends `attribution` block, backend writes `user_attribution` row.
- [ ] **Section 6d**: Checkout sends `fbc` + `fbp`, backend writes `meta_attribution` row. Success page fires browser-side Pixel `Purchase` with matching `eventID`.
- [ ] **Section 7c+d**: Stripe webhook receives `payment_intent.succeeded`, async goroutine fires CAPI, structured log line emitted.
- [ ] **Section 12a**: Dev test event appears in Meta Events Manager Test Events tab with both server + browser events deduped.
- [ ] `META_TEST_EVENT_CODE` removed before production deploy.
- [ ] EMQ ≥ 7.0 visible in Events Manager after first few real events.
