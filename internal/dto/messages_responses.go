package dto

import "time"

type PresignResponse struct {
	UploadURL string `json:"upload_url"`
	S3Key     string `json:"s3_key"`
}

type MessageAttachmentResponse struct {
	S3Key       string `json:"s3_key"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Kind        string `json:"kind"`
	URL         string `json:"url,omitempty"`
}

// MessageResponse is one message. sender_role lets the client decide left/right
// bubble; kind='note' renders as a highlighted treatment note.
type MessageResponse struct {
	ID          string                      `json:"id"`
	SenderRole  string                      `json:"sender_role"`
	Kind        string                      `json:"kind"`
	Body        string                      `json:"body"`
	Attachments []MessageAttachmentResponse `json:"attachments"`
	IsRead      bool                        `json:"is_read"`
	CreatedAt   time.Time                   `json:"created_at"`
}

type ThreadResponse struct {
	Messages []MessageResponse `json:"messages"`
	Unread   int64             `json:"unread"`
}

// InboxItemResponse is one row of the physician inbox.
type InboxItemResponse struct {
	PatientID   string     `json:"patient_id"`
	PatientName string     `json:"patient_name"`
	LastBody    string     `json:"last_body"`
	LastKind    string     `json:"last_kind"`
	LastAt      *time.Time `json:"last_at,omitempty"`
	Unread      int64      `json:"unread"`
}
