package physicians

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(c *gin.Context) {
	var req dto.CreatePhysicianRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	licenses := make([]LicenseInput, 0, len(req.Licenses))
	for _, l := range req.Licenses {
		licenses = append(licenses, LicenseInput{
			State:         l.State,
			LicenseNumber: l.LicenseNumber,
			ExpiresAt:     l.ExpiresAt,
		})
	}

	physician, tempPassword, err := h.service.CreatePhysician(c.Request.Context(), CreateInput{
		Email:       req.Email,
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		NPI:         req.NPI,
		DEA:         req.DEA,
		DEAExp:      req.DEAExp,
		Credentials: req.Credentials,
		Licenses:    licenses,
	})
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.NewSuccessResponse(
		http.StatusCreated,
		"Physician created",
		dto.NewCreatePhysicianResponse(physician, tempPassword),
	))
}

func (h *Handler) List(c *gin.Context) {
	limit := parseIntQuery(c, "limit", defaultListLimit)
	if limit > maxListLimit {
		limit = maxListLimit
	}
	offset := parseIntQuery(c, "offset", 0)

	physicians, err := h.service.List(c.Request.Context(), int32(limit), int32(offset))
	if err != nil {
		h.handleErr(c, err)
		return
	}

	items := make([]dto.PhysicianResponse, 0, len(physicians))
	for _, p := range physicians {
		items = append(items, dto.NewPhysicianResponse(p))
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Physicians retrieved",
		items,
	))
}

func (h *Handler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid physician id", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	physician, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Physician retrieved",
		dto.NewPhysicianResponse(physician),
	))
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req dto.AdminSetPhysicianPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	if err := h.service.SetPassword(c.Request.Context(), req.Email, req.NewPassword); err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Physician password updated",
		nil,
	))
}

func (h *Handler) GetMe(c *gin.Context) {
	userID := middleware.MustParseUserID(c)

	physician, err := h.service.GetByUserID(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Physician retrieved",
		dto.NewPhysicianResponse(physician),
	))
}

func (h *Handler) handleErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrPhysicianNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(
			http.StatusNotFound, "Physician not found", dto.ErrCodePhysicianNotFound, err.Error(),
		))
	case errors.Is(err, domain.ErrPhysicianAlreadyExists):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(
			http.StatusConflict, "Physician already exists", dto.ErrCodePhysicianAlreadyExists, err.Error(),
		))
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(
			http.StatusConflict, "Email already registered", dto.ErrCodeEmailExists, err.Error(),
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
	default:
		c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(
			http.StatusInternalServerError, "Internal server error", dto.ErrCodeInternalError, err.Error(),
		))
	}
}

func parseIntQuery(c *gin.Context, key string, def int) int {
	raw := c.Query(key)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return def
	}
	return v
}
