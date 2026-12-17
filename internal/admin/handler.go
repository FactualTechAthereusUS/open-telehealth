package admin

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) ListCases(c *gin.Context) {
	limit, offset := pagination(c)
	status := optionalQuery(c, "status")
	res, err := h.service.ListCases(c.Request.Context(), status, limit, offset)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

func (h *Handler) GetCase(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid case id", dto.ErrCodeValidation, err.Error()))
		return
	}
	res, err := h.service.GetCase(c.Request.Context(), id)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

// ListPatients supports ?search, ?status, ?sort_key, ?sort_dir, ?limit, ?offset.
// Search/filter/sort all run in SQL because the roster paginates — doing any of
// them client-side would only ever order or filter the current page.
func (h *Handler) ListPatients(c *gin.Context) {
	limit, offset := pagination(c)
	res, err := h.service.ListPatients(c.Request.Context(), PatientListFilter{
		Search:  optionalQuery(c, "search"),
		Status:  optionalQuery(c, "status"),
		Segment: optionalQuery(c, "segment"),
		SortKey: c.Query("sort_key"),
		SortDir: c.Query("sort_dir"),
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

func (h *Handler) GetPatient(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid patient id", dto.ErrCodeValidation, err.Error()))
		return
	}
	res, err := h.service.GetPatient(c.Request.Context(), id)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

func (h *Handler) ListSubscriptions(c *gin.Context) {
	limit, offset := pagination(c)
	res, err := h.service.ListSubscriptions(c.Request.Context(), limit, offset)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

// ListOrders supports ?state, ?pharmacy, ?search, ?limit, ?offset. state is one
// of the six resolved order states; anything else simply matches nothing.
func (h *Handler) ListOrders(c *gin.Context) {
	limit, offset := pagination(c)
	res, err := h.service.ListOrders(c.Request.Context(), OrderListFilter{
		State:    optionalQuery(c, "state"),
		Pharmacy: optionalQuery(c, "pharmacy"),
		Search:   optionalQuery(c, "search"),
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

func pagination(c *gin.Context) (limit, offset int32) {
	limit = defaultLimit
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 {
		if v > maxLimit {
			v = maxLimit
		}
		limit = int32(v)
	}
	if v, err := strconv.Atoi(c.Query("offset")); err == nil && v >= 0 {
		offset = int32(v)
	}
	return limit, offset
}

func optionalQuery(c *gin.Context, key string) *string {
	if v := c.Query(key); v != "" {
		return &v
	}
	return nil
}

func (h *Handler) handleErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrCaseNotFound), errors.Is(err, domain.ErrPatientNotFound), errors.Is(err, domain.ErrIntakeNotFound), errors.Is(err, domain.ErrPharmacyNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(http.StatusNotFound, "Not found", dto.ErrCodeCaseNotFound, err.Error()))
	case errors.Is(err, domain.ErrValidationFailed):
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request", dto.ErrCodeValidation, err.Error()))
	default:
		c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(http.StatusInternalServerError, "Something went wrong", dto.ErrCodeInternalError, err.Error()))
	}
}
