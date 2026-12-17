package messaging

import (
	"context"
	"fmt"
	"log"

	"github.com/resend/resend-go/v2"
)

// ResendProvider is the EmailProvider implementation backed by Resend (resend.com).
type ResendProvider struct {
	client    *resend.Client
	fromEmail string
}

func NewResendProvider(apiKey, fromEmail string) *ResendProvider {
	return &ResendProvider{
		client:    resend.NewClient(apiKey),
		fromEmail: fromEmail,
	}
}

func (p *ResendProvider) SendEmail(ctx context.Context, params SendEmailParams) error {
	req := &resend.SendEmailRequest{
		From:    p.fromEmail,
		To:      params.To,
		Subject: params.Subject,
		Html:    params.HTML,
		Text:    params.Text,
	}

	// Subject only — never log recipients (PHI policy).
	resp, err := p.client.Emails.SendWithContext(ctx, req)
	if err != nil {
		log.Printf("resend: send FAILED subject=%q: %v", params.Subject, err)
		return fmt.Errorf("resend send: %w", err)
	}
	log.Printf("resend: sent subject=%q id=%s", params.Subject, resp.Id)
	return nil
}
