package routes

import (
	"github.com/FactualTechAthereusUS/open-telehealth/internal/admin"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/auth"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/cases"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/checkins"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/intake"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/live"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/messages"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/physicians"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/user"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/webhooks"

	"github.com/gin-gonic/gin"
)

// V1Services bundles every service the v1 API needs. Keep this list flat —
// when you add a new domain (e.g. trading.Service), add it here and pass it
// in from server.go.
type V1Services struct {
	Auth            auth.Service
	User            user.Service
	Physicians      physicians.Service
	Cases           cases.Service
	Intake          intake.Service
	IntakeCookie    intake.CookieOptions
	Admin           admin.Service
	AdminSecretKey  string
	LifeFileWebhook *webhooks.LifeFileHandler
	StripeWebhook   *webhooks.StripeHandler
	Messages        messages.Service
	Live            *live.Gateway
	LiveRepo        live.Repository
	CheckIns        checkins.Service
}

func RegisterV1Routes(router *gin.Engine, services V1Services) {
	authHandler := auth.NewHandler(services.Auth, services.IntakeCookie.Domain, services.IntakeCookie.Secure, services.IntakeCookie.SameSite)
	authAdminHandler := auth.NewAdminHandler(services.Auth, services.AdminSecretKey)
	userHandler := user.NewHandler(services.User)
	physiciansHandler := physicians.NewHandler(services.Physicians)
	casesHandler := cases.NewHandler(services.Cases)
	intakeHandler := intake.NewHandler(services.Intake, services.IntakeCookie)
	adminHandler := admin.NewHandler(services.Admin)
	messagesHandler := messages.NewHandler(services.Messages)
	checkinsHandler := checkins.NewHandler(services.CheckIns)
	liveHandler := live.NewHandler(services.Live, services.LiveRepo)

	v1 := router.Group("/api/v1")

	// =====================================================================
	// PUBLIC AUTH ROUTES (no token required)
	// =====================================================================
	authPublic := v1.Group("/auth")
	{
		authPublic.POST("/signup", authHandler.Signup)
		authPublic.POST("/login", authHandler.Login)
		authPublic.POST("/refresh", authHandler.Refresh)
		authPublic.POST("/patient/forgot-password", authHandler.ForgotPassword)
		authPublic.POST("/physician/forgot-password", authHandler.PhysicianForgotPassword)
		authPublic.POST("/reset-password", authHandler.ResetPassword)
		authPublic.POST("/verify-email", authHandler.VerifyEmail)
		authPublic.POST("/resend-verification", authHandler.ResendVerification)
		authPublic.POST("/setup-password/request", authHandler.SetupPasswordRequest)
		authPublic.POST("/admin/signup", authAdminHandler.AdminSignup)
	}

	// =====================================================================
	// PUBLIC INTAKE ROUTE (client-side funnel)
	// The whole intake is collected in the browser and sent once here. Submit
	// provisions the patient account + case and sets the bl_session cookie
	// (auto-login). No server-side draft, no bl_draft cookie.
	// =====================================================================
	v1.POST("/intake/check-email", intakeHandler.CheckEmail)
	v1.POST("/intake/disqualify", intakeHandler.Disqualify)
	v1.POST("/intake/submit", intakeHandler.Submit)

	// Public price list — the checkout displays exactly what the server charges.
	v1.GET("/prices", intakeHandler.GetPrices)

	// =====================================================================
	// PHARMACY WEBHOOKS (inbound status pushes)
	// No JWT — authenticated by a per-pharmacy shared secret checked inside the
	// handler against pharmacy_webhook_tokens.
	// =====================================================================
	webhookGroup := v1.Group("/webhooks")
	{
		webhookGroup.POST("/lifefile/order-status", services.LifeFileWebhook.OrderStatus)
		// Stripe payment events. No JWT — authenticated by the Stripe-Signature header.
		webhookGroup.POST("/stripe", services.StripeWebhook.Handle)
	}

	// =====================================================================
	// PROTECTED AUTH ROUTES (Bearer token required)
	// =====================================================================
	authProtected := v1.Group("/auth")
	authProtected.Use(middleware.AuthMiddleware(services.Auth))
	{
		authProtected.POST("/logout", authHandler.Logout)
	}

	// NOTE: identity routes (/me, /set-password) are role-scoped under /patient,
	// /physician, /admin below — never a role-agnostic /users group. The old
	// /users/* group read the first cookie present (patient-first), so a stale
	// patient session on the shared domain could receive another role's password
	// set or leak the patient's identity. Same hazard class as the change-password
	// bug; both /me and /set-password are now gated per role.

	// =====================================================================
	// ADMIN-ONLY ROUTES (admin Bearer token or bl_session_admin cookie).
	// Add admin endpoints to this group as you build them.
	// =====================================================================
	admin := v1.Group("/admin")
	// Role-scoped: reads ONLY the admin session cookie (Bearer still takes
	// precedence), so a coexisting patient/physician cookie is never picked.
	admin.Use(middleware.AuthMiddlewareForRole(services.Auth, "admin"))
	admin.Use(middleware.RequireRole("admin"))
	{
		admin.GET("/me", userHandler.GetProfile)
		admin.POST("/set-password", authHandler.SetPassword)

		admin.POST("/physicians", physiciansHandler.Create)
		admin.GET("/physicians", physiciansHandler.List)
		admin.GET("/physicians/:id", physiciansHandler.Get)
		admin.POST("/physicians/change-password", physiciansHandler.ChangePassword)

		// Read-only oversight surfaces.
		admin.GET("/patients", adminHandler.ListPatients)
		admin.GET("/patients/:id", adminHandler.GetPatient)
		admin.GET("/cases", adminHandler.ListCases)
		admin.GET("/cases/:id", adminHandler.GetCase)
		admin.GET("/subscriptions", adminHandler.ListSubscriptions)
		admin.GET("/orders", adminHandler.ListOrders)
		admin.GET("/patients/:id/messages", messagesHandler.AdminGetThread)
		// Live View: who is on the site right now, from PostHog.
		admin.GET("/live", liveHandler.GetSnapshot)
		admin.GET("/pharmacies", adminHandler.ListPharmacies)
		admin.GET("/pharmacies/:code/orders", adminHandler.ListPharmacyOrders)
		// The one write here: pausing a partner stops the prescribing resolver
		// selecting it, so this is an operational switch, not a display flag.
		admin.PATCH("/pharmacies/:code", adminHandler.SetPharmacyStatus)
	}

	// =====================================================================
	// PATIENT ROUTES — everything the signed-in patient can reach.
	// Base: /api/v1/patient · Bearer token or bl_session cookie + patient role.
	// The actor is implicit in the prefix, so there's no "/me/" infix and no
	// patient id in the path. Add new patient endpoints here — the role gate is
	// automatic, so a physician/admin can never reach them.
	// =====================================================================
	patient := roleGroup(v1, "/patient", "patient", services.Auth)
	{
		// Account identity. Role-gated, so a non-patient gets 403 instead of the
		// role-agnostic /users/me — this is what stops the cross-portal name leak.
		patient.GET("/me", userHandler.GetProfile)
		// Role-scoped so only the patient session cookie can authenticate it —
		// a coexisting other-role cookie in the jar is never picked.
		patient.POST("/change-password", authHandler.ChangePassword)
		// First-time password for a checkout-provisioned (passwordless) patient.
		patient.POST("/set-password", authHandler.SetPassword)
		patient.GET("/case", intakeHandler.GetMyCase)
		patient.GET("/subscription", intakeHandler.GetMySubscription)
		patient.GET("/prescription", intakeHandler.GetMyPrescription)
		patient.GET("/shipment", intakeHandler.GetMyShipment)
		patient.GET("/shipments", intakeHandler.GetMyShipments)
		patient.POST("/shipments/:id/delivered", intakeHandler.ConfirmDelivery)
		patient.GET("/billing-history", intakeHandler.GetMyBillingHistory)
		patient.GET("/shipping-address", intakeHandler.GetMyShippingAddress)
		patient.PUT("/shipping-address", intakeHandler.UpdateMyShippingAddress)
		patient.PUT("/profile", intakeHandler.UpdateMyProfile)
		patient.GET("/cases", intakeHandler.GetMyCases)
		patient.GET("/cases/:id", intakeHandler.GetMyCaseDetail)
		patient.POST("/cases/:id/info-answer", intakeHandler.AnswerInfoRequest)
		patient.PUT("/intake", intakeHandler.UpdateMyIntake)
		patient.GET("/messages", messagesHandler.GetMyMessages)
		patient.POST("/messages", messagesHandler.SendMyMessage)
		patient.POST("/messages/read", messagesHandler.MarkMyRead)
		// 90-day continuation check-in: read the current pending one, submit answers.
		patient.GET("/check-in", checkinsHandler.GetMyCheckIn)
		patient.POST("/check-in", checkinsHandler.SubmitMyCheckIn)
		// The patient is already logged in from submit; this records the plan and
		// moves their case into the doctor's review queue.
		patient.POST("/checkout", intakeHandler.CompleteCheckout)
	}

	// =====================================================================
	// PHYSICIAN ROUTES — everything the signed-in physician can reach.
	// Base: /api/v1/physician · Bearer token + physician role.
	//   /me       = account identity (UserResponse), parallels /patient/me
	//   /profile  = clinical record (NPI/DEA/licenses)
	//   /cases/*  = the review QUEUE (other patients' cases assigned here) —
	//               different data from /patient/cases despite the shared word.
	// =====================================================================
	physician := roleGroup(v1, "/physician", "physician", services.Auth)
	{
		physician.GET("/me", userHandler.GetProfile)
		physician.GET("/profile", physiciansHandler.GetMe)
		// Role-scoped so the physician's first-login password change can never
		// land on another role's coexisting session cookie.
		physician.POST("/change-password", authHandler.ChangePassword)
		physician.POST("/set-password", authHandler.SetPassword)
		physician.GET("/cases", casesHandler.GetQueue)
		physician.GET("/cases/:id", casesHandler.Get)
		physician.GET("/cases/:id/review", casesHandler.GetReview)
		physician.POST("/cases/:id/approve", casesHandler.Approve)
		physician.POST("/cases/:id/reject", casesHandler.Reject)
		physician.POST("/cases/:id/request-info", casesHandler.RequestInfo)
		// Inbox + threads (thread key = an assigned patient).
		// Continuation check-ins: the queue of submitted check-ins to review + a
		// patient's full history for the modal.
		physician.GET("/check-ins", checkinsHandler.GetPhysicianQueue)
		physician.GET("/check-ins/:patientId", checkinsHandler.GetPatientCheckInHistory)
		physician.POST("/check-ins/:id/approve", checkinsHandler.ApproveCheckIn)
		physician.GET("/conversations", messagesHandler.GetInbox)
		physician.GET("/conversations/:patientId/messages", messagesHandler.GetThread)
		physician.POST("/conversations/:patientId/messages", messagesHandler.SendToPatient)
		physician.POST("/conversations/:patientId/read", messagesHandler.MarkThreadRead)
	}

	// Attachment presign — available to any authenticated sender (patient or physician).
	uploadsGroup := v1.Group("/uploads")
	uploadsGroup.Use(middleware.AuthMiddleware(services.Auth))
	{
		uploadsGroup.POST("/presign", messagesHandler.PresignUpload)
	}
}

// roleGroup builds a sub-group under v1 whose every route requires a valid token
// AND the given role. The role gate lives on the group, so any endpoint added to
// it is automatically scoped — a patient can never reach a physician route (and
// vice-versa). That's what keeps one portal's identity from leaking into another.
func roleGroup(v1 *gin.RouterGroup, prefix, role string, authSvc auth.Service) *gin.RouterGroup {
	g := v1.Group(prefix)
	// Read ONLY this role's session cookie (bl_session_<role>), so a coexisting
	// other-role cookie in the same localhost jar is never picked and can't 403 the
	// request. Bearer header still takes precedence for token-auth portals (admin).
	g.Use(middleware.AuthMiddlewareForRole(authSvc, role))
	g.Use(middleware.RequireRole(role))
	return g
}
