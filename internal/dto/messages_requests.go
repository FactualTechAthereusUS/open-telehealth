package dto

// PresignRequest asks for a presigned S3 PUT to upload one attachment before
// sending a message.
type PresignRequest struct {
	FileName    string `json:"file_name" binding:"required"`
	ContentType string `json:"content_type" binding:"required"`
	SizeBytes   int64  `json:"size_bytes" binding:"required"`
}

// MessageAttachmentInput references an already-uploaded file by its s3_key.
type MessageAttachmentInput struct {
	S3Key       string `json:"s3_key" binding:"required"`
	FileName    string `json:"file_name" binding:"required"`
	ContentType string `json:"content_type" binding:"required"`
	SizeBytes   int64  `json:"size_bytes"`
}

// SendMessageRequest is the body for sending a message. Kind is honored only for
// physicians (text|note); patients always send text.
type SendMessageRequest struct {
	Body        string                   `json:"body"`
	Kind        string                   `json:"kind,omitempty"`
	Attachments []MessageAttachmentInput `json:"attachments,omitempty"`
}
