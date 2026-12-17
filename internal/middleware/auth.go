package middleware

import (
	"net/http"
	"strings"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	ContextKeyUserID    = "user_id"
	ContextKeyUserEmail = "user_email"
	ContextKeyUserRole  = "user_role"

	// SessionCookieName is the LEGACY single session cookie. It is no longer set —
	// sessions are now named per role (see SessionCookieNameForRole). Cookies ignore
	// port, so every localhost portal shares one jar; a single shared name let a
	// physician login overwrite a patient session (and vice-versa), 403-ing the
	// other portal. Kept only so logout can still expire a stale pre-split cookie.
	SessionCookieName = "bl_session"

	// SessionCookiePrefix + role = the per-role session cookie name, e.g.
	// "bl_session_patient". Each portal reads only its own role's cookie, so two
	// roles can coexist in the same cookie jar without overwriting each other.
	SessionCookiePrefix = "bl_session_"
)

// SessionCookieNameForRole returns the session cookie name for a role, e.g.
// "bl_session_patient". Written at login (by the authenticated user's role) and at
// checkout auto-login (always patient); read by the role-scoped auth middleware.
func SessionCookieNameForRole(role string) string {
	return SessionCookiePrefix + role
}

// AllSessionCookieNames is every per-role session cookie — used by the role-agnostic
// middleware (logout / uploads / users) to find whichever session the caller holds,
// and by logout to clear them all.
var AllSessionCookieNames = []string{
	SessionCookieNameForRole("patient"),
	SessionCookieNameForRole("physician"),
	SessionCookieNameForRole("admin"),
}

// TokenValidator is implemented by anything that can verify an access token.
// The auth.Service implements this — middleware doesn't depend on auth package.
type TokenValidator interface {
	ValidateAccessToken(token string) (*domain.AuthClaims, error)
}

// AuthMiddleware enforces a valid access token — Bearer header first, then ANY
// per-role session cookie. Use on routes reachable by more than one role (logout,
// uploads, /users/*); RequireRole still gates the role-specific ones.
func AuthMiddleware(validator TokenValidator) gin.HandlerFunc {
	return authMiddleware(validator, AllSessionCookieNames)
}

// AuthMiddlewareForRole is AuthMiddleware scoped to ONE role's session cookie. Role
// groups use it so a coexisting other-role cookie in the same jar is never picked —
// that's what stops a physician login from 403-ing the patient portal.
func AuthMiddlewareForRole(validator TokenValidator, role string) gin.HandlerFunc {
	return authMiddleware(validator, []string{SessionCookieNameForRole(role)})
}

func authMiddleware(validator TokenValidator, cookieNames []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := extractToken(c, cookieNames)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, dto.NewErrorResponse(
				http.StatusUnauthorized,
				"Authentication required",
				dto.ErrCodeUnauthorized,
				"Missing or malformed credentials",
			))
			return
		}

		claims, err := validator.ValidateAccessToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, dto.NewErrorResponse(
				http.StatusUnauthorized,
				"Invalid or expired token",
				dto.ErrCodeInvalidToken,
				err.Error(),
			))
			return
		}

		c.Set(ContextKeyUserID, claims.UserID)
		c.Set(ContextKeyUserEmail, claims.Email)
		c.Set(ContextKeyUserRole, claims.Role)

		c.Next()
	}
}

// extractToken pulls the access token from the Bearer header, falling back to the
// first present cookie in cookieNames (order = priority). Returns false if neither
// yields a usable token.
func extractToken(c *gin.Context, cookieNames []string) (string, bool) {
	if authHeader := c.GetHeader("Authorization"); authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" && parts[1] != "" {
			return parts[1], true
		}
		return "", false
	}
	for _, name := range cookieNames {
		if cookie, err := c.Cookie(name); err == nil && cookie != "" {
			return cookie, true
		}
	}
	return "", false
}

func GetUserIDFromContext(c *gin.Context) string {
	if userID, exists := c.Get(ContextKeyUserID); exists {
		return userID.(string)
	}
	return ""
}

func GetUserEmailFromContext(c *gin.Context) string {
	if email, exists := c.Get(ContextKeyUserEmail); exists {
		return email.(string)
	}
	return ""
}

func GetUserRoleFromContext(c *gin.Context) string {
	if role, exists := c.Get(ContextKeyUserRole); exists {
		return role.(string)
	}
	return ""
}

// MustParseUserID returns the user UUID from the gin context. Returns the zero
// UUID if absent or unparseable — only call from handlers behind AuthMiddleware.
func MustParseUserID(c *gin.Context) uuid.UUID {
	userID := GetUserIDFromContext(c)
	uid, _ := uuid.Parse(userID)
	return uid
}

func MustParseUUID(s string) uuid.UUID {
	uid, _ := uuid.Parse(s)
	return uid
}

// ApiKeyMiddleware protects internal endpoints with a static shared secret.
// Use for endpoints called by internal services or test fixtures, never for users.
func ApiKeyMiddleware(apiKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		providedKey := c.GetHeader("X-API-Key")
		if providedKey == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, dto.NewErrorResponse(
				http.StatusUnauthorized,
				"API key is required",
				dto.ErrCodeUnauthorized,
				"Missing X-API-Key header",
			))
			return
		}

		if providedKey != apiKey {
			c.AbortWithStatusJSON(http.StatusUnauthorized, dto.NewErrorResponse(
				http.StatusUnauthorized,
				"Invalid API key",
				dto.ErrCodeUnauthorized,
				"The provided API key is invalid",
			))
			return
		}

		c.Next()
	}
}

// RoleMiddleware restricts a route to users with one of the given roles.
// Must be chained AFTER AuthMiddleware.
func RoleMiddleware(allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole := GetUserRoleFromContext(c)
		if userRole == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, dto.NewErrorResponse(
				http.StatusUnauthorized,
				"User role not found",
				dto.ErrCodeUnauthorized,
				"Authentication required",
			))
			return
		}

		for _, role := range allowedRoles {
			if userRole == role {
				c.Next()
				return
			}
		}

		c.AbortWithStatusJSON(http.StatusForbidden, dto.NewErrorResponse(
			http.StatusForbidden,
			"Access denied",
			dto.ErrCodeForbidden,
			"You do not have permission to access this resource",
		))
	}
}

// RequireRole is an alias for RoleMiddleware. Reads more naturally at the route
// definition site (e.g. middleware.RequireRole("admin")).
func RequireRole(roles ...string) gin.HandlerFunc {
	return RoleMiddleware(roles...)
}
