# Messages API Contract (v1)

Patient ↔ physician secure messaging. The **patient is the thread key** (one thread per patient);
the physician is the case's `assigned_physician_id`. Two message kinds: `text` and `note`
(physician-only treatment note). Attachments are images/PDFs/docs stored in S3 (no video, 25 MB cap).
All responses use the standard `{ success, status_code, message, data, error }` envelope.

Auth: `Authorization: Bearer <token>` or the `bl_session` cookie. Poll every ~15s (no sockets).

## Attachments flow
1. `POST /api/v1/uploads/presign` → `{ upload_url, s3_key }`.
2. Browser `PUT`s the file bytes directly to `upload_url`.
3. Include the returned `s3_key` (+ file metadata) in the `attachments` array when sending.
   On read, each attachment carries a short-lived presigned `url` for viewing.

## Endpoints

### Shared
`POST /api/v1/uploads/presign` (patient or physician)
```json
// req
{ "file_name": "labs.pdf", "content_type": "application/pdf", "size_bytes": 84213 }
// res.data
{ "upload_url": "https://s3...", "s3_key": "messages/<uuid>/labs.pdf" }
```
Rejects `video/*`, anything off the allowlist, or size > 25 MB with `400 VALIDATION_ERROR`.

### Patient (`RequireRole patient`)
- `GET /api/v1/patients/me/messages` → `ThreadResponse`
- `POST /api/v1/patients/me/messages` → `MessageResponse` (201). Body: `SendMessageRequest` (patients send `text` only).
- `POST /api/v1/patients/me/messages/read` → marks the thread read.

### Physician (`RequireRole physician`)
- `GET /api/v1/conversations` → `InboxItemResponse[]` (assigned patients + latest preview + unread).
- `GET /api/v1/conversations/:patientId/messages` → `ThreadResponse`.
- `POST /api/v1/conversations/:patientId/messages` → `MessageResponse` (201). `kind` may be `text` or `note`.
- `POST /api/v1/conversations/:patientId/read` → marks the thread read.
- Not assigned to that patient → `403 FORBIDDEN`.

### Treatment notes on case detail
`GET /api/v1/patients/me/cases/:id` now includes `notes: [{ id, date, author, body }]`
(the patient's `kind='note'` messages) — feeds the "Treatment notes for you" block. A patient
sending `kind='note'` is rejected `403`.

## Shapes
```json
// SendMessageRequest
{ "body": "hi", "kind": "text",
  "attachments": [{ "s3_key": "...", "file_name": "x.png", "content_type": "image/png", "size_bytes": 1234 }] }

// MessageResponse
{ "id": "uuid", "sender_role": "patient|physician", "kind": "text|note",
  "body": "hi", "attachments": [{ "s3_key","file_name","content_type","size_bytes","kind","url" }],
  "is_read": false, "created_at": "2026-07-14T..." }

// ThreadResponse
{ "messages": [MessageResponse...], "unread": 3 }

// InboxItemResponse
{ "patient_id": "uuid", "patient_name": "Jane Doe",
  "last_body": "...", "last_kind": "text", "last_at": "2026-07-14T...", "unread": 2 }
```

Read state: unread = messages in the thread not sent by the caller. Marking read flips `is_read`
on the other party's messages. Thread returns the last ~100 messages, oldest-first.
