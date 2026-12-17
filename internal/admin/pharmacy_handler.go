package admin

import (
	"net/http"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"

	"github.com/gin-gonic/gin"
)

// pharmacyOrderLimit caps the per-partner fulfillment table. The console shows a
// recent-activity list, not a paginated archive.
const pharmacyOrderLimit = 50

func (h *Handler) ListPharmacies(c *gin.Context) {
	res, err := h.service.ListPharmacies(c.Request.Context())
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

func (h *Handler) ListPharmacyOrders(c *gin.Context) {
	limit, _ := pagination(c)
	if limit > pharmacyOrderLimit {
		limit = pharmacyOrderLimit
	}
	res, err := h.service.ListPharmacyOrders(c.Request.Context(), c.Param("code"), limit)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}

// SetPharmacyStatus pauses or resumes routing to a partner. This is the only
// write on the admin oversight surface, and it has a live effect: 'inactive'
// stops the resolver selecting the partner for new prescriptions.
func (h *Handler) SetPharmacyStatus(c *gin.Context) {
	var body struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid body", dto.ErrCodeValidation, err.Error()))
		return
	}
	res, err := h.service.SetPharmacyStatus(c.Request.Context(), c.Param("code"), body.Status)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", res))
}
