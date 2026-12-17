# Messaging, Conversations & Notifications — Implementation Plan

## Context

Your Company needs **secure async messaging** between patients and their assigned physician,
**physician treatment notes** (a higher-priority kind of message), a **generic in-app
notification system**, and **admin oversight** of all conversations. Attachments
(images/PDFs/docs, **no video**) are stored in **S3**.

> **Scope note:** the daily 90-day **check-in** feature is planned separately in
> `yourcompany-checkins-plan.md`. This doc covers **messaging, conversations, and notifications**
> only. Check-ins will emit into the notification system defined here.

Research finding: this is **almost entirely greenfield on the backend** but the **frontend UI
already exists as mocks** — patient `Messages.tsx` (ThreadList + ThreadView + a dead composer &
Paperclip), physician `Messaging.tsx`, and patient `NotificationInbox.tsx` (bell). The TypeScript
types (`Conversation`, `Message`, `Notification`) are effectively the intended contract. So the
work is: **build the backend, wire the existing UI to it, add a real file-upload component +
infinite-scroll paging, and make the dead affordances live.** (Note: the existing
`internal/service/messaging` package is the Resend **email** service — unrelated; the new chat
domain is a separate package `internal/conversations`.)

### Confirmed decisions
| Topic | Decision |
|---|---|
| Thread model | **One patient↔physician thread per patient** (`UNIQUE(patient_id)`). Physician = the case's `assigned_physician_id`. |
| Message kinds | Exactly two: **`text`** (normal) and **`note`** (physician→patient **treatment note**, higher priority). Notes render inline in the thread **and** in the patient's case-detail **"Treatment notes for you"** block. |
| Notes authorship | **Physician-only.** Patients cannot create notes; their notes block is read-only. Notes can carry attachments (they are messages). |
| Read state | **`is_read` + `read_at` columns on `messages`** — no separate reads table. Valid because the thread is strictly 1:1 (one sender, one recipient per message). |
| Attachments | **JSONB array of objects on `messages`** — no separate table. Each entry keeps `s3_key`, `file_name`, `content_type`, `size_bytes`, `kind`. |
| Attachment rules | Images (png/jpeg/webp/gif), PDF, docs (pdf/doc/docx/txt/csv/xlsx). **Reject `video/*`** + anything off the allowlist. Size cap 25 MB. |
| Storage | **AWS S3**, private bucket, **presigned PUT** (browser→S3 direct) + **presigned GET** for viewing (PHI-safe, short TTL). Real S3 in dev (bucket + IAM creds provided). |
| Notifications | **Generic/dynamic** in-app system (the bell). Not just messages — any event kind (message, note, order delivered, achievement, billing, check-in, system…) slots in **without a schema change**. In-app only for now; Resend email nudge is a documented **future** add. |
| Realtime | **No sockets** — polling via TanStack Query `refetchInterval` (~15s on open thread + list) and `refetchOnWindowFocus`. |
| Admin | **Read-only** oversight of all conversations. |

---

## Architecture

```mermaid
flowchart LR
    subgraph FE["Frontend (React, api-client only fetch site)"]
      PP["Patient portal<br/>Messages · Treatment notes · Bell"]
      DP["Physician portal<br/>Messaging · Add note · Bell"]
      AP["Admin portal<br/>Conversations (read-only)"]
    end
    subgraph BE["Go backend (3-layer: handler→service→repo→sqlc)"]
      CONV["internal/conversations<br/>conversations · messages (text/note + attachments)"]
      NOT["internal/notifications<br/>generic event inbox"]
      STO["internal/storage (S3 presign)"]
    end
    S3[("AWS S3 — private bucket")]
    DB[("Postgres")]

    PP & DP & AP -->|"REST /api/v1 (poll)"| BE
    PP & DP -->|"presigned PUT/GET (direct)"| S3
    STO -->|presign| S3
    CONV & NOT --> DB
    CONV -->|"message / note raises"| NOT
    OTHER["Other features<br/>(orders, achievements, check-ins…)"] -.->|"emit any event"| NOT
```

### Message / note send + attachment (sequence)

```mermaid
sequenceDiagram
    participant U as Sender
    participant API as Backend
    participant S3 as AWS S3
    participant R as Recipient

    Note over U: attach a file, optional
    U->>API: POST /uploads/presign - file_name, content_type, size
    API->>API: validate allowlist and size, reject video
    API-->>U: upload_url presigned PUT + s3_key
    U->>S3: PUT file to upload_url, direct upload
    U->>API: POST message - kind text or note, body + attachments array
    API->>API: authorize - note kind requires physician - create message row
    API->>API: insert notification for Recipient
    API-->>U: 201 message, attachments carry presigned GET urls
    Note over R: next poll 15s, or window focus
    R->>API: GET /conversations/:id/messages?before=cursor
    API-->>R: page newest-first + presigned GET urls
```

---

## Data model (new migrations `031`–`033`)

Mirror house conventions (`db/migrations/020` template): UUID PK `gen_random_uuid()`, FKs with
`ON DELETE CASCADE|SET NULL`, `created_at/updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, shared
`update_updated_at_column()` trigger, `CHECK` enums, explicit indexes on FKs/query cols. **Three**
new tables. Existing tables (`users`, `patients`, `physicians`, `cases`) are shown with only the
columns the new FKs point at.

```mermaid
erDiagram
    users ||--o| patients : "account"
    users ||--o| physicians : "account"
    patients ||--o{ cases : "has"
    physicians ||--o{ cases : "claims"

    patients ||--o| conversations : "one thread"
    physicians ||--o{ conversations : "assigned"
    conversations ||--o{ messages : "contains"
    users ||--o{ messages : "sender"
    users ||--o{ notifications : "recipient"

    users {
        uuid id PK
    }
    patients {
        uuid id PK
        uuid user_id FK
    }
    physicians {
        uuid id PK
        uuid user_id FK
    }
    cases {
        uuid id PK
        uuid patient_id FK
        uuid assigned_physician_id FK
    }

    conversations {
        uuid id PK
        uuid patient_id FK "UNIQUE - one thread per patient"
        uuid physician_id FK "nullable - from case assigned MD"
        timestamptz last_message_at
        text last_message_preview
        timestamptz created_at
        timestamptz updated_at
    }
    messages {
        uuid id PK
        uuid conversation_id FK
        uuid sender_user_id FK "author"
        varchar sender_role "patient / physician"
        varchar kind "text / note - note is physician-only"
        text body
        jsonb attachments "array of file objects, default []"
        boolean is_read "recipient has seen it"
        timestamptz read_at "when read, nullable"
        timestamptz created_at
    }
    notifications {
        uuid id PK
        uuid user_id FK "recipient"
        varchar category "message / order / achievement / billing / system ..."
        varchar event_type "specific key e.g. message.received"
        text title
        text body
        varchar icon "frontend icon key, nullable"
        varchar priority "normal / high"
        jsonb data "arbitrary payload + deep-link, default {}"
        timestamptz read_at "null = unread"
        timestamptz created_at
    }
```

**`messages.attachments` JSONB shape** (array of objects — keeps metadata so rendering needs no extra S3 calls):
```json
[{ "s3_key": "...", "file_name": "labs.pdf", "content_type": "application/pdf",
   "size_bytes": 84213, "kind": "pdf" }]
```

**Constraints & indexes the ER diagram can't show** (applied in the migrations):
- `conversations`: `patient_id` **UNIQUE** (one thread per patient); index on `physician_id`. `update_updated_at_column()` trigger.
- `messages`: `kind` **CHECK IN (`text`,`note`)** DEFAULT `text`; `attachments` **DEFAULT `'[]'::jsonb`**; `is_read` **DEFAULT false**. Index `(conversation_id, created_at DESC, id)` (cursor paging); partial index `(conversation_id) WHERE is_read = false` (unread counts); partial index `(conversation_id, created_at DESC) WHERE kind='note'` (notes block).
- `notifications`: **no tight CHECK** on `category`/`event_type` — they are free-form strings so a new notification kind needs **no migration**. `priority` **CHECK IN (`normal`,`high`)** DEFAULT `normal`; `data` **DEFAULT `'{}'::jsonb`**. Index `(user_id, read_at, created_at DESC)`.
- FKs use `ON DELETE CASCADE` except the nullable `conversations.physician_id`, which uses `ON DELETE SET NULL`.

**Read state (why `is_read` works here):** the thread is strictly 1:1, so "unread for me" =
`messages WHERE conversation_id=X AND is_read=false AND sender_user_id <> me`; "mark thread read" =
one `UPDATE ... SET is_read=true, read_at=NOW() WHERE conversation_id=X AND sender_user_id <> me
AND is_read=false`. Admin is not a participant, so admin viewing never flips `is_read`.

**Why `notifications` is generic:** `category` + `event_type` are open strings and `data` is a
JSONB payload, so "Order delivered", "Achievement unlocked", "Payment failed", "New message",
"Check-in reminder" are all the same row shape — the producing feature just writes a different
`category`/`event_type`/`icon` + `data`, and the frontend maps `icon`/`category` to a Lucide icon
and uses `data` for the deep-link. **Adding a kind requires no schema change.**

After any `db/queries/` or `db/migrations/` change: **`make sqlc-gen`** (never edit `internal/db/`).

---

## Backend

Three new packages, each mirroring the canonical `internal/cases` shape (domain struct →
`repository.go` with interface + `NewRepository(pool)` + `WithTx(tx)` → `service.go` with narrow
cross-package interfaces → `handler.go` → DTOs in `internal/dto`), wired in
`internal/container/container.go` and `api/routes/v1.go`. Multi-write ops use `txn.RunInTx`.

**`internal/storage`** — thin S3 wrapper (Strategy pattern like `EmailProvider`). `go get
github.com/aws/aws-sdk-go-v2/...`. `PresignPut(ctx, key, contentType)`, `PresignGet(ctx, key)`,
`ValidateUpload(contentType, size)` (allowlist + cap). Built once from new `StorageConfig`.

**`internal/conversations`** — conversations + messages (`text`/`note`) with JSONB attachments.
- Cross-package interfaces (wired in container): `PatientDirectory`, `PhysicianDirectory`, `CaseDirectory` (patient's assigned physician). `authorizeConversation(userID, role, conv)`: patient owner, assigned physician, or admin.
- **Note rule:** a message with `kind='note'` may only be created by a **physician** (service-enforced). Patients sending a note → 403.
- Conversation auto-created lazily; `physician_id` resolved from the case's `assigned_physician_id`.
- On send: validate each attachment entry against the allowlist, generate presigned GET urls in the response, update `last_message_*`, raise a notification for the recipient.
- Cursor pagination: `?before=<cursor>&limit=30`, newest-first; scroll-up fetches older. (First cursor paging in the repo; page carries `next_cursor`.)

**`internal/notifications`** — the generic event inbox.
- `Create(ctx, params{ userID, category, eventType, title, body, icon, priority, data })` — the single write path other features call (via a narrow `Notifier` interface, no import cycle). Conversations calls it for `message`/`note`; future orders/achievements/check-ins call the same method with their own `category`/`event_type`.
- `List(ctx, userID, {unread, limit, offset})` (+ unread count) and `MarkRead(ctx, userID, ids?)`.

### Endpoints (all under `/api/v1`, `AuthMiddleware`; membership/role enforced in service)
| Method | Path | Who | Purpose |
|---|---|---|---|
| GET | `/conversations` | patient, physician | my conversations + last msg + unread count |
| GET | `/conversations/:id/messages` | members | cursor page (`before`,`limit`), presigned GET urls |
| POST | `/conversations/:id/messages` | members | send `text` (note requires physician) + attachments |
| POST | `/conversations/:id/read` | members | mark thread read (`is_read`/`read_at`) |
| POST | `/cases/:id/notes` | physician | write a **treatment note** for that case's patient (creates a `kind='note'` message in the patient's conversation) |
| GET | `/patients/me/notes` | patient | the patient's treatment notes → "Treatment notes for you" block |
| POST | `/uploads/presign` | patient, physician | presigned PUT + validated `s3_key` |
| GET | `/notifications` | any | list (`unread`,`limit`,`offset`) + unread count |
| POST | `/notifications/read` | any | mark all / by ids read |
| GET | `/admin/conversations` | admin | list all (search/paginate) — read-only |
| GET | `/admin/conversations/:id/messages` | admin | read all messages — read-only |

### Config (`internal/config/config.go`) + `.env.example`
Add `StorageConfig{ Bucket, Region, AccessKeyID, SecretAccessKey, Endpoint (optional), UploadMaxBytes }`
from `S3_BUCKET`, `S3_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `S3_ENDPOINT`,
`UPLOAD_MAX_BYTES`. Wire in `Load()` mirroring `ResendConfig`.

---

## Frontend

All network stays in **`packages/api-client/index.ts`** (including the direct S3 PUT/GET helpers).
Introduce cursor-page types + the repo's **first `useInfiniteQuery`** usage.

**api-client** — fill the empty stubs:
- `messages`: `conversations()`, `thread(id, {before, limit})` → cursor page, `send(id, {kind?, body, attachments})`, `markRead(id)`.
- `notes`: `create(caseId, {body, attachments})` (physician), `myNotes()` (patient).
- `uploads`: `presign({file_name, content_type, size})`, `putToS3(url, file)` (direct PUT).
- `notifications`: `list({unread,limit,offset})`, `markRead(ids?)`.
- `admin.conversations`: `list(params)`, `messages(id)`.

**Shared UI (`packages/ui`)** — new `AttachmentPicker` (file input + image/PDF preview + size/type
guard mirroring the backend allowlist + upload progress). Reused by both composers + the note composer. No video.

**Hooks** (per-app `src/hooks/queries.ts`) — replace `simulate(FIXTURE)` queryFns:
- `useConversations`, `useThread` (**`useInfiniteQuery`**, scroll-up via `next_cursor`), `useSendMessage`, `useMarkRead` — `refetchInterval: 15000` + `refetchOnWindowFocus`.
- `useMyNotes` (patient), `useAddNote` (physician).
- `useNotifications`, `useMarkNotificationsRead` — render by `category`/`icon`, deep-link via `data`.

**Patient portal**
- `messages/ThreadView.tsx`: live composer (`useSendMessage`); wire the dead `<Paperclip>` to `AttachmentPicker`; render `attachments` (image thumbs, PDF/doc chips → presigned GET link); **render `kind==='note'` messages with a distinct highlighted style** ("Treatment note"); infinite scroll-up.
- `ThreadList.tsx`: real conversations + real unread dots.
- **"Treatment notes for you" block** on the patient case-detail page — read-only list from `useMyNotes()` (most recent first, unread highlighted). *(Placement: the patient's case/treatment detail view — confirm exact page; default to Home if no dedicated case-detail page exists.)*
- `NotificationInbox.tsx`: real `useNotifications`/`useMarkNotificationsRead`; icon per `category`, deep-link per `data` — ready for order/achievement/etc. events.
- Replace hardcoded `PatientShell.tsx` `badges={{ messages: 1 }}` with derived unread.

**Physician portal**
- `pages/Messaging.tsx`: real `useConversations` + `useThread`; make `send()` persist (currently toast-only); attachments; keep patient-context chips; deep-link from `CaseReview.tsx`.
- `pages/CaseReview.tsx`: an **"Add treatment note"** composer (`useAddNote`) that posts a `kind='note'` message.
- `components/layout/TopBar.tsx`: replace the decorative bell with a real dropdown (reuse the patient `NotificationInbox` pattern).

**Admin portal**
- Add a **read-only** conversations viewer (list + thread) via `admin.conversations`. Notes shown with the same highlight. (Distinct from the unrelated multichannel `Messenger.tsx` mock.)

---

## Phasing (each phase independently reviewable/testable)
1. **Backend foundation** — migrations 031–032, sqlc, `internal/storage` (S3) + `internal/conversations` (text + note + attachments), presign + message endpoints, auth/membership + note-is-physician-only rule.
2. **Frontend messaging + notes** — api-client `messages`/`notes`/`uploads`, hooks, patient + physician threads live, note styling, "Treatment notes for you" block, physician note composer, `AttachmentPicker`, infinite scroll.
3. **Notifications** — migration 033 (generic table) + endpoints + bell wiring in both portals; real nav badges; dynamic rendering by `category`/`icon`/`data`; `note` notifications marked high priority.
4. **Admin oversight** — read-only conversations viewer.

---

## Verification
**Backend** (`go build ./...`, `go test ./...`, run with S3 test creds):
- `POST /uploads/presign` (image) → presigned PUT; `curl -T file` to it → 200 in S3; `video/mp4` → 400.
- `POST /conversations/:id/messages` with the `s3_key` in `attachments` → message row with the JSONB array; `GET .../messages` returns it with a working presigned GET url; non-member → 403.
- **Note rule:** patient POST with `kind='note'` → 403; physician `POST /cases/:id/notes` → creates a note; patient `GET /patients/me/notes` returns it.
- **Read state:** recipient `POST /conversations/:id/read` → those messages flip `is_read=true`; unread count drops to 0.
- Cursor paging: send 40 messages, `GET ?limit=30` then `?before=<cursor>` returns the older 10.
- **Notifications generality:** send a message → a `category='message'` notification appears; hand-insert an `category='order', event_type='order.delivered'` row → it lists and renders the same way (proves the schema needs no change per kind).
- `GET /admin/conversations` (admin) lists all; POST to a message endpoint as admin → 403 (read-only).

**Frontend** (`bunx tsc --noEmit`; portals running against the backend):
- Patient sends a message + image + PDF → appears in thread; physician sees it on next poll; bell increments; nav badge reflects unread; scroll-up loads older messages.
- Physician adds a treatment note from CaseReview → appears highlighted in the thread **and** in the patient's "Treatment notes for you" block; patient gets a high-priority `note` notification.
- Physician replies → patient sees it; persists across refresh (not toast-only).
- Admin conversations viewer shows the exchange (notes highlighted) read-only.
- Attempt to attach a video → blocked client-side with a clear message.

## Scope boundaries
- **No websockets** — polling only (interval + focus). Real-time upgrade is a future option.
- **No email nudges** yet — in-app notifications only (Resend nudge is a documented future add; emails would stay PHI-free, generic "open the portal" links).
- Attachments limited to the image/PDF/doc allowlist; **video rejected**.
- One physician thread per patient; two message kinds only (`text`, `note`).
- Admin is read-only over conversations.
- **Check-ins are out of scope here** — see `yourcompany-checkins-plan.md` (they emit into the notification system defined above).

## To confirm
- **Notes block placement** — which patient page is the "case detail" page for the "Treatment notes for you" block? (Default: patient Home, or a Treatment/Plan view if one exists.)