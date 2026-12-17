package auth

import (
	"errors"
	"net/http"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service        Service
	cookieDomain   string
	cookieSecure   bool
	cookieSameSite http.SameSite
}

func NewHandler(service Service, cookieDomain string, cookieSecure bool, cookieSameSite http.SameSite) *Handler {
	return &Handler{
		service:        service,
		cookieDomain:   cookieDomain,
		cookieSecure:   cookieSecure,
		cookieSameSite: cookieSameSite,
	}
}

// setSessionCookie plants the bl_session httpOnly cookie (same attributes Logout
// clears it with). Browser clients authenticate via this cookie, so no token is
// persisted in JS-readable localStorage.
func (h *Handler) setSessionCookie(c *gin.Context, token string, maxAge int, role string) {
	c.SetSameSite(h.cookieSameSite)
	c.SetCookie(middleware.SessionCookieNameForRole(role), token, maxAge, "/", h.cookieDomain, h.cookieSecure, true)
}

// =============================================================================
// PUBLIC ENDPOINTS
// =============================================================================

func (h *Handler) Signup(c *gin.Context) {
	var req dto.SignupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest,
			"Invalid request body",
			dto.ErrCodeValidation,
			err.Error(),
		))
		return
	}

	user, err := h.service.Register(c.Request.Context(), req.Email, req.Password, req.FirstName, req.LastName)
	if err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.NewSuccessResponse(
		http.StatusCreated,
		"Registration successful. Please check your email to verify your account.",
		dto.SignupResponse{
			User:    dto.NewUserResponseMinimal(user),
			Message: "Verification email sent",
		},
	))
}

func (h *Handler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	deviceInfo, ipAddress, userAgent := extractClientInfo(c)

	user, tokens, err := h.service.Login(c.Request.Context(), req.Email, req.Password, deviceInfo, ipAddress, userAgent)
	if err != nil {
		h.handleAuthError(c, err)
		return
	}

	// Cookie-only auth: plant the per-role session cookie (bl_session_<role>) so the
	// browser authenticates via the cookie (no token persisted in JS-readable
	// storage). Naming it by role keeps a physician/admin login from overwriting a
	// patient session that shares the same localhost cookie jar.
	h.setSessionCookie(c, tokens.AccessToken, int(tokens.ExpiresIn), string(user.Role))

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Login successful",
		dto.AuthResponse{
			User: dto.NewUserResponse(user),
			Tokens: dto.TokensResponse{
				AccessToken:  tokens.AccessToken,
				RefreshToken: tokens.RefreshToken,
				ExpiresIn:    tokens.ExpiresIn,
			},
		},
	))
}

func (h *Handler) Refresh(c *gin.Context) {
	var req dto.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	deviceInfo, ipAddress, userAgent := extractClientInfo(c)

	tokens, err := h.service.RefreshTokens(c.Request.Context(), req.RefreshToken, deviceInfo, ipAddress, userAgent)
	if err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Tokens refreshed",
		dto.RefreshResponse{
			Tokens: dto.TokensResponse{
				AccessToken:  tokens.AccessToken,
				RefreshToken: tokens.RefreshToken,
				ExpiresIn:    tokens.ExpiresIn,
			},
		},
	))
}

// ForgotPassword serves the patient portal; PhysicianForgotPassword serves the
// physician portal. Same flow — the portal only decides which frontend the
// reset link in the email points to.
func (h *Handler) ForgotPassword(c *gin.Context) {
	h.forgotPassword(c, "patient")
}

func (h *Handler) PhysicianForgotPassword(c *gin.Context) {
	h.forgotPassword(c, "physician")
}

func (h *Handler) forgotPassword(c *gin.Context, portal string) {
	var req dto.ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	if err := h.service.ForgotPassword(c.Request.Context(), req.Email, portal); err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"If an account with that email exists, a reset link has been sent.",
		nil,
	))
}

// SetupPasswordRequest emails a first-time set-password link for an account that
// was auto-provisioned without a password (patient created at checkout).
func (h *Handler) SetupPasswordRequest(c *gin.Context) {
	var req dto.ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	if err := h.service.SetupPasswordRequest(c.Request.Context(), req.Email); err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"If an account needs a password, a setup link has been sent.",
		nil,
	))
}

func (h *Handler) ResetPassword(c *gin.Context) {
	var req dto.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	if err := h.service.ResetPassword(c.Request.Context(), req.Token, req.NewPassword); err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Password reset successful. Please log in with your new password.",
		nil,
	))
}

func (h *Handler) VerifyEmail(c *gin.Context) {
	var req dto.VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	user, err := h.service.VerifyEmail(c.Request.Context(), req.Token)
	if err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Email verified successfully",
		dto.VerifyEmailResponse{
			User: dto.VerifyEmailUserResponse{
				ID:            user.ID.String(),
				Email:         user.Email,
				EmailVerified: user.EmailVerified,
			},
			Message: "Welcome!",
		},
	))
}

func (h *Handler) ResendVerification(c *gin.Context) {
	var req dto.ResendVerificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	if err := h.service.ResendVerification(c.Request.Context(), req.Email); err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"If an unverified account with that email exists, a verification email has been sent.",
		nil,
	))
}

// =============================================================================
// PROTECTED ENDPOINTS (require AuthMiddleware)
// =============================================================================

func (h *Handler) Logout(c *gin.Context) {
	// refresh_token is optional: a cookie-only session (intake/checkout) has none.
	// A missing/empty body is fine — clearing the session cookie below is what
	// actually ends such a session.
	var req dto.LogoutRequest
	_ = c.ShouldBindJSON(&req)

	// Best-effort revoke of the refresh token when one was supplied. Logout must
	// stay idempotent — an already-revoked/unknown token must not block clearing
	// the cookie, or the user gets stuck "logged in".
	if req.RefreshToken != "" {
		_ = h.service.Logout(c.Request.Context(), req.RefreshToken)
	}

	// Expire every per-role session cookie (Max-Age -1 = delete now), plus the legacy
	// pre-split name. Logout is role-agnostic and clearing an absent cookie is a
	// no-op, so wiping all of them keeps a stuck browser recoverable.
	c.SetSameSite(h.cookieSameSite)
	for _, name := range middleware.AllSessionCookieNames {
		c.SetCookie(name, "", -1, "/", h.cookieDomain, h.cookieSecure, true)
	}
	c.SetCookie(middleware.SessionCookieName, "", -1, "/", h.cookieDomain, h.cookieSecure, true)

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Logged out successfully",
		dto.LogoutResponse{Message: "Session ended"},
	))
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req dto.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	userID := middleware.GetUserIDFromContext(c)
	if err := h.service.ChangePassword(c.Request.Context(), userID, req.CurrentPassword, req.NewPassword); err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Password changed successfully",
		nil,
	))
}

// SetPassword sets a first-time password for the authenticated caller (a checkout-
// provisioned patient with no password yet). Auth comes from the bl_session cookie
// / Bearer token; there is no current-password step.
func (h *Handler) SetPassword(c *gin.Context) {
	var req dto.SetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	userID := middleware.GetUserIDFromContext(c)
	if err := h.service.SetPassword(c.Request.Context(), userID, req.NewPassword); err != nil {
		h.handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Password set successfully",
		nil,
	))
}

// =============================================================================
// HELPERS
// =============================================================================

func extractClientInfo(c *gin.Context) (deviceInfo, ipAddress, userAgent string) {
	deviceInfo = c.GetHeader("X-Device-Info")
	ipAddress = c.ClientIP()
	userAgent = c.Request.UserAgent()
	return
}

// handleAuthError maps domain errors to HTTP responses with proper codes.
// Centralised so handlers stay flat and the mapping is consistent.
func (h *Handler) handleAuthError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		c.JSON(http.StatusUnauthorized, dto.NewErrorResponse(
			http.StatusUnauthorized, "Invalid credentials", dto.ErrCodeInvalidCreds, err.Error(),
		))
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(
			http.StatusConflict, "Email already registered", dto.ErrCodeEmailExists, err.Error(),
		))
	case errors.Is(err, domain.ErrUserNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(
			http.StatusNotFound, "User not found", dto.ErrCodeUserNotFound, err.Error(),
		))
	case errors.Is(err, domain.ErrAccountSuspended):
		c.JSON(http.StatusForbidden, dto.NewErrorResponse(
			http.StatusForbidden, "Account suspended", dto.ErrCodeAccountSuspended, err.Error(),
		))
	case errors.Is(err, domain.ErrAccountBanned):
		c.JSON(http.StatusForbidden, dto.NewErrorResponse(
			http.StatusForbidden, "Account banned", dto.ErrCodeAccountBanned, err.Error(),
		))
	case errors.Is(err, domain.ErrInvalidToken),
		errors.Is(err, domain.ErrTokenExpired),
		errors.Is(err, domain.ErrTokenRevoked),
		errors.Is(err, domain.ErrTokenUsed):
		c.JSON(http.StatusUnauthorized, dto.NewErrorResponse(
			http.StatusUnauthorized, "Invalid or expired token", dto.ErrCodeInvalidToken, err.Error(),
		))
	case errors.Is(err, domain.ErrAlreadyVerified):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(
			http.StatusConflict, "Email already verified", dto.ErrCodeAlreadyVerified, err.Error(),
		))
	case errors.Is(err, domain.ErrIncorrectPassword):
		// 400, NOT 401: the session is fine, only the typed current password is
		// wrong. A 401 makes the api-client treat it as an expired session and
		// log the user out mid password-change.
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Current password is incorrect", dto.ErrCodeIncorrectPassword, err.Error(),
		))
	case errors.Is(err, domain.ErrPasswordChangeNotAllowed):
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Password change not allowed", dto.ErrCodePasswordChangeNotAllowed, err.Error(),
		))
	case errors.Is(err, domain.ErrPasswordTooShort),
		errors.Is(err, domain.ErrPasswordTooLong),
		errors.Is(err, domain.ErrPasswordNoUppercase),
		errors.Is(err, domain.ErrPasswordNoLowercase),
		errors.Is(err, domain.ErrPasswordNoNumber),
		errors.Is(err, domain.ErrPasswordNoSpecial):
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Password does not meet requirements", dto.ErrCodeWeakPassword, err.Error(),
		))
	case errors.Is(err, domain.ErrRateLimited):
		c.JSON(http.StatusTooManyRequests, dto.NewErrorResponse(
			http.StatusTooManyRequests, "Too many requests", dto.ErrCodeRateLimited, err.Error(),
		))
	default:
		c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(
			http.StatusInternalServerError, "Internal server error", dto.ErrCodeInternalError, err.Error(),
		))
	}
}
