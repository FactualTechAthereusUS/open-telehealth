# Messages — v1 Scope Verdict (for the developer)

**Read `plan.md` first — this doc overrides its scope for launch.** The plan is a good design,
but it's built for where we might be in 6 months, not for launch. For v1 we build the **clinical
core only** and defer every subsystem that isn't launch-blocking.

**Guiding principle:** build for launch scale (dozens of patients, short threads). Add a subsystem
only when there's a real need or a second consumer for it — not before.

**The v1 schema is a strict subset of the full plan, so nothing here forces a rewrite later** —
attachments, a conversations table, and notifications can all be added on top without breaking v1.

---

## BUILD for v1 (the core)

- **Patient ↔ their physician text messaging.** One thread per patient; the physician is the
  patient's case `assigned_physician_id`.
- **Treatment notes** — physician-only messages (`kind='note'`). Cheap (one column + one rule) and
  part of the care model (documents dose/guidance for refills). Notes render in the thread and in
  the patient's read-only "Treatment notes for you" list.
- **Unread count + 15s polling** (`refetchInterval` + `refetchOnWindowFocus`). No sockets.
- **Email nudge on new message** reusing the existing Resend service — PHI-free ("your care team
  replied, open the portal").

### v1 structure (roughly half the plan's work)
- **1 package:** `internal/messages`. (NOT `internal/storage`, NOT `internal/notifications`.)
- **1 table:** `messages` — `id`, `patient_id` (the thread key), `sender_user_id`, `sender_role`
  (`patient`/`physician`), `kind` (`text`/`note`, CHECK, default `text`), `body`, `is_read`
  (default false), `read_at` (nullable), `created_at`.
  - Indexes: `(patient_id, created_at DESC)`; partial `(patient_id) WHERE is_read=false`.
  - No `conversations` table — the "conversation" is just the patient; physician comes from the case.
- **~4–5 endpoints** (mirror the plan's shapes, minus everything deferred):
  - `GET /patients/me/messages` — patient's thread (last ~100, newest last).
  - `GET /conversations` — physician inbox: assigned patients + latest message + unread count.
  - `GET /conversations/:patientId/messages` — a thread's messages.
  - `POST /conversations/:patientId/messages` — send `text` (`note` requires physician → 403 otherwise).
  - `POST /conversations/:patientId/read` — mark thread read.
  - Treatment-notes block reads the same table filtered by `kind='note'` (no separate storage).
- **Read state:** `is_read`/`read_at` on messages — valid because the thread is strictly 1:1.
- **Frontend:** wire the existing patient `Messages.tsx` + physician `Messaging.tsx` to the real
  text endpoints; make `send()` **persist** (currently toast-only); render `kind='note'` with a
  highlight; drive the nav unread badge from the unread count.

---

## REMOVE / do NOT build now

| Cut | Replace with / why it's safe |
|---|---|
| **Attachments + `internal/storage` (S3)** — presigned PUT/GET, allowlist, `AttachmentPicker`, video-reject, 25 MB cap, attachments JSONB. **Images are dropped for v1.** | Text-only chat is a fine v1. Whole subsystem removed. |
| **Generic notifications + `internal/notifications`** — table, bell endpoints, dynamic rendering. | No second event producer exists yet (orders/check-ins/achievements are all future). Use unread-message count + the Resend email nudge. Leave the bell hidden/decorative for now. |
| **Admin read-only conversations viewer** + admin endpoints. | Oversight is a nice-to-have, not launch-blocking. |
| **Cursor pagination / `useInfiniteQuery`.** | Load the last ~100 messages. Threads are tiny at launch. |
| **`conversations` table.** | The patient is the thread key; physician comes from the case. Add the table later only if the inbox query needs denormalized sorting (it won't at launch scale). |

---

## FUTURE (kept in `plan.md` — nothing is lost)

Add these **on top of** v1, in this rough order, when the need is real:

1. **Attachments (S3)** — image/PDF/doc, when there's an actual clinical-photo/lab need. Adds
   `internal/storage` + an `attachments` JSONB column on `messages` + `AttachmentPicker`.
2. **Generic notifications bell** — build when the **second** event producer lands (orders shipped,
   check-in due, achievement). Then the bell pays for itself.
3. **Admin oversight viewer** — read-only conversations for compliance.
4. **Infinite scroll** — when real threads get long.
5. **Websockets / real-time** — far future; polling is fine indefinitely at this scale.

`plan.md` stays the north-star design; v1 is a subset of it, so the deferred pieces bolt on later
without re-architecting.

---

## Coordination note (migrations)

- The plan claimed migrations **031–033**. **v1 needs only ONE migration** (the `messages` table)
  → take **031**, leave 032+ free.
- The main project handoff also says "next migration = 031" for the next backend feature (e.g.
  Stripe). **Whoever writes 031 first wins — agree on numbering** so Messages and the next feature
  don't both grab 031.

## To confirm
- **Treatment-notes block placement** — which patient page hosts "Treatment notes for you"?
  (Default: patient Home, or the case/treatment detail view.)
