package messaging

import "context"

// SendEmailParams is the provider-agnostic shape every email send takes.
type SendEmailParams struct {
	To      []string
	Subject string
	HTML    string
	Text    string
}

// EmailProvider is the strategy interface for outbound transactional email.
// Default impl is ResendProvider — swap to SendGrid/SES/Postmark by writing
// another struct that satisfies this interface, then wire it up in the container.
type EmailProvider interface {
	SendEmail(ctx context.Context, params SendEmailParams) error
}
