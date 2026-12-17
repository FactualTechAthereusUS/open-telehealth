package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	JWT      JWTConfig
	Resend   ResendConfig
	Internal InternalConfig
	Admin    AdminConfig
	Cookie   CookieConfig
	Storage  StorageConfig
	Stripe   StripeConfig
	Meta     MetaConfig
	PostHog  PostHogConfig
	LifeFile LifeFileConfig
}

// LifeFileConfig holds the outbound LifeFile API settings for LifeFile. The
// outbox worker only starts when SubmitEnabled is true — keep it OFF until the
// live "Test Test" order has passed. Non-secret ids default to the confirmed
// values (docs/lifefile/LIFEFILE-INTEGRATION.md §2); credentials never do.
type LifeFileConfig struct {
	SubmitEnabled bool
	BaseURL       string
	APIUsername   string
	APIPassword   string
	VendorID      string
	LocationID    string
	APINetworkID  string
	PracticeID    int
	// TestMode overwrites the OUTBOUND patient identity (name + DOB) with LifeFile's
	// pre-flagged test patient (Test / Test / 1985-04-15) so a real case can
	// drive a live end-to-end send without being compounded or shipped. Only the
	// wire payload is masked — the stored prescription keeps the real patient.
	// TEMPORARY — OFF before real orders. Env: LIFEFILE_TEST_MODE.
	TestMode bool
}

// MetaConfig holds the server-side Meta Conversions API (CAPI) settings. All
// conversion sends are gated behind SendConversions — the whole integration is
// wired but inert until it's flipped on (needs a signed BAA + consent checkbox +
// attorney sign-off first). The Pixel ID is also public on the frontend; the
// access token is backend-only.
type MetaConfig struct {
	PixelID         string
	AccessToken     string
	APIVersion      string
	TestEventCode   string // dev only: routes events to Meta's Test Events tab
	SendConversions bool   // master OFF switch — nothing is sent unless true
}

// PostHogConfig is the read-only PostHog project the admin Live View queries for
// current on-site presence. The personal API key is server-side only — it must
// never be shipped to the browser. Empty APIKey disables the Live View, which
// then renders an empty globe rather than failing.
type PostHogConfig struct {
	APIKey    string
	ProjectID string
	Host      string
}

// StripeConfig holds the server-side Stripe secrets. Optional at boot — payment
// calls error at call time if unset, so the app still runs without Stripe keys
// (the publishable key is frontend-only and not held here).
type StripeConfig struct {
	SecretKey     string
	WebhookSecret string
	// ProductID is one generic Stripe Product ("Your Company Weight Loss Program").
	// Subscriptions require a product reference; the amount stays dynamic per plan
	// (unit_amount on inline price_data), so this is just a label, not a catalog.
	ProductID string
}

// StorageConfig is the S3 (or S3-compatible) bucket for message attachments.
// Endpoint is empty for real AWS; set it for MinIO/LocalStack in dev.
type StorageConfig struct {
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	Endpoint        string
	MaxBytes        int64
}

type ServerConfig struct {
	Port           string
	Env            string
	AllowedOrigins []string
	LogRequests    bool
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
}

type JWTConfig struct {
	SecretKey string
}

type ResendConfig struct {
	APIKey             string
	FromEmail          string
	FrontendURL        string // marketing/home site (yourdomain.com) — legal + funnel links
	PatientPortalURL   string // patient portal base URL (patient.yourdomain.com) for portal links in patient emails
	PhysicianPortalURL string // physician portal base URL for links in physician emails
	BackendURL         string
	EmailAssetsBaseURL string
	SenderName         string
	SenderDesignation  string
	DiscordLink        string
	CompanyName        string
	CompanyAddress     string
	SupportEmail       string
	LogoURL            string
}

type InternalConfig struct {
	APIKey string
}

type AdminConfig struct {
	SignupSecretKey string
}

// CookieConfig controls the auto-login (bl_session) cookie set at submit.
// Cross-subdomain prod (home-page + portals on *.yourdomain.com) needs
// Domain=".yourdomain.com", Secure=true, SameSite="none". Local dev defaults to a
// host-only, non-secure, Lax cookie so http://localhost works without HTTPS.
type CookieConfig struct {
	Domain   string
	Secure   bool
	SameSite string
}

func Load() (*Config, error) {
	loadEnvFiles()

	cfg := &Config{
		Server: ServerConfig{
			Port:           getEnv("SERVER_PORT", "8080"),
			Env:            getEnv("APP_ENV", "development"),
			AllowedOrigins: getEnvSlice("ALLOWED_ORIGINS", []string{"http://localhost:3000"}),
			LogRequests:    getEnvBool("LOG_REQUESTS", false),
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "postgres"),
			DBName:   getEnv("DB_NAME", "telehealth_db"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		JWT: JWTConfig{
			SecretKey: getEnv("JWT_SECRET", ""),
		},
		Resend: ResendConfig{
			APIKey:             getEnv("RESEND_API_KEY", ""),
			FromEmail:          getEnv("FROM_EMAIL", ""),
			FrontendURL:        getEnv("FRONTEND_URL", "https://yourdomain.com"),
			PatientPortalURL:   getEnv("PATIENT_PORTAL_URL", "https://patient.yourdomain.com"),
			PhysicianPortalURL: getEnv("PHYSICIAN_PORTAL_URL", "https://physician.yourdomain.com"),
			BackendURL:         getEnv("BACKEND_URL", "http://localhost:8080"),
			EmailAssetsBaseURL: getEnv("EMAIL_ASSETS_BASE_URL", ""),
			SenderName:         getEnv("EMAIL_SENDER_NAME", ""),
			SenderDesignation:  getEnv("EMAIL_SENDER_DESIGNATION", ""),
			DiscordLink:        getEnv("DISCORD_LINK", ""),
			CompanyName:        getEnv("EMAIL_COMPANY_NAME", ""),
			CompanyAddress:     getEnv("EMAIL_COMPANY_ADDRESS", ""),
			SupportEmail:       getEnv("SUPPORT_EMAIL", ""),
			LogoURL:            getEnv("EMAIL_LOGO_URL", ""),
		},
		Storage: StorageConfig{
			Bucket:          getEnv("S3_BUCKET", ""),
			Region:          getEnv("S3_REGION", "us-east-1"),
			AccessKeyID:     getEnv("AWS_ACCESS_KEY_ID", ""),
			SecretAccessKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),
			Endpoint:        getEnv("S3_ENDPOINT", ""),
			MaxBytes:        getEnvInt64("UPLOAD_MAX_BYTES", 25<<20),
		},
		Internal: InternalConfig{
			APIKey: getEnv("INTERNAL_API_KEY", ""),
		},
		LifeFile: LifeFileConfig{
			SubmitEnabled: getEnvBool("LIFEFILE_SUBMIT_ENABLED", false),
			BaseURL:       getEnv("LIFEFILE_BASE_URL", "https://api.lifefile.net/lfapi/v1"),
			APIUsername:   getEnv("LIFEFILE_API_USERNAME", ""),
			APIPassword:   getEnv("LIFEFILE_API_PASSWORD", ""),
			VendorID:      getEnv("LIFEFILE_VENDOR_ID", "0"),
			LocationID:    getEnv("LIFEFILE_LOCATION_ID", "0"),
			APINetworkID:  getEnv("LIFEFILE_API_NETWORK_ID", "0"),
			PracticeID:    int(getEnvInt64("LIFEFILE_PRACTICE_ID", 0)),
			TestMode:      getEnvBool("LIFEFILE_TEST_MODE", false),
		},
		Admin: AdminConfig{
			SignupSecretKey: getEnv("ADMIN_SECRET_KEY", ""),
		},
		Cookie: CookieConfig{
			Domain:   getEnv("COOKIE_DOMAIN", ""),
			Secure:   getEnvBool("COOKIE_SECURE", false),
			SameSite: getEnv("COOKIE_SAMESITE", "lax"),
		},
		Stripe: StripeConfig{
			SecretKey:     getEnv("STRIPE_SECRET_KEY", ""),
			WebhookSecret: getEnv("STRIPE_WEBHOOK_SECRET", ""),
			ProductID:     getEnv("STRIPE_PRODUCT_ID", ""),
		},
		PostHog: PostHogConfig{
			APIKey:    getEnv("POSTHOG_API_KEY", ""),
			ProjectID: getEnv("POSTHOG_PROJECT_ID", ""),
			Host:      getEnv("POSTHOG_HOST", "https://us.posthog.com"),
		},
		Meta: MetaConfig{
			PixelID:         getEnv("META_PIXEL_ID", ""),
			AccessToken:     getEnv("META_ACCESS_TOKEN", ""),
			APIVersion:      getEnv("META_API_VERSION", "v21.0"),
			TestEventCode:   getEnv("META_TEST_EVENT_CODE", ""),
			SendConversions: getEnvBool("META_SEND_CONVERSIONS", false),
		},
	}

	if cfg.JWT.SecretKey == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}

	// Email credentials are mandatory in production — a live system that cannot
	// send a password reset is broken. Outside production they are optional, so
	// the stack boots on a fresh clone with nothing but a JWT secret. Sends are
	// skipped with a warning instead of failing the request.
	if cfg.Server.Env == "production" {
		if cfg.Resend.APIKey == "" {
			return nil, fmt.Errorf("RESEND_API_KEY is required when APP_ENV=production")
		}
		if cfg.Resend.FromEmail == "" {
			return nil, fmt.Errorf("FROM_EMAIL is required when APP_ENV=production")
		}
	} else if cfg.Resend.APIKey == "" {
		log.Println("WARNING: RESEND_API_KEY is not set — no email will be delivered. " +
			"Password resets, verification links and all lifecycle email are disabled.")
	}

	return cfg, nil
}

func loadEnvFiles() {
	env := os.Getenv("APP_ENV")
	if env == "production" {
		_ = godotenv.Load(".env.production")
	} else {
		_ = godotenv.Load(".env")
	}
}

func (c *DatabaseConfig) DatabaseURL() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.User, c.Password, c.Host, c.Port, c.DBName, c.SSLMode)
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvSlice(key string, defaultValue []string) []string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		parts := strings.Split(value, ",")
		result := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				result = append(result, trimmed)
			}
		}
		return result
	}
	return defaultValue
}

func getEnvInt64(key string, defaultValue int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value, exists := os.LookupEnv(key); exists {
		switch strings.ToLower(value) {
		case "true", "1", "yes":
			return true
		case "false", "0", "no":
			return false
		}
	}
	return defaultValue
}
