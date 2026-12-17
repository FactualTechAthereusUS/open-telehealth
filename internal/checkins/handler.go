package checkins

import (
	"errors"
	"net/http"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler { return &Handler{service: service} }

// GetMyCheckIn (GET /patient/check-in) returns the patient's current pending check-in
// plus the question set to answer. 404 when nothing is due.
func (h *Handler) GetMyCheckIn(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	view, err := h.service.GetMyCheckIn(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewCheckInResponse(view.CheckIn, toQuestionResponses(view.Questions))))
}

// SubmitMyCheckIn (POST /patient/check-in) submits the patient's pending check-in.
func (h *Handler) SubmitMyCheckIn(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	var req dto.SubmitCheckInRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request", dto.ErrCodeValidation, err.Error()))
		return
	}
	ci, err := h.service.SubmitMyCheckIn(c.Request.Context(), userID, req.Answers)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Check-in submitted", dto.NewCheckInResponse(ci, nil)))
}

// GetPhysicianQueue (GET /physician/check-ins) returns the signed-in physician's
// continuation queue — submitted check-ins for patients in their licensed states.
func (h *Handler) GetPhysicianQueue(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	items, err := h.service.ListForPhysician(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	out := make([]dto.PhysicianCheckInItemResponse, 0, len(items))
	for _, it := range items {
		out = append(out, toPhysicianItemResponse(it))
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", out))
}

// GetPatientCheckInHistory (GET /physician/check-ins/:patientId) returns a patient's
// full check-in history (newest first) for the modal. 403 if outside the physician's scope.
func (h *Handler) GetPatientCheckInHistory(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	patientID, err := uuid.Parse(c.Param("patientId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid patient id", dto.ErrCodeValidation, err.Error()))
		return
	}
	history, err := h.service.GetPatientHistoryForPhysician(c.Request.Context(), userID, patientID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	out := make([]dto.CheckInResponse, 0, len(history))
	for _, ci := range history {
		out = append(out, dto.NewCheckInResponse(ci, nil))
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", out))
}

// ApproveCheckIn (POST /physician/check-ins/:id/approve) is the continuation approval:
// it signs + ships the box the patient's check-in gates and marks the check-in reviewed.
func (h *Handler) ApproveCheckIn(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	checkInID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid check-in id", dto.ErrCodeValidation, err.Error()))
		return
	}
	ci, err := h.service.ApproveCheckIn(c.Request.Context(), userID, checkInID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Check-in approved", dto.NewCheckInResponse(ci, nil)))
}

// toPhysicianItemResponse maps a queue item to its DTO, computing weight-since-start.
// Lives in the handler (not dto) so the dto package never imports checkins.
func toPhysicianItemResponse(it PhysicianQueueItem) dto.PhysicianCheckInItemResponse {
	resp := dto.PhysicianCheckInItemResponse{
		CheckInID:        it.CheckInID.String(),
		PatientID:        it.PatientID.String(),
		PatientName:      it.PatientName,
		State:            it.State,
		Product:          it.Product,
		DoseStrength:     it.DoseStrength,
		BoxSequence:      it.BoxSequence,
		CycleIndex:       it.CycleIndex,
		SubmittedAt:      it.SubmittedAt,
		BaselineWeightLb: it.BaselineWeightLb,
		CurrentWeightLb:  it.CurrentWeightLb,
	}
	if it.BaselineWeightLb != nil && it.CurrentWeightLb != nil {
		change := *it.CurrentWeightLb - *it.BaselineWeightLb
		resp.WeightChangeLb = &change
	}
	return resp
}

func (h *Handler) handleErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrCheckInNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(http.StatusNotFound, "No check-in due", dto.ErrCodeCheckInNotFound, err.Error()))
	case errors.Is(err, domain.ErrHeldBoxNotFound):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(http.StatusConflict, "Box payment not received yet", dto.ErrCodeHeldBoxNotFound, err.Error()))
	case errors.Is(err, domain.ErrCaseClaimedByAnother):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(http.StatusConflict, "This patient is assigned to another physician", dto.ErrCodeCaseClaimed, err.Error()))
	case errors.Is(err, domain.ErrCaseAlreadyDecided):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(http.StatusConflict, "Box already released", dto.ErrCodeCaseAlreadyDecided, err.Error()))
	case errors.Is(err, domain.ErrNoEligiblePharmacy):
		c.JSON(http.StatusUnprocessableEntity, dto.NewErrorResponse(http.StatusUnprocessableEntity, "No pharmacy serves this state", dto.ErrCodeNoEligiblePharmacy, err.Error()))
	case errors.Is(err, domain.ErrPatientNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(http.StatusNotFound, "Patient not found", dto.ErrCodeUserNotFound, err.Error()))
	case errors.Is(err, domain.ErrForbidden):
		c.JSON(http.StatusForbidden, dto.NewErrorResponse(http.StatusForbidden, "Not permitted", dto.ErrCodeForbidden, err.Error()))
	case errors.Is(err, domain.ErrValidationFailed):
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Please answer all questions", dto.ErrCodeValidation, err.Error()))
	default:
		c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(http.StatusInternalServerError, "Internal error", dto.ErrCodeInternalError, err.Error()))
	}
}

// toQuestionResponses maps the code-defined questions to their DTO shape. It lives in
// the handler (not dto) so the dto package never imports checkins (avoids a cycle).
func toQuestionResponses(qs []Question) []dto.CheckInQuestionResponse {
	out := make([]dto.CheckInQuestionResponse, 0, len(qs))
	for _, q := range qs {
		r := dto.CheckInQuestionResponse{Key: q.Key, Question: q.Prompt, Type: string(q.Type)}
		if q.ShowIf != nil {
			r.ShowIf = &dto.CheckInShowIf{Key: q.ShowIf.Key, Equals: q.ShowIf.Equals}
		}
		out = append(out, r)
	}
	return out
}
