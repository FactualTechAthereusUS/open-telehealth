package container

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/admin"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/attribution"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/auth"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/billing"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/cases"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/checkins"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/config"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/intake"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/leads"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/live"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/messages"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/meta"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/patients"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/payments"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacies"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacygateway"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacyorders"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/physicians"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/prescriptions"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pricing"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/service/messaging"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/storage"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/subscriptions"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/transmit"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/txn"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/user"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/webhooks"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/worker"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Container is the dependency-injection root. Construct it once at startup,
// pass it to the server, and Close() it at shutdown.
//
// Add new services here as you build them. The pattern:
//  1. Add a field to Container.
//  2. Wire it in initServices() (or initRepositories() if it's a repo).
//  3. Pass it to routes.V1Services in server.go.
type Container struct {
	Config *config.Config
	Pool   *pgxpool.Pool

	// Repositories
	UserRepo               user.Repository
	RefreshTokenRepo       auth.RefreshTokenRepository
	PasswordResetTokenRepo auth.PasswordResetTokenRepository
	EmailVerificationRepo  auth.EmailVerificationTokenRepository
	PhysiciansRepo         physicians.Repository
	PatientsRepo           patients.Repository
	PharmaciesRepo         pharmacies.Repository
	CasesRepo              cases.Repository
	PrescriptionsRepo      prescriptions.Repository
	SubscriptionsRepo      subscriptions.Repository
	AdminRepo              admin.Repository
	PharmacyOrdersRepo     pharmacyorders.Repository
	LeadsRepo              leads.Repository
	PricingRepo            pricing.Repository
	MessagesRepo           messages.Repository
	AttributionRepo        attribution.Repository
	CheckInsRepo           checkins.Repository
	BillingRepo            billing.Repository

	// Services
	MessagingService  messaging.Service
	AuthService       auth.Service
	UserService       user.Service
	PhysiciansService physicians.Service
	CasesService      cases.Service
	IntakeService     intake.Service
	AdminService      admin.Service
	MessagesService   messages.Service
	CheckInsService   checkins.Service
	StorageStore      storage.Store
	PaymentsGateway   payments.Gateway
	MetaTracker       meta.Tracker
	LiveGateway       *live.Gateway
	LiveRepo          live.Repository

	// Handlers (self-contained; built here, registered in routes)
	LifeFileGateway        *pharmacygateway.LifeFileGateway
	LifeFileWebhookHandler *webhooks.LifeFileHandler
	StripeWebhookHandler   *webhooks.StripeHandler
}

func New(cfg *config.Config) (*Container, error) {
	c := &Container{Config: cfg}

	if err := c.initDB(); err != nil {
		return nil, fmt.Errorf("init database: %w", err)
	}

	c.initRepositories()

	if err := c.initServices(); err != nil {
		return nil, fmt.Errorf("init services: %w", err)
	}

	return c, nil
}

func (c *Container) initDB() error {
	poolCfg, err := pgxpool.ParseConfig(c.Config.Database.DatabaseURL())
	if err != nil {
		return fmt.Errorf("parse db url: %w", err)
	}

	poolCfg.MaxConns = 25
	poolCfg.MinConns = 5
	poolCfg.MaxConnLifetime = 5 * time.Minute

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("ping db: %w", err)
	}

	c.Pool = pool
	return nil
}

func (c *Container) initRepositories() {
	c.UserRepo = user.NewRepository(c.Pool)
	c.RefreshTokenRepo = auth.NewRefreshTokenRepository(c.Pool)
	c.PasswordResetTokenRepo = auth.NewPasswordResetTokenRepository(c.Pool)
	c.EmailVerificationRepo = auth.NewEmailVerificationTokenRepository(c.Pool)
	c.PhysiciansRepo = physicians.NewRepository(c.Pool)
	c.PatientsRepo = patients.NewRepository(c.Pool)
	c.PharmaciesRepo = pharmacies.NewRepository(c.Pool)
	c.CasesRepo = cases.NewRepository(c.Pool)
	c.PrescriptionsRepo = prescriptions.NewRepository(c.Pool)
	c.SubscriptionsRepo = subscriptions.NewRepository(c.Pool)
	c.AdminRepo = admin.NewRepository(c.Pool)
	c.PharmacyOrdersRepo = pharmacyorders.NewRepository(c.Pool)
	c.LeadsRepo = leads.NewRepository(c.Pool)
	c.PricingRepo = pricing.NewRepository(c.Pool)
	c.MessagesRepo = messages.NewRepository(c.Pool)
	c.AttributionRepo = attribution.NewRepository(c.Pool)
	c.CheckInsRepo = checkins.NewRepository(c.Pool)
	c.BillingRepo = billing.NewRepository(c.Pool)
	c.LiveRepo = live.NewRepository(c.Pool)
}

func (c *Container) initServices() error {
	// Messaging
	emailProvider := messaging.NewResendProvider(
		c.Config.Resend.APIKey,
		c.Config.Resend.FromEmail,
	)
	emailConfig := messaging.EmailConfig{
		FrontendURL:        c.Config.Resend.FrontendURL,
		PatientPortalURL:   c.Config.Resend.PatientPortalURL,
		PhysicianPortalURL: c.Config.Resend.PhysicianPortalURL,
		BackendURL:         c.Config.Resend.BackendURL,
		EmailAssetsBaseURL: c.Config.Resend.EmailAssetsBaseURL,
		SenderName:         c.Config.Resend.SenderName,
		SenderDesignation:  c.Config.Resend.SenderDesignation,
		DiscordLink:        c.Config.Resend.DiscordLink,
		CompanyName:        c.Config.Resend.CompanyName,
		CompanyAddress:     c.Config.Resend.CompanyAddress,
		SupportEmail:       c.Config.Resend.SupportEmail,
		LogoURL:            c.Config.Resend.LogoURL,
	}
	messagingService, err := messaging.NewService(emailProvider, emailConfig)
	if err != nil {
		return fmt.Errorf("create messaging service: %w", err)
	}
	c.MessagingService = messagingService

	// Transactor runs multi-write operations (password reset, approve, physician
	// provisioning) atomically. Shared by any service that needs a transaction.
	transactor := txn.New(c.Pool)

	// Auth
	authProvider := auth.NewJWTProvider(c.Config.JWT.SecretKey)
	c.AuthService = auth.NewService(
		c.UserRepo,
		c.RefreshTokenRepo,
		c.PasswordResetTokenRepo,
		c.EmailVerificationRepo,
		authProvider,
		c.MessagingService,
		transactor,
		c.Config.Server.Env,
	)

	// User
	c.UserService = user.NewService(c.UserRepo)

	// Physicians — the provisioner wires auth hashing + user creation into the
	// physicians service without the physicians package importing either.
	provisioner := newPhysicianProvisioner(authProvider, c.UserRepo, c.RefreshTokenRepo)
	c.PhysiciansService = physicians.NewService(c.PhysiciansRepo, provisioner, transactor)

	// Payments gateway (Stripe). Constructed here so both the intake checkout and
	// the case-reject refund share one instance. Safe with empty keys — calls fail
	// at request time, so the app still boots without Stripe configured.
	c.PaymentsGateway = payments.NewStripeGateway(c.Config.Stripe.SecretKey, c.Config.Stripe.WebhookSecret)

	// Cases — the case service reads patient/intake data via PatientsRepo, resolves
	// a physician's licensed states via the physicians service, and refunds the
	// subscription behind a rejected case via the payments gateway.
	c.CasesService = cases.NewService(
		c.CasesRepo,
		c.PatientsRepo,
		physicianDirectory{physicians: c.PhysiciansService},
		c.PharmaciesRepo,
		c.PrescriptionsRepo,
		c.PharmacyOrdersRepo,
		c.PaymentsGateway,
		c.SubscriptionsRepo,
		transactor,
		c.Config.Stripe.ProductID,
		c.Config.Server.Env,
		c.MessagingService,
	)

	// Meta Conversions API tracker — gated by META_SEND_CONVERSIONS (off by default,
	// so every Track call is a no-op until the flag is flipped).
	c.MetaTracker = meta.NewTracker(meta.Config{
		PixelID:       c.Config.Meta.PixelID,
		AccessToken:   c.Config.Meta.AccessToken,
		APIVersion:    c.Config.Meta.APIVersion,
		TestEventCode: c.Config.Meta.TestEventCode,
		Enabled:       c.Config.Meta.SendConversions,
	})

	// Intake — the client-side funnel. Provisions patient accounts at submit
	// (user + patient + intake + case rows) and mints the auto-login session via
	// the JWT provider, all without the intake package importing auth.
	c.IntakeService = intake.NewService(
		c.CasesRepo,
		c.PatientsRepo,
		c.UserRepo,
		c.SubscriptionsRepo,
		c.LeadsRepo,
		c.PricingRepo,
		c.PhysiciansRepo,
		intakeSessionIssuer{authProvider: authProvider},
		transactor,
		c.MessagesRepo,
		c.PaymentsGateway,
		c.Config.Stripe.ProductID,
		c.AttributionRepo,
		c.MetaTracker,
		c.PrescriptionsRepo,
		c.PharmacyOrdersRepo,
		c.BillingRepo,
		c.MessagingService,
	)

	// Messages — patient <-> physician thread + attachments (S3).
	c.StorageStore = storage.NewStore(storage.Config{
		Bucket:          c.Config.Storage.Bucket,
		Region:          c.Config.Storage.Region,
		AccessKeyID:     c.Config.Storage.AccessKeyID,
		SecretAccessKey: c.Config.Storage.SecretAccessKey,
		Endpoint:        c.Config.Storage.Endpoint,
		MaxBytes:        c.Config.Storage.MaxBytes,
	})
	c.MessagesService = messages.NewService(c.MessagesRepo, c.PatientsRepo, c.PhysiciansService, c.StorageStore)

	// Check-ins — the 90-day continuation check-in. Resolves the signed-in patient via
	// the patients repository, and license-scopes the physician queue via the physician
	// directory (same adapter the cases queue uses).
	c.CheckInsService = checkins.NewService(c.CheckInsRepo, c.PatientsRepo, physicianDirectory{physicians: c.PhysiciansService}, c.CasesService)

	// Live View — reads current on-site presence from PostHog (already capturing
	// pageviews with GeoIP). Presence is ephemeral, so nothing is stored here.
	c.LiveGateway = live.NewGateway(live.Config{
		APIKey:    c.Config.PostHog.APIKey,
		ProjectID: c.Config.PostHog.ProjectID,
		Host:      c.Config.PostHog.Host,
	})

	// Admin — read-only oversight over patients/cases/subscriptions.
	c.AdminService = admin.NewService(c.AdminRepo, c.SubscriptionsRepo)

	// LifeFile gateway — shared by the inbound Data Push webhook (ParseWebhook)
	// and the outbox transmitter (SubmitOrder, gated behind LIFEFILE_SUBMIT_ENABLED).
	c.LifeFileGateway = pharmacygateway.NewLifeFileGateway(pharmacygateway.LifeFileConfig{
		BaseURL:      c.Config.LifeFile.BaseURL,
		APIUsername:  c.Config.LifeFile.APIUsername,
		APIPassword:  c.Config.LifeFile.APIPassword,
		VendorID:     c.Config.LifeFile.VendorID,
		LocationID:   c.Config.LifeFile.LocationID,
		APINetworkID: c.Config.LifeFile.APINetworkID,
		PracticeID:   c.Config.LifeFile.PracticeID,
		PayorType:    "doc", // Your Company pays LifeFile wholesale, bills the patient itself (cash-pay). Confirmed.
		TestMode:     c.Config.LifeFile.TestMode,
	})
	c.LifeFileWebhookHandler = webhooks.NewLifeFileHandler(
		webhooks.NewVerifier(c.Pool),
		c.LifeFileGateway,
		c.PharmacyOrdersRepo,
		c.CasesRepo,
		c.PatientsRepo,
		c.MessagingService,
		"production",
	)

	// Stripe payment webhook: the source of truth that flips a subscription
	// pending→active and moves its case into the doctor's review queue.
	c.StripeWebhookHandler = webhooks.NewStripeHandler(
		c.PaymentsGateway,
		c.SubscriptionsRepo,
		c.CasesRepo,
		transactor,
		c.AttributionRepo,
		c.MetaTracker,
		c.PatientsRepo,
		c.PricingRepo,
		c.CasesService,
		c.MessagingService, // order confirmation
		c.MessagingService, // failed-renewal dunning
		c.AuthService,
		c.BillingRepo,
		c.Config.Meta.SendConversions,
	)

	return nil
}

// physicianDirectory adapts the physicians service to cases.PhysicianDirectory,
// exposing only the calling physician's active licensed states.
type physicianDirectory struct {
	physicians physicians.Service
}

func (d physicianDirectory) LicensedStates(ctx context.Context, userID uuid.UUID) ([]string, error) {
	phys, err := d.physicians.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	states := make([]string, 0, len(phys.Licenses))
	for _, l := range phys.Licenses {
		if l.Status == domain.PhysicianLicenseStatusActive {
			states = append(states, l.State)
		}
	}
	return states, nil
}

func (d physicianDirectory) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Physician, error) {
	return d.physicians.GetByUserID(ctx, userID)
}

// StartServices starts any background workers; they stop when ctx is cancelled
// at shutdown. The pharmacy outbox only runs when LIFEFILE_SUBMIT_ENABLED=true —
// keep it OFF until the live "Test Test" order has passed.
func (c *Container) StartServices(ctx context.Context) error {
	if c.Config.LifeFile.SubmitEnabled {
		transmitter := transmit.NewTransmitter(
			c.PharmacyOrdersRepo,
			c.PrescriptionsRepo,
			c.PatientsRepo,
			c.PhysiciansRepo,
			c.CasesRepo,
			c.LifeFileGateway,
		)
		w := worker.NewTickerWorker("pharmacy-outbox", 30*time.Second, transmitter.RunOnce)
		go w.Start(ctx)
		log.Println("pharmacy outbox worker: ENABLED (30s tick)")
	} else {
		log.Println("pharmacy outbox worker: disabled (LIFEFILE_SUBMIT_ENABLED=false)")
	}

	// Guidance-email safety net: a patient who never confirms delivery in the portal
	// still gets their first-injection email once the box has almost certainly landed.
	// Hourly is plenty — the window is measured in days.
	dw := worker.NewTickerWorker("delivery-email-fallback", time.Hour, c.IntakeService.SendDeliveryFallback)
	go dw.Start(ctx)
	log.Printf("delivery email fallback worker: ENABLED (1h tick, %dd window)", intake.DeliveryFallbackDays)

	return nil
}

func (c *Container) Close() error {
	if c.Pool != nil {
		c.Pool.Close()
	}
	return nil
}
