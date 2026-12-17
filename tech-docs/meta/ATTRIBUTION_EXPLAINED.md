# How a Click Gets Credited — Explained

When a customer buys something on a brand's site, we need to decide who gets the commission. This doc explains, in plain language, how that decision is made — and **why** the rules are the way they are.

Read this before changing anything in `tracker.js` or the click endpoint. The rules look small but each one is there for a real reason.

We'll follow **Alice** (a customer), **Vishal** (an affiliate), and **Korsola** (a brand) through real situations.

---

## The fundamental question

Alice ends up on `korsola.com` and buys a subscription. The brand pays a commission. Who do we pay it to?

There are only three real answers:

- **Nobody** — she found the site on her own. *Organic.*
- **An affiliate** — she came through Vishal's link/code. *Affiliate.*
- **A paid ad** — she clicked a Meta/Google/TikTok ad. *Paid.*

The whole system exists to answer this one question correctly, even when it's not obvious.

---

## Step 1 — Read the clues in the URL

Different channels leave different fingerprints in the URL Alice lands on:

| How Alice got there | What the URL looks like | Fingerprint |
|---|---|---|
| Typed `korsola.com` herself | `korsola.com/` | nothing |
| Pasted Vishal's link straight into the browser | `korsola.com/?ref=vishal-x42` | `ref` |
| Clicked Vishal's TikTok link | `korsola.com/?ref=vishal-x42` | `ref` |
| Clicked a Meta ad | `korsola.com/?fbclid=AbCdEf123` | `fbclid` |
| Clicked a Google ad | `korsola.com/?gclid=Cj0KCQjw...` | `gclid` |
| Clicked a TikTok ad | `korsola.com/?ttclid=E.C.P_...` | `ttclid` |
| Email campaign click | `korsola.com/?utm_source=newsletter` | `utm_source` |

**A note on the affiliate link:** what actually rides along in the URL depends on *how* Alice opened it. Paste the link straight into the browser → it arrives clean, just `?ref=vishal-x42`. Click it *through* a platform → that platform may staple its own params on. TikTok and Google only add their click IDs (`ttclid`, `gclid`) on **paid ads**, so an organic affiliate click stays clean. Meta is the exception — it appends `fbclid` to *every* outbound click from Instagram/Facebook, organic or not (see Step 2).

The brand has our snippet (`tracker.js`) installed on every page. It reads the URL the moment Alice lands and looks for these fingerprints.

**Why we capture all of them, not just `ref`:** Even when there's no affiliate involved, knowing where Alice came from is valuable. We use the paid ad fingerprints later for whitelist analytics ("which of my videos are running as paid ads?") and for measuring campaign performance.

---

## Step 2 — Pick a source

What if there's more than one fingerprint? Real example: Aura runs a Meta ad **using Vishal's whitelisted video**. The URL has both:

```
korsola.com/?ref=vishal-x42&fbclid=AbCdEf123
```

Now what? The rule:

```
1. paid       (if fbclid OR gclid OR ttclid OR utm_source is present)
2. affiliate  (if only ref is present)
3. organic    (if nothing is present)
```

In our example: **`source = "paid"`** because the paid ad money actually drove the click. Vishal isn't ignored — he still gets paid through the **whitelist program** (a separate income stream), just not through the organic affiliate commission.

**Why paid wins over affiliate:** When ad money is in play, somebody paid for that click. That spend has to be tracked accurately for the whitelist payout math. The organic affiliate commission is for clicks where the creator's reach alone drove the customer.

---

## Step 3 — The first-touch lock (the important one)

Customers rarely buy on the first visit. Here's a realistic Alice journey.

### Monday — Alice discovers Korsola through Vishal

Alice scrolls TikTok at lunch. She sees Vishal's video about Korsola. Curious, she taps "link in bio". She lands on:

```
korsola.com/?ref=vishal-x42
```

The snippet runs. It sees `ref`, no paid fingerprints. It saves:

```
source = "affiliate", ref = "vishal-x42"
```

Alice browses for 2 minutes. Doesn't buy. Closes the tab.

### Thursday — Alice sees a Meta ad and finally buys

Three days later, Alice is on Instagram. Her feed shows a Korsola ad (Aura runs lots of these). She clicks it. She lands on:

```
korsola.com/?fbclid=AbCdEf123
```

This time she buys.

### Who should get the commission?

Two ways to decide:

| Approach | Who gets paid | Why |
|---|---|---|
| **Last-touch** | the Meta ad | "the most recent click that led to the sale" |
| **First-touch** | **Vishal** | "the person who originally introduced her" |

**Aura uses first-touch.** Here's why:

Aura's whole business model is **creators introducing new audiences to brands**. If Vishal didn't get credit just because Alice eventually came back via an ad, **no creator would have a reason to post**. The first-touch rule is the financial guarantee that the discoverer gets paid.

### How the lock actually works

When Alice arrives on Thursday, the snippet doesn't blindly overwrite Monday's data. It checks:

```
Is something already stored?         → yes, from Monday
Is the stored one non-organic?       → yes, it's "affiliate"
→ KEEP it. Don't overwrite.
```

So Vishal's `ref = "vishal-x42"` stays in place. When Alice buys 30 seconds later, the commission goes to Vishal.

### When the lock does NOT kick in

The lock only protects **non-organic** sources. If Alice's first visit had been organic (just typed the URL, no fingerprints), then Thursday's Meta ad WOULD overwrite the empty organic record. That's correct — you can't claim "first-touch" if the first touch wasn't actually attributable to anyone.

---

## Step 4 — Save the data in two places

Once we've decided what to store, the snippet writes it in **two places**:

| Where | What it holds | Lifetime |
|---|---|---|
| Cookie `_aura_ref` | the affiliate code (just the string `vishal-x42`) | 30 days |
| localStorage `_aura_attribution` | full JSON: `source`, `ref`, `fbclid`, `gclid`, `ttclid`, `utm_*`, landing URL, referrer, timestamp | until cleared (Safari may cap at ~7 days) |

### Why a cookie at all

The cookie has one superpower the localStorage doesn't have: **the browser sends it with every web request automatically.**

When Alice clicks "Buy" on Thursday, her browser sends:

```
POST /checkout HTTP/1.1
Host: korsola.com
Cookie: _aura_ref=vishal-x42
```

Korsola's backend just reads the `Cookie:` header. **No JavaScript involved.** No snippet that might fail. The backend grabs `vishal-x42` and sends it to us along with the conversion.

This is by far the most reliable way to get the affiliate code at checkout. That's why it exists.

### Why localStorage too

The cookie has real limits:

- **It's tiny** (~4KB max). It can hold the affiliate code but not the whole attribution context (fbclid, utm_*, timestamps, landing URL, etc.).
- **Privacy extensions clear cookies aggressively.** uBlock Origin, Brave Shields, Ghostery — they all kill cookies they think are tracking.
- **Safari's ITP** can cap cookies set on tracker-classified visits to 7 days, even if you asked for 30.

So we use localStorage as a backup for the affiliate code **AND** as the home for everything that doesn't fit in the cookie.

### Redundancy in practice

Imagine on Thursday, Alice has uBlock Origin installed. The cookie is gone:

```
Cookie _aura_ref          → missing ❌
localStorage attribution  → {source: "affiliate", ref: "vishal-x42", ...} ✅
```

Korsola's checkout page can recover the affiliate code by calling our snippet's helper:

```js
const ref = AuraTracker.ref();
// reads the cookie if present, otherwise reads localStorage
```

Found it in localStorage → Korsola sends `vishal-x42` to us anyway. **Vishal still gets credit.**

If both are gone (Alice cleared site data), we accept the loss. We can't credit attribution we no longer have.

---

## Step 5 — Report the click to Aura

After saving locally, the snippet also POSTs the click to our backend so we can record it in `referral_clicks` for analytics.

It only fires this POST **when `ref` is in the current URL**. Why?

Without that check, the snippet would log a click **every time Alice loads any page on korsola.com** for the next 30 days. We'd have an inflated click count and no way to tell real clicks from page navigations.

By gating on "current URL has ?ref=", a click is only logged on the actual landing-from-affiliate moment.

### What if the same person clicks more than once?

There are two ways the same person could get counted twice. We stop each one in a different place.

```mermaid
flowchart TD
    Tap[Alice clicks an affiliate link] --> Gate{Have we already logged a click for this ref this browser session?}
    Gate -- "Yes — she reloaded or moved around the site" --> Skip[do nothing]
    Gate -- No --> Save[save one click + remember it for the session]
    Save --> Count[when we show the number, we count each device once]
    Count --> Again[Alice clicks again tomorrow, or on a new tab or new phone → still one]
```

- **During the same visit** — the first time we read the `?ref=`, we post the click and remember it in the browser's session storage (`_aura_click_<ref>`). The `ref` now stays in the address bar (we don't strip it by default), but the session guard means reloads and same-site navigations **don't** re-fire the click. (Earlier versions relied on wiping `?ref=` off the URL for this; the session guard now does it without touching the URL.)
- **When she comes back later** — a brand-new session (next day, new tab, new phone) *does* save a new line in our records. But when we show an affiliate how many clicks they got, we count **each device just once**. So the same person tapping the link five times still shows as one click. We keep all the lines for our own records — we just don't let one person blow up the number.

**One thing to know:** we tell devices apart by their internet address (their "IP"), and that isn't perfect. People on the same WiFi — an office, a cafe, phones on one network — can look like a single person. And one person's address can change over time, making them look like two. It's close enough for a clicks number, and it's the same way we already count real sales (one per customer email).

---

## Step 6 — Leave the URL alone (no stripping by default)

By default the snippet does **nothing** to the address bar. After capture, `?ref=vishal-x42&fbclid=...&utm_source=...` stays exactly as Alice landed on it. Marketing attributes — `fbclid`, `gclid`, `ttclid`, `utm_*` — are **never** stripped: the brand's own Meta/Google pixel and CAPI read those on landing, so removing them would break the brand's ad tracking.

**Why we stopped stripping our own params too:** earlier the snippet wiped `ref`/`attr` off the URL, partly for looks and partly to dedupe clicks. Stripping a param a tracker doesn't strictly own can break brands that read the same param, and it bought no real user benefit (Amazon, YouTube, Google all leave marketing params in the URL). Click-dedupe no longer needs it — the **session guard** in Step 5 handles repeat fires, and the server dedupes uniques across sessions. So the default is now: strip nothing.

**Opt-in stripping (`data-strip-params`):** a brand that specifically wants a clean address bar can add `data-strip-params="ref,attr"` to the script tag. The snippet still captures everything first, then removes only the params the brand listed. This is the one case where the tracker touches the URL — and it's entirely the brand's choice. (The friend-shares-the-URL edge case — where a shared `?ref=` could re-credit the affiliate — is already covered: the click is deduped per session and per unique device server-side, so a shared link doesn't inflate anything.)

The data is already safely in the cookie + localStorage at this point, so the URL is purely cosmetic either way.

---

## The full picture, in one sequence

```mermaid
sequenceDiagram
    autonumber
    actor Alice as Alice (customer)
    participant Brand as Brand page (korsola.com)
    participant Snippet as Our snippet (tracker.js)
    participant Backend as Our backend
    participant Database as Our records

    Alice->>Brand: clicks the link → korsola.com/?ref=vishal-x42
    Brand-->>Snippet: page opens, our snippet starts
    Snippet->>Snippet: read the link for ref + any ad tags
    Snippet->>Snippet: decide who gets credit (ad > affiliate > nobody)
    Snippet->>Snippet: if someone was already saved, keep them
    Snippet->>Brand: save the code in a cookie (30 days)
    Snippet->>Brand: save the full details in the browser
    Snippet->>Backend: tell our backend about the click (once per ref per session)
    Backend->>Database: write one click into our records
    Note over Snippet,Brand: URL left as-is by default — nothing stripped<br/>(brand may opt into data-strip-params)
```

---

## Quick decision reference

When in doubt, refer to this:

| Situation | What the snippet does |
|---|---|
| Just `?ref=` | source = affiliate, cookie + localStorage both filled |
| Just `?fbclid` (or any paid fingerprint) | source = paid, only localStorage filled (no ref to put in cookie) |
| Both `?ref=` and a paid fingerprint | source = paid, but cookie + localStorage still filled with the ref |
| Nothing in URL, but localStorage already has a non-organic record | nothing changes — first-touch lock wins |
| Nothing in URL, organic record exists | nothing changes either |
| Nothing anywhere | source = organic, no commission possible if Alice buys |

---

## What this doc deliberately does NOT cover

- The conversion side (when Alice actually buys) — see [FLOW.md](../campaigns/FLOW.md) Flow 5
- The discount-code-at-checkout path — see [FLOW.md](../campaigns/FLOW.md) Flow 6
- The brand integration steps — see [BRAND_INTEGRATION.md](../integration/BRAND_INTEGRATION.md)
- The technical API contract for `POST /track/click` — see [TRACKING_API_CONTRACT.md](TRACKING_API_CONTRACT.md)

This doc is about **why the rules are the way they are**. If a future engineer is tempted to change the priority order, drop the first-touch lock, or remove the cookie or localStorage — they should read this first.
