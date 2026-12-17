package auth

import (
	"net/http"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"

	"github.com/gin-gonic/gin"
)

// AdminHandler exposes endpoints that bootstrap admin accounts. The endpoint
// is gated behind a server-side secret (ADMIN_SECRET_KEY) so it can be left
// publicly routable without leaving admin signup wide open.
type AdminHandler struct {
	service        Service
	adminSecretKey string
}

func NewAdminHandler(service Service, adminSecretKey string) *AdminHandler {
	return &AdminHandler{
		service:        service,
		adminSecretKey: adminSecretKey,
	}
}

// AdminSignupKeyHeader carries the bootstrap secret that gates admin creation.
const AdminSignupKeyHeader = "X-Admin-Signup-Key"

func (h *AdminHandler) AdminSignup(c *gin.Context) {
	if h.adminSecretKey == "" || c.GetHeader(AdminSignupKeyHeader) != h.adminSecretKey {
		c.JSON(http.StatusForbidden, dto.NewErrorResponse(
			http.StatusForbidden,
			"Invalid secret key",
			dto.ErrCodeForbidden,
			"The provided secret key is invalid",
		))
		return
	}

	var req dto.AdminSignupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest,
			"Invalid request body",
			dto.ErrCodeValidation,
			err.Error(),
		))
		return
	}

	user, err := h.service.RegisterAdmin(c.Request.Context(), req.Email, req.Password, req.FirstName, req.LastName)
	if err != nil {
		// Reuse the public handler's mapper for consistency.
		(&Handler{service: h.service}).handleAuthError(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.NewSuccessResponse(
		http.StatusCreated,
		"Admin registration successful.",
		dto.SignupResponse{
			User:    dto.NewUserResponseMinimal(user),
			Message: "Admin account created (pre-verified)",
		},
	))
}
