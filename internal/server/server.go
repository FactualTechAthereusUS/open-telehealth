package server

import (
	"context"
	"net/http"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/api/routes"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/container"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/intake"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/service/messaging"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

type Server struct {
	httpServer *http.Server
}

func New(c *container.Container) *Server {
	gin.SetMode(gin.ReleaseMode)

	// gin.New() instead of gin.Default() so we control the middleware order:
	// recovery first (so it catches everything else), then the request logger,
	// then CORS.
	router := gin.New()

	router.Use(middleware.Recovery())

	// Structured access log (one slog JSON line per request) — replaces
	// gin.Logger(), whose plain-text [GIN] lines bypassed slog entirely.
	router.Use(middleware.AccessLog())

	// Optional verbose dev logger (full body capture). Toggle via LOG_REQUESTS.
	if c.Config.Server.LogRequests {
		router.Use(middleware.RequestLogger())
	}

	router.Use(cors.New(cors.Config{
		AllowOrigins:     c.Config.Server.AllowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-API-Key", "X-Device-Info"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	messaging.RegisterAssetRoutes(router)

	router.GET("/health", healthHandler)

	routes.RegisterV1Routes(router, routes.V1Services{
		Auth:       c.AuthService,
		User:       c.UserService,
		Physicians: c.PhysiciansService,
		Cases:      c.CasesService,
		Intake:     c.IntakeService,
		IntakeCookie: intake.CookieOptions{
			Domain:   c.Config.Cookie.Domain,
			Secure:   c.Config.Cookie.Secure,
			SameSite: intake.ParseSameSite(c.Config.Cookie.SameSite),
		},
		Admin:           c.AdminService,
		AdminSecretKey:  c.Config.Admin.SignupSecretKey,
		LifeFileWebhook: c.LifeFileWebhookHandler,
		StripeWebhook:   c.StripeWebhookHandler,
		Messages:        c.MessagesService,
		Live:            c.LiveGateway,
		LiveRepo:        c.LiveRepo,
		CheckIns:        c.CheckInsService,
	})

	srv := &http.Server{
		Addr:         ":" + c.Config.Server.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return &Server{httpServer: srv}
}

func (s *Server) Start() error {
	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) Addr() string {
	return s.httpServer.Addr
}

func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "healthy",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}
