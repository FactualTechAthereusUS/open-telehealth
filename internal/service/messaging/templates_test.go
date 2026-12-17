package messaging

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// captureProvider records the last email instead of sending it.
type captureProvider struct{ last SendEmailParams }

func (c *captureProvider) SendEmail(_ context.Context, p SendEmailParams) error {
	c.last = p
	return nil
}

// TestLifecycleTemplatesRender executes every lifecycle template with realistic
// data and asserts each renders cleanly — no template parse/execute error and
// no unresolved "<no value>" placeholders from a missing field.
func TestLifecycleTemplatesRender(t *testing.T) {
	cp := &captureProvider{}
	svc, err := NewService(cp, EmailConfig{FrontendURL: "https://app.yourdomain.com"})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	name := "Ava"
	user := &domain.User{Email: "ava@example.com", FirstName: &name}
	ctx := context.Background()

	checks := []struct {
		label string
		send  func() error
	}{
		{"welcome", func() error { return svc.SendWelcomeEmail(ctx, user, "") }},
		{"password_reset", func() error { return svc.SendPasswordResetEmail(ctx, user, "sample-token-123", "patient") }},
		{"cart", func() error {
			return svc.SendAbandonedCartEmail(ctx, user, AbandonedCartParams{
				ProductName: "Your Company Weight Care", PlanName: "3-month plan", Price: "$297",
				ResumeURL: "https://app.yourdomain.com/checkout/resume/abc",
			})
		}},
		{"checkout", func() error {
			return svc.SendAbandonedCheckoutEmail(ctx, user, AbandonedCheckoutParams{
				ProductName: "Your Company Weight Care", PlanName: "Monthly", Price: "$99",
				CheckoutURL: "https://app.yourdomain.com/checkout/xyz",
			})
		}},
		{"browse", func() error {
			return svc.SendAbandonedBrowseEmail(ctx, user, AbandonedBrowseParams{
				TopicName: "weight care", ExploreURL: "https://app.yourdomain.com/start",
			})
		}},
		{"order", func() error {
			return svc.SendOrderCompleteEmail(ctx, user, OrderCompleteParams{
				OrderNumber: "BLS-10428", OrderDate: "July 7, 2026",
				Items:    []OrderItem{{Name: "Your Company Weight Care", Meta: "Monthly plan", Price: "$99"}},
				Total:    "$99", ShipTo: "Austin, TX",
				OrderURL: "https://app.yourdomain.com/orders/BLS-10428",
			})
		}},
		{"post_purchase", func() error {
			return svc.SendPostPurchaseEmail(ctx, user, PostPurchaseParams{
				PortalURL: "https://app.yourdomain.com/dashboard",
			})
		}},
		{"educational", func() error {
			return svc.SendEducationalEmail(ctx, user, EducationalParams{
				Category: "Getting started", ArticleTitle: "What to expect in your first month",
				Intro: "Starting a new plan brings questions — here's what's normal.",
				Sections: []EducationalSection{
					{Heading: "The first two weeks", Body: "Your body is adjusting. Go easy and stay hydrated."},
					{Heading: "When to reach out", Body: "Message your care team through the portal anytime."},
				},
				CTAURL: "https://app.yourdomain.com/resources/first-month",
			})
		}},
	}

	for _, c := range checks {
		t.Run(c.label, func(t *testing.T) {
			if err := c.send(); err != nil {
				t.Fatalf("send %s: %v", c.label, err)
			}
			html := cp.last.HTML
			if strings.TrimSpace(html) == "" {
				t.Fatalf("%s: empty HTML", c.label)
			}
			if strings.Contains(html, "<no value>") {
				t.Fatalf("%s: rendered an unresolved <no value> placeholder", c.label)
			}
			if !strings.Contains(html, "Your Company") {
				t.Fatalf("%s: missing brand name", c.label)
			}
			if cp.last.Subject == "" {
				t.Fatalf("%s: empty subject", c.label)
			}
			// Optional: dump rendered HTML for manual/browser review.
			if dir := os.Getenv("EMAIL_PREVIEW_DIR"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, c.label+".html"), []byte(html), 0o644); err != nil {
					t.Fatalf("write preview %s: %v", c.label, err)
				}
			}
		})
	}
}
