package domain

import (
	"time"

	"github.com/google/uuid"
)

type MessageKind string

const (
	MessageKindText MessageKind = "text"
	MessageKindNote MessageKind = "note"
)

type MessageSenderRole string

const (
	MessageSenderPatient   MessageSenderRole = "patient"
	MessageSenderPhysician MessageSenderRole = "physician"
)

// Attachment is one file on a message. It lives in the message's JSONB column
// (no separate table for v1). URL is the short-lived presigned GET, populated
// only when a message is read back — never persisted.
type Attachment struct {
	S3Key       string `json:"s3_key"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Kind        string `json:"kind"` // image | pdf | doc
	URL         string `json:"url,omitempty"`
}

// Message is one entry in a patient's thread. The patient is the thread key; the
// physician is resolved from the case's assigned_physician_id. kind='note' is a
// physician-authored treatment note.
type Message struct {
	ID           uuid.UUID    `json:"id"`
	PatientID    uuid.UUID    `json:"patient_id"`
	SenderUserID uuid.UUID    `json:"sender_user_id"`
	SenderRole   string       `json:"sender_role"`
	Kind         string       `json:"kind"`
	Body         *string      `json:"body,omitempty"`
	Attachments  []Attachment `json:"attachments"`
	IsRead       bool         `json:"is_read"`
	ReadAt       *time.Time   `json:"read_at,omitempty"`
	CreatedAt    time.Time    `json:"created_at"`
}
