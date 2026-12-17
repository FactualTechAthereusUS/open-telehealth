package messages

import (
	"errors"
	"net/http"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// PresignUpload (POST /uploads/presign) — validate + return a presigned PUT.
func (h *Handler) PresignUpload(c *gin.Context) {
	var req dto.PresignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	p, err := h.service.PresignUpload(c.Request.Context(), req.FileName, req.ContentType, req.SizeBytes)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.PresignResponse{UploadURL: p.UploadURL, S3Key: p.S3Key}))
}

// ---- patient ----

func (h *Handler) GetMyMessages(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	t, err := h.service.PatientThread(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", toThreadResponse(t)))
}

func (h *Handler) SendMyMessage(c *gin.Context) {
	var req dto.SendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	// Treatment notes are physician-authored only.
	if req.Kind == string(domain.MessageKindNote) {
		h.handleErr(c, ErrForbidden)
		return
	}
	userID := middleware.MustParseUserID(c)
	msg, err := h.service.PatientSend(c.Request.Context(), userID, req.Body, toAttachmentInputs(req.Attachments))
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto.NewSuccessResponse(http.StatusCreated, "Sent", toMessageResponse(msg)))
}

func (h *Handler) MarkMyRead(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	if err := h.service.PatientMarkRead(c.Request.Context(), userID); err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", nil))
}

// ---- physician ----

func (h *Handler) GetInbox(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	items, err := h.service.Inbox(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", toInboxResponse(items)))
}

func (h *Handler) GetThread(c *gin.Context) {
	patientID, err := uuid.Parse(c.Param("patientId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid patient id", dto.ErrCodeValidation, err.Error()))
		return
	}
	userID := middleware.MustParseUserID(c)
	t, err := h.service.PhysicianThread(c.Request.Context(), userID, patientID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", toThreadResponse(t)))
}

func (h *Handler) SendToPatient(c *gin.Context) {
	patientID, err := uuid.Parse(c.Param("patientId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid patient id", dto.ErrCodeValidation, err.Error()))
		return
	}
	var req dto.SendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	userID := middleware.MustParseUserID(c)
	msg, err := h.service.PhysicianSend(c.Request.Context(), userID, patientID, domain.MessageKind(req.Kind), req.Body, toAttachmentInputs(req.Attachments))
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto.NewSuccessResponse(http.StatusCreated, "Sent", toMessageResponse(msg)))
}

func (h *Handler) MarkThreadRead(c *gin.Context) {
	patientID, err := uuid.Parse(c.Param("patientId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid patient id", dto.ErrCodeValidation, err.Error()))
		return
	}
	userID := middleware.MustParseUserID(c)
	if err := h.service.PhysicianMarkRead(c.Request.Context(), userID, patientID); err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", nil))
}

// ---- admin (read-only) ----

func (h *Handler) AdminGetThread(c *gin.Context) {
	patientID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid patient id", dto.ErrCodeValidation, err.Error()))
		return
	}
	t, err := h.service.AdminThread(c.Request.Context(), patientID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", toThreadResponse(t)))
}

// ---- builders ----

func toAttachmentInputs(in []dto.MessageAttachmentInput) []AttachmentInput {
	out := make([]AttachmentInput, 0, len(in))
	for _, a := range in {
		out = append(out, AttachmentInput{S3Key: a.S3Key, FileName: a.FileName, ContentType: a.ContentType, SizeBytes: a.SizeBytes})
	}
	return out
}

func toMessageResponse(m *domain.Message) dto.MessageResponse {
	body := ""
	if m.Body != nil {
		body = *m.Body
	}
	atts := make([]dto.MessageAttachmentResponse, 0, len(m.Attachments))
	for _, a := range m.Attachments {
		atts = append(atts, dto.MessageAttachmentResponse{
			S3Key: a.S3Key, FileName: a.FileName, ContentType: a.ContentType,
			SizeBytes: a.SizeBytes, Kind: a.Kind, URL: a.URL,
		})
	}
	return dto.MessageResponse{
		ID: m.ID.String(), SenderRole: m.SenderRole, Kind: m.Kind, Body: body,
		Attachments: atts, IsRead: m.IsRead, CreatedAt: m.CreatedAt,
	}
}

func toThreadResponse(t *Thread) dto.ThreadResponse {
	msgs := make([]dto.MessageResponse, 0, len(t.Messages))
	for _, m := range t.Messages {
		msgs = append(msgs, toMessageResponse(m))
	}
	return dto.ThreadResponse{Messages: msgs, Unread: t.Unread}
}

func toInboxResponse(items []InboxItem) []dto.InboxItemResponse {
	out := make([]dto.InboxItemResponse, 0, len(items))
	for _, it := range items {
		out = append(out, dto.InboxItemResponse{
			PatientID:   it.PatientID.String(),
			PatientName: it.FirstName + " " + it.LastName,
			LastBody:    it.LastBody,
			LastKind:    it.LastKind,
			LastAt:      it.LastAt,
			Unread:      it.Unread,
		})
	}
	return out
}

func (h *Handler) handleErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		c.JSON(http.StatusForbidden, dto.NewErrorResponse(http.StatusForbidden, "Not allowed", dto.ErrCodeForbidden, err.Error()))
	case errors.Is(err, ErrEmptyMessage), errors.Is(err, storage.ErrUploadRejected):
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid message", dto.ErrCodeValidation, err.Error()))
	case errors.Is(err, domain.ErrPatientNotFound), errors.Is(err, domain.ErrPhysicianNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(http.StatusNotFound, "Not found", dto.ErrCodeCaseNotFound, err.Error()))
	default:
		c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(http.StatusInternalServerError, "Something went wrong", dto.ErrCodeInternalError, err.Error()))
	}
}
