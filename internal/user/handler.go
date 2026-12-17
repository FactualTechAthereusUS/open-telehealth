package user

import (
	"errors"
	"net/http"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetProfile(c *gin.Context) {
	userID := middleware.MustParseUserID(c)

	user, err := h.service.GetProfile(c.Request.Context(), userID)
	if err != nil {
		h.handleUserError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Profile retrieved",
		dto.NewUserResponse(user),
	))
}

func (h *Handler) UpdateProfile(c *gin.Context) {
	var req dto.UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest,
			"Invalid request body",
			dto.ErrCodeValidation,
			err.Error(),
		))
		return
	}

	userID := middleware.MustParseUserID(c)

	user, err := h.service.UpdateProfile(c.Request.Context(), userID, UpdateParams{
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		Phone:       req.Phone,
		Country:     req.Country,
		DateOfBirth: req.DateOfBirth,
		AvatarURL:   req.AvatarURL,
	})
	if err != nil {
		h.handleUserError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Profile updated",
		dto.NewUserResponse(user),
	))
}

func (h *Handler) handleUserError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(
			http.StatusNotFound, "User not found", dto.ErrCodeUserNotFound, err.Error(),
		))
	default:
		c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(
			http.StatusInternalServerError, "Internal server error", dto.ErrCodeInternalError, err.Error(),
		))
	}
}
