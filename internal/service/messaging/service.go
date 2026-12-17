package messaging

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/gin-gonic/gin"
)

//go:embed templates
var templateFS embed.FS

// EmailConfig is the per-deployment context that gets injected into every
// email template (URLs, branding strings, social links).
type EmailConfig struct {
	FrontendURL        string // marketing/home site (yourdomain.com); legal + funnel links only
	PatientPortalURL   string // patient portal base URL (patient.yourdomain.com); all patient portal + set-password links
	PhysicianPortalURL string // physician portal base URL; falls back to FrontendURL when empty
	BackendURL         string // base URL for backend-served assets
	EmailAssetsBaseURL string // CDN/S3 base for email images (optional)
	SenderName         string // human name in the signoff (e.g. "Vishal")
	SenderDesignation  string // role under the name (e.g. "Founder")
	DiscordLink        string // optional community link

	// Branding / footer context injected into every lifecycle email.
	CompanyName    string // wordmark + legal name (e.g. "Your Company")
	CompanyAddress string // physical mailing address for CAN-SPAM compliance
	SupportEmail   string // reply-to / support inbox shown in the footer
	LogoURL        string // optional hosted logo image; falls back to a CSS monogram badge
}

// OrderItem is a single line on an order-confirmation email. Keep it free of
// PHI — a product display label, not a diagnosis or medication instruction.
type OrderItem struct {
	Name  string
	Meta  string
	Price string
}

// EducationalSection is one heading+body block in a nurture/education email.
type EducationalSection struct {
	Heading string
	Body    string
}

// Lifecycle email params. Each carries only non-PHI, marketing-safe content —
// clinical details always live behind the authenticated portal, never in email.
type (
	AbandonedCartParams struct {
		ProductName string
		PlanName    string
		Price       string
		ResumeURL   string
	}
	AbandonedCheckoutParams struct {
		ProductName string
		PlanName    string
		Price       string
		CheckoutURL string
	}
	AbandonedBrowseParams struct {
		TopicName  string // generic, non-clinical (e.g. "weight care")
		ExploreURL string
	}
	OrderCompleteParams struct {
		OrderNumber string
		OrderDate   string
		Items       []OrderItem
		Total       string
		ShipTo      string // optional; masked/short shipping line
		OrderURL    string
	}
	PostPurchaseParams struct {
		PortalURL string
	}
	EducationalParams struct {
		Category     string
		Preheader    string
		ArticleTitle string
		Intro        string
		Sections     []EducationalSection
		CTAText      string
		CTAURL       string
	}
)

type Service interface {
	SendVerificationEmail(ctx context.Context, user *domain.User, rawToken string) error
	SendPasswordResetEmail(ctx context.Context, user *domain.User, rawToken, portal string) error
	SendWelcomeEmail(ctx context.Context, user *domain.User, setupToken string) error

	// Transactional order emails.
	SendOrderConfirmation(ctx context.Context, patient *domain.Patient, sub *domain.Subscription) error
	// SendPaymentFailed tells a patient their renewal card was declined, with the
	// portal link to update it. Fired from the Stripe invoice.payment_failed webhook.
	SendPaymentFailed(ctx context.Context, patient *domain.Patient, sub *domain.Subscription) error
	SendPhysicianApproved(ctx context.Context, patient *domain.Patient, physicianName string) error
	SendShippingConfirmation(ctx context.Context, patient *domain.Patient, d ShippingDetails) error
	SendDeliveryConfirmation(ctx context.Context, patient *domain.Patient) error
	SendPhysicianDenied(ctx context.Context, patient *domain.Patient, refundCents int, cardBrand, cardLast4 *string) error

	// Lifecycle / marketing emails.
	SendAbandonedCartEmail(ctx context.Context, user *domain.User, p AbandonedCartParams) error
	SendAbandonedCheckoutEmail(ctx context.Context, user *domain.User, p AbandonedCheckoutParams) error
	SendAbandonedBrowseEmail(ctx context.Context, user *domain.User, p AbandonedBrowseParams) error
	SendOrderCompleteEmail(ctx context.Context, user *domain.User, p OrderCompleteParams) error
	SendPostPurchaseEmail(ctx context.Context, user *domain.User, p PostPurchaseParams) error
	SendEducationalEmail(ctx context.Context, user *domain.User, p EducationalParams) error
}

type service struct {
	provider  EmailProvider
	cfg       EmailConfig
	templates map[string]*template.Template
}

func NewService(provider EmailProvider, cfg EmailConfig) (Service, error) {
	tmpls, err := loadTemplates()
	if err != nil {
		return nil, fmt.Errorf("load email templates: %w", err)
	}

	// Sensible brand defaults so lifecycle emails render well even before the
	// deployment sets EMAIL_* env vars. Override via config in production.
	if cfg.CompanyName == "" {
		cfg.CompanyName = "Your Company"
	}
	if cfg.CompanyAddress == "" {
		cfg.CompanyAddress = "Your Company, Inc."
	}
	if cfg.SupportEmail == "" {
		cfg.SupportEmail = "support@yourdomain.com"
	}

	return &service{
		provider:  provider,
		cfg:       cfg,
		templates: tmpls,
	}, nil
}

func loadTemplates() (map[string]*template.Template, error) {
	tmpls := make(map[string]*template.Template)
	err := fs.WalkDir(templateFS, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".html") {
			return nil
		}
		content, err := templateFS.ReadFile(path)
		if err != nil {
			return err
		}
		// Key by path relative to templates/: top-level stays "order-confirmation.html";
		// subfolders become "90-day-checkin/checkin-required-day84.html".
		name := strings.TrimPrefix(path, "templates/")
		t, err := template.New(name).Parse(string(content))
		if err != nil {
			return fmt.Errorf("parse %s: %w", name, err)
		}
		tmpls[name] = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tmpls, nil
}

// RegisterAssetRoutes mounts /email-assets/* onto the gin router so emails
// can pull images that live in this binary. Optional — only matters if
// EmailAssetsBaseURL is empty (we fall back to BackendURL/email-assets/...).
func RegisterAssetRoutes(router *gin.Engine) {
	// Placeholder: extend by serving an embedded FS of static images.
	// Left empty by default — emails work fine without inline assets.
	router.GET("/email-assets/health", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
}

// =============================================================================
// SEND EMAIL METHODS
// =============================================================================

func (s *service) SendVerificationEmail(ctx context.Context, user *domain.User, rawToken string) error {
	verificationURL := fmt.Sprintf("%s/verify-email?token=%s", s.cfg.FrontendURL, rawToken)

	html, err := s.renderTemplate("verification.html", map[string]any{
		"FirstName":         firstNameOrDefault(user, "there"),
		"VerificationURL":   verificationURL,
		"SenderName":        s.cfg.SenderName,
		"SenderDesignation": s.cfg.SenderDesignation,
		"DiscordLink":       s.cfg.DiscordLink,
	})
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: "Verify your email address",
		HTML:    html,
		Text:    fmt.Sprintf("Verify your email by visiting: %s", verificationURL),
	})
}

func (s *service) SendPasswordResetEmail(ctx context.Context, user *domain.User, rawToken, portal string) error {
	base := s.cfg.PatientPortalURL
	if portal == "physician" && s.cfg.PhysicianPortalURL != "" {
		base = s.cfg.PhysicianPortalURL
	}
	resetURL := fmt.Sprintf("%s/reset-password?token=%s", base, rawToken)

	html, err := s.renderTemplate("password-reset/password-reset.html", with(s.baseData(user), map[string]any{
		"ResetURL": resetURL,
	}))
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: "Reset your password",
		HTML:    html,
		Text:    fmt.Sprintf("Reset your password by visiting: %s", resetURL),
	})
}

func (s *service) SendWelcomeEmail(ctx context.Context, user *domain.User, setupToken string) error {
	// A checkout-provisioned patient has no password yet, so the CTA is a one-time
	// set-password link — it works on any device because it carries a token instead of
	// relying on the checkout session cookie. When there's no token (the account already
	// has a password), the CTA is the normal login page.
	ctaURL := fmt.Sprintf("%s/login", s.cfg.PatientPortalURL)
	if setupToken != "" {
		ctaURL = fmt.Sprintf("%s/reset-password?token=%s", s.cfg.PatientPortalURL, setupToken)
	}

	html, err := s.renderTemplate("welcome.html", with(s.baseData(user), map[string]any{
		"DashboardURL": ctaURL,
	}))
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: fmt.Sprintf("Welcome to %s", s.cfg.CompanyName),
		HTML:    html,
		Text:    fmt.Sprintf("Welcome to %s. Your account is ready — get started here: %s", s.cfg.CompanyName, ctaURL),
	})
}

// SendOrderConfirmation emails the checkout receipt after invoice.paid confirms the
// charge. Everything is derived from the paid subscription + the patient's stored
// shipping address; money shown is the amount actually charged (sub.AmountCents).
func (s *service) SendOrderConfirmation(ctx context.Context, patient *domain.Patient, sub *domain.Subscription) error {
	vials := vialsForPlan(sub.Plan)
	product := productDisplayName(sub.Product)
	total := formatCents(sub.AmountCents)
	perVial := total
	if vials > 0 {
		perVial = formatCents(sub.AmountCents / vials)
	}

	html, err := s.renderTemplate("order-confirmation.html", map[string]any{
		"AssetsBaseURL":    s.cfg.EmailAssetsBaseURL,
		"FrontendURL":      s.cfg.FrontendURL,
		"PatientPortalURL": s.cfg.PatientPortalURL,
		"PatientName":      patient.FirstName,
		"ProductName":      product,
		"PlanLabel":        orderPlanLabel(product, sub.Plan),
		"VialsLabel":       vialsLabel(vials),
		"Subtotal":         total,
		"Total":            total,
		"PricePerVial":     perVial,
		"OrderDate":        sub.StartedAt.Format("Jan 2, 2006"),
		"ShipName":         strings.TrimSpace(patient.FirstName + " " + patient.LastName),
		"ShipStreet":       patient.ShipStreet,
		"ShipApt":          patient.ShipApt,
		"ShipCity":         patient.ShipCity,
		"ShipState":        patient.ShipState,
		"ShipZip":          patient.ShipZip,
	})
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{patient.Email},
		Subject: "Your order is in",
		HTML:    html,
		Text:    fmt.Sprintf("Thanks, %s. Your order is confirmed — we'll email you the moment your physician review is complete. Track it in your portal: %s/dashboard", patient.FirstName, s.cfg.PatientPortalURL),
	})
}

// vialsForPlan is the vial count shown on the receipt — one per plan month.
func vialsForPlan(p domain.Plan) int {
	switch p {
	case domain.PlanThreeMonth:
		return 3
	case domain.PlanSixMonth:
		return 6
	case domain.PlanTwelveMonth:
		return 12
	default: // monthly
		return 1
	}
}

func productDisplayName(p domain.Product) string {
	switch p {
	case domain.ProductTirzInjectable:
		return "Tirzepatide"
	case domain.ProductSemaInjectable:
		return "Semaglutide"
	default:
		return "Your medication"
	}
}

func orderPlanLabel(product string, p domain.Plan) string {
	if p == domain.PlanMonthly {
		return product + " - Monthly Plan"
	}
	return fmt.Sprintf("%s - %d Month Plan", product, vialsForPlan(p))
}

func vialsLabel(n int) string {
	if n == 1 {
		return "1 vial"
	}
	return fmt.Sprintf("%d vials", n)
}

func formatCents(c int) string {
	return fmt.Sprintf("$%.2f", float64(c)/100)
}

// SendPhysicianApproved emails the approval notice after a physician signs the Rx.
// physicianName is the plain "First Last" — the template renders "Dr. {name}".
// SendPaymentFailed is the dunning email for a declined renewal charge. It names no
// medication and carries no clinical detail — just the amount, the card on file and
// the portal link — so a forwarded copy can never leak treatment information.
func (s *service) SendPaymentFailed(ctx context.Context, patient *domain.Patient, sub *domain.Subscription) error {
	html, err := s.renderTemplate("payment-failed.html", map[string]any{
		"AssetsBaseURL":    s.cfg.EmailAssetsBaseURL,
		"FrontendURL":      s.cfg.FrontendURL,
		"PatientPortalURL": s.cfg.PatientPortalURL,
		"PatientName":      patient.FirstName,
		"Total":            formatCents(sub.AmountCents),
		"SupportEmail":     s.cfg.SupportEmail,
	})
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{patient.Email},
		Subject: "Your payment didn't go through",
		HTML:    html,
		Text: fmt.Sprintf("Hi %s, we couldn't charge your card for %s. Update your payment method in your portal to keep your plan running: %s/dashboard. Questions: %s",
			patient.FirstName, formatCents(sub.AmountCents), s.cfg.PatientPortalURL, s.cfg.SupportEmail),
	})
}

func (s *service) SendPhysicianApproved(ctx context.Context, patient *domain.Patient, physicianName string) error {
	html, err := s.renderTemplate("physician-approved.html", map[string]any{
		"AssetsBaseURL":    s.cfg.EmailAssetsBaseURL,
		"FrontendURL":      s.cfg.FrontendURL,
		"PatientPortalURL": s.cfg.PatientPortalURL,
		"PatientName":      patient.FirstName,
		"PhysicianName":    physicianName,
	})
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{patient.Email},
		Subject: "You're approved",
		HTML:    html,
		Text:    fmt.Sprintf("You're approved, %s. Dr. %s has approved your prescription and it's on the way. Track it in your portal: %s/dashboard", patient.FirstName, physicianName, s.cfg.PatientPortalURL),
	})
}

// ShippingDetails is what the shipping-confirmation email renders. Zero values are
// tolerated: an unknown carrier or a missing review date just renders blank rather
// than blocking the send.
type ShippingDetails struct {
	TrackingNumber string
	Carrier        string
	ShippedAt      time.Time
	OrderPlacedAt  time.Time
	ReviewedAt     time.Time
	EstDelivery    time.Time
}

// emailDate is the tracker's date format, e.g. "Jul 21, 2026". Empty for a zero time
// so the template renders nothing instead of "Jan 1, 0001".
func emailDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("Jan 2, 2006")
}

// SendShippingConfirmation emails the patient that their box left the pharmacy.
// Fired from the LifeFile webhook when the carrier collects it — "shipped", not
// "delivered": no pharmacy reports actual delivery.
func (s *service) SendShippingConfirmation(ctx context.Context, patient *domain.Patient, d ShippingDetails) error {
	html, err := s.renderTemplate("shipping-confirmation.html", map[string]any{
		"AssetsBaseURL":    s.cfg.EmailAssetsBaseURL,
		"FrontendURL":      s.cfg.FrontendURL,
		"PatientPortalURL": s.cfg.PatientPortalURL,
		"PatientName":      patient.FirstName,
		"TrackingNumber":   d.TrackingNumber,
		"Carrier":          d.Carrier,
		"ShipDate":         emailDate(d.ShippedAt),
		"OrderPlacedDate":  emailDate(d.OrderPlacedAt),
		"ReviewDate":       emailDate(d.ReviewedAt),
		"EstDelivery":      emailDate(d.EstDelivery),
	})
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{patient.Email},
		Subject: "Your box just left the pharmacy",
		HTML:    html,
		Text: fmt.Sprintf("It's on its way, %s. Your box just left the pharmacy. Tracking: %s. Track it in your portal: %s/dashboard",
			patient.FirstName, d.TrackingNumber, s.cfg.PatientPortalURL),
	})
}

// SendDeliveryConfirmation emails the first-injection guidance once the box has
// arrived. Triggered by the patient confirming delivery in the portal, or by the
// fallback job for patients who never confirm — the caller claims the send so it
// only ever goes out once.
func (s *service) SendDeliveryConfirmation(ctx context.Context, patient *domain.Patient) error {
	html, err := s.renderTemplate("delivery-confirmation.html", map[string]any{
		"AssetsBaseURL":    s.cfg.EmailAssetsBaseURL,
		"FrontendURL":      s.cfg.FrontendURL,
		"PatientPortalURL": s.cfg.PatientPortalURL,
		"PatientName":      patient.FirstName,
	})
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{patient.Email},
		Subject: "It's here",
		HTML:    html,
		Text: fmt.Sprintf("It's here, %s. Everything you need for your first injection is in your portal: %s/dashboard",
			patient.FirstName, s.cfg.PatientPortalURL),
	})
}

// SendPhysicianDenied emails the rejection notice + refund receipt after a physician
// rejects a case. refundCents is the amount actually refunded (plan price minus the
// non-refundable doctor fee); card details are display-only and may be nil.
func (s *service) SendPhysicianDenied(ctx context.Context, patient *domain.Patient, refundCents int, cardBrand, cardLast4 *string) error {
	brand := "Card"
	if cardBrand != nil && *cardBrand != "" {
		brand = titleBrand(*cardBrand)
	}
	last4 := ""
	if cardLast4 != nil {
		last4 = *cardLast4
	}

	html, err := s.renderTemplate("physician-denied.html", map[string]any{
		"AssetsBaseURL": s.cfg.EmailAssetsBaseURL,
		"FrontendURL":   s.cfg.FrontendURL,
		"PatientName":   patient.FirstName,
		"RefundAmount":  formatCents(refundCents),
		"CardBrand":     brand,
		"CardLast4":     last4,
	})
	if err != nil {
		return err
	}

	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{patient.Email},
		Subject: "An update on your assessment",
		HTML:    html,
		Text:    fmt.Sprintf("Hi %s, our physicians determined our GLP-1 program isn't the right fit right now. Your %s has been refunded in full and a member of our care team will reach out within 24 hours.", patient.FirstName, formatCents(refundCents)),
	})
}

// titleBrand normalizes a Stripe card brand ("visa") for display ("Visa").
func titleBrand(b string) string {
	b = strings.ToLower(strings.TrimSpace(b))
	if b == "" {
		return "Card"
	}
	return strings.ToUpper(b[:1]) + b[1:]
}

// =============================================================================
// LIFECYCLE / MARKETING EMAILS
// =============================================================================

func (s *service) SendAbandonedCartEmail(ctx context.Context, user *domain.User, p AbandonedCartParams) error {
	if p.ProductName == "" {
		p.ProductName = fmt.Sprintf("Your %s plan", s.cfg.CompanyName)
	}
	html, err := s.renderTemplate("abandoned_cart.html", with(s.baseData(user), map[string]any{
		"ProductName": p.ProductName,
		"PlanName":    p.PlanName,
		"Price":       p.Price,
		"ResumeURL":   p.ResumeURL,
	}))
	if err != nil {
		return err
	}
	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: "Your plan is waiting",
		HTML:    html,
		Text:    fmt.Sprintf("Your plan is saved and ready. Pick up where you left off: %s", p.ResumeURL),
	})
}

func (s *service) SendAbandonedCheckoutEmail(ctx context.Context, user *domain.User, p AbandonedCheckoutParams) error {
	if p.ProductName == "" {
		p.ProductName = fmt.Sprintf("Your %s plan", s.cfg.CompanyName)
	}
	html, err := s.renderTemplate("abandoned_checkout.html", with(s.baseData(user), map[string]any{
		"ProductName": p.ProductName,
		"PlanName":    p.PlanName,
		"Price":       p.Price,
		"CheckoutURL": p.CheckoutURL,
	}))
	if err != nil {
		return err
	}
	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: "You're one step away",
		HTML:    html,
		Text:    fmt.Sprintf("You're almost done — one step left to complete your order: %s", p.CheckoutURL),
	})
}

func (s *service) SendAbandonedBrowseEmail(ctx context.Context, user *domain.User, p AbandonedBrowseParams) error {
	if p.TopicName == "" {
		p.TopicName = "your options"
	}
	html, err := s.renderTemplate("abandoned_browse.html", with(s.baseData(user), map[string]any{
		"TopicName":  p.TopicName,
		"ExploreURL": p.ExploreURL,
	}))
	if err != nil {
		return err
	}
	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: "Still exploring?",
		HTML:    html,
		Text:    fmt.Sprintf("Still curious? See if %s is right for you: %s", s.cfg.CompanyName, p.ExploreURL),
	})
}

func (s *service) SendOrderCompleteEmail(ctx context.Context, user *domain.User, p OrderCompleteParams) error {
	html, err := s.renderTemplate("order_complete.html", with(s.baseData(user), map[string]any{
		"OrderNumber": p.OrderNumber,
		"OrderDate":   p.OrderDate,
		"Items":       p.Items,
		"Total":       p.Total,
		"ShipTo":      p.ShipTo,
		"OrderURL":    p.OrderURL,
	}))
	if err != nil {
		return err
	}
	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: fmt.Sprintf("Order %s confirmed", p.OrderNumber),
		HTML:    html,
		Text:    fmt.Sprintf("Thanks for your order %s (total %s). View status: %s", p.OrderNumber, p.Total, p.OrderURL),
	})
}

func (s *service) SendPostPurchaseEmail(ctx context.Context, user *domain.User, p PostPurchaseParams) error {
	if p.PortalURL == "" {
		p.PortalURL = fmt.Sprintf("%s/dashboard", s.cfg.PatientPortalURL)
	}
	html, err := s.renderTemplate("post_purchase.html", with(s.baseData(user), map[string]any{
		"PortalURL": p.PortalURL,
	}))
	if err != nil {
		return err
	}
	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: "You're all set — let's get started",
		HTML:    html,
		Text:    fmt.Sprintf("You're all set. Open your care plan to get started: %s", p.PortalURL),
	})
}

func (s *service) SendEducationalEmail(ctx context.Context, user *domain.User, p EducationalParams) error {
	if p.CTAURL != "" && p.CTAText == "" {
		p.CTAText = "Read more"
	}
	if p.Preheader == "" {
		p.Preheader = p.Intro
	}
	html, err := s.renderTemplate("educational.html", with(s.baseData(user), map[string]any{
		"Category":     p.Category,
		"Preheader":    p.Preheader,
		"ArticleTitle": p.ArticleTitle,
		"Intro":        p.Intro,
		"Sections":     p.Sections,
		"CTAText":      p.CTAText,
		"CTAURL":       p.CTAURL,
	}))
	if err != nil {
		return err
	}
	return s.provider.SendEmail(ctx, SendEmailParams{
		To:      []string{user.Email},
		Subject: p.ArticleTitle,
		HTML:    html,
		Text:    fmt.Sprintf("%s\n\n%s", p.ArticleTitle, p.Intro),
	})
}

// =============================================================================
// HELPERS
// =============================================================================

func (s *service) renderTemplate(name string, data map[string]any) (string, error) {
	t, ok := s.templates[name]
	if !ok {
		return "", fmt.Errorf("template %s not found", name)
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute %s: %w", name, err)
	}
	return buf.String(), nil
}

func firstNameOrDefault(user *domain.User, fallback string) string {
	if user.FirstName != nil && *user.FirstName != "" {
		return *user.FirstName
	}
	return fallback
}

// baseData is the branding + footer context every lifecycle template expects.
func (s *service) baseData(user *domain.User) map[string]any {
	return map[string]any{
		"FirstName":         firstNameOrDefault(user, "there"),
		"CompanyName":       s.cfg.CompanyName,
		"CompanyAddress":    s.cfg.CompanyAddress,
		"SupportEmail":      s.cfg.SupportEmail,
		"FrontendURL":       s.cfg.FrontendURL,
		"PatientPortalURL":  s.cfg.PatientPortalURL,
		"AssetsBaseURL":     s.cfg.EmailAssetsBaseURL,
		"PreferencesURL":    fmt.Sprintf("%s/dashboard/settings", s.cfg.PatientPortalURL),
		"SenderName":        s.cfg.SenderName,
		"SenderDesignation": s.cfg.SenderDesignation,
		"DiscordLink":       s.cfg.DiscordLink,
		"LogoURL":           s.cfg.LogoURL,
		"LogoMonogram":      monogram(s.cfg.CompanyName),
	}
}

// monogram returns the uppercase first letter of the company name for the
// fallback CSS logo badge (e.g. "Your Company" -> "B").
func monogram(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "B"
}

// with merges per-email fields onto the shared base data and returns base.
func with(base, extra map[string]any) map[string]any {
	for k, v := range extra {
		base[k] = v
	}
	return base
}
