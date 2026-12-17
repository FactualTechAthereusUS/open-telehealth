package cases

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/prescribing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	defaultQueueLimit = 50
	maxQueueLimit     = 200
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// GetQueue returns the calling physician's queue (cases in their licensed states).
func (h *Handler) GetQueue(c *gin.Context) {
	userID := middleware.MustParseUserID(c)

	limit := parseIntQuery(c, "limit", defaultQueueLimit)
	if limit > maxQueueLimit {
		limit = maxQueueLimit
	}
	offset := parseIntQuery(c, "offset", 0)

	queue, err := h.service.GetQueue(c.Request.Context(), userID, int32(limit), int32(offset))
	if err != nil {
		h.handleErr(c, err)
		return
	}

	items := make([]dto.QueueItemResponse, 0, len(queue.Items))
	for _, it := range queue.Items {
		items = append(items, dto.QueueItemResponse{
			ID:          it.CaseID.String(),
			PatientName: it.PatientName,
			Age:         it.Age,
			Sex:         it.Sex,
			Product:     string(it.Product),
			BMI:         it.BMI,
			State:       it.State,
			FlagStatus:  string(it.FlagStatus),
			FlagSummary: it.FlagSummary,
			Type:        string(it.Type),
			Status:      string(it.Status),
			SubmittedAt: it.SubmittedAt,
		})
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK,
		"Queue retrieved",
		dto.QueueResponse{
			Counts: dto.QueueCountsResponse{
				Total:         queue.Counts.Total,
				Red:           queue.Counts.Red,
				Yellow:        queue.Counts.Yellow,
				ReviewedToday: queue.Counts.ReviewedToday,
			},
			Items: items,
		},
	))
}

// Get returns a single case by id.
func (h *Handler) Get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid case id", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	caseObj, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK, "Case retrieved", caseObj,
	))
}

// GetReview returns the physician's full review bundle for a single case.
func (h *Handler) GetReview(c *gin.Context) {
	userID := middleware.MustParseUserID(c)

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid case id", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	review, err := h.service.GetReview(c.Request.Context(), userID, id)
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK, "Case review retrieved", toReviewResponse(review),
	))
}

func toReviewResponse(r *Review) dto.ReviewResponse {
	flags := make([]dto.ReviewFlagResponse, 0, len(r.Flags))
	for _, f := range r.Flags {
		flags = append(flags, dto.ReviewFlagResponse{
			Level:      string(f.Level),
			Code:       f.Code,
			Summary:    f.Summary,
			RejectCode: string(f.RejectCode),
		})
	}

	return dto.ReviewResponse{
		InfoRequests: domain.ParseInfoRequests(r.Case.InfoRequests),
		Case: dto.ReviewCaseResponse{
			ID:          r.Case.ID.String(),
			Product:     string(r.Case.Product),
			Plan:        string(r.Case.Plan),
			Type:        string(r.Case.Type),
			Status:      string(r.Case.Status),
			FlagStatus:  string(r.Case.FlagStatus),
			SubmittedAt: r.Case.SubmittedAt,
		},
		Patient: dto.ReviewPatientResponse{
			Name:  r.Patient.Name,
			Age:   r.Patient.Age,
			Sex:   r.Patient.Sex,
			State: r.Patient.State,
		},
		Eligibility: dto.ReviewEligibilityResponse{
			BMI:           r.Eligibility.BMI,
			HeightIn:      r.Eligibility.HeightIn,
			WeightLb:      r.Eligibility.WeightLb,
			Qualifies:     r.Eligibility.Qualifies,
			Comorbidities: r.Eligibility.Comorbidities,
		},
		Flags:     flags,
		Intake:    groupIntake(r.Intake),
		Suggested: toSuggestedRx(r.Suggested),
	}
}

// groupIntake flattens the intake into the review screen's clinical sections.
func groupIntake(in *domain.Intake) dto.ReviewIntakeResponse {
	return dto.ReviewIntakeResponse{
		Contraindications: []dto.IntakeField{
			{Label: "MTC history", Value: string(in.MTCHistory)},
			{Label: "MEN2 history", Value: string(in.MEN2History)},
			{Label: "Hypersensitivity to GLP-1/carrier", Value: yesNo(in.HypersensitivityGLP1)},
			{Label: "Pregnant or breastfeeding", Value: yesNo(in.PregnantOrBreastfeeding)},
			{Label: "Trying to conceive", Value: yesNo(in.TryingToConceive)},
			{Label: "Active pancreatitis", Value: yesNo(in.ActivePancreatitis)},
			{Label: "Type 1 diabetes", Value: yesNo(in.Type1Diabetes)},
			{Label: "DKA history", Value: yesNo(in.DKAHistory)},
			{Label: "Pancreatitis history (resolved)", Value: yesNo(in.PancreatitisHistory)},
		},
		GLP1History: []dto.IntakeField{
			{Label: "Prior/current GLP-1 use", Value: yesNo(in.GLP1Use)},
			{Label: "Last injection date", Value: dateOrDash(in.GLP1LastInjectionDate)},
			{Label: "Months on therapy", Value: intOrDash(in.GLP1MonthsOnTherapy)},
			{Label: "Medication name", Value: strOrDash(in.GLP1MedicationName)},
		},
		MedsAndHistory: []dto.IntakeField{
			{Label: "Current medications", Value: strOrDash(in.CurrentMedications)},
			{Label: "Allergies", Value: strOrDash(in.Allergies)},
			{Label: "Medical conditions", Value: strOrDash(in.MedicalConditions)},
			{Label: "Past surgeries", Value: strOrDash(in.PastSurgeries)},
		},
		Vitals: []dto.IntakeField{
			{Label: "Height (in)", Value: strconv.FormatFloat(in.HeightIn, 'f', -1, 64)},
			{Label: "Weight (lb)", Value: strconv.FormatFloat(in.WeightLb, 'f', -1, 64)},
			{Label: "BMI", Value: strconv.FormatFloat(in.BMI, 'f', 1, 64)},
		},
	}
}

func toSuggestedRx(s *prescribing.SuggestedPrescription) *dto.SuggestedRxResponse {
	if s == nil {
		return nil
	}
	ladder := make([]dto.DoseStepResponse, 0, len(s.Ladder))
	for _, step := range s.Ladder {
		ladder = append(ladder, toDoseStep(step))
	}
	alts := make([]dto.AltFormResponse, 0, len(s.Alternatives))
	for _, a := range s.Alternatives {
		alts = append(alts, dto.AltFormResponse{
			Pharmacy: string(a.Pharmacy),
			Carrier:  string(a.Carrier),
			SKU:      a.SKU,
		})
	}
	return &dto.SuggestedRxResponse{
		Molecule:                    string(s.Molecule),
		Pharmacy:                    string(s.Formulation.Pharmacy),
		Carrier:                     string(s.Formulation.Carrier),
		SKU:                         s.Formulation.SKU,
		Dose:                        toDoseStep(s.Dose),
		Ladder:                      ladder,
		Alternatives:                alts,
		ClinicalDifferenceStatement: clinicalDifferenceStatement(s.Molecule, s.Formulation.Carrier),
	}
}

func toDoseStep(step domain.DosingStep) dto.DoseStepResponse {
	return dto.DoseStepResponse{
		Label:      step.Label,
		DrugName:   step.DrugName,
		Strength:   step.Strength,
		QtyML:      step.QtyML,
		DaysSupply: step.DaysSupply,
		Sig:        step.Sig,
		Lines:      toRxLines(step.Lines),
	}
}

// toRxLines maps drug lines to their response shape. Returns nil for an empty input
// so single-line options omit the field (the client renders the flat headline).
func toRxLines(lines []domain.DoseLine) []dto.RxLineResponse {
	if len(lines) == 0 {
		return nil
	}
	out := make([]dto.RxLineResponse, 0, len(lines))
	for _, l := range lines {
		out = append(out, dto.RxLineResponse{
			Label:      l.Label,
			DrugName:   l.DrugName,
			Strength:   l.Strength,
			QtyML:      l.QtyML,
			DaysSupply: l.DaysSupply,
			Sig:        l.Sig,
		})
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func strOrDash(s *string) string {
	if s == nil || *s == "" {
		return "—"
	}
	return *s
}

func intOrDash(i *int) string {
	if i == nil {
		return "—"
	}
	return strconv.Itoa(*i)
}

func dateOrDash(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.Format("2006-01-02")
}

// Approve records the physician's approval and returns the case + created Rx.
func (h *Handler) Approve(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	id, ok := h.parseCaseID(c)
	if !ok {
		return
	}

	var req dto.ApproveCaseRequest
	if err := bindOptionalJSON(c, &req); err != nil {
		return
	}

	caseObj, presc, err := h.service.Approve(c.Request.Context(), userID, id, ApproveInput{
		DoseStepIndex:               req.DoseStepIndex,
		ClinicalDifferenceStatement: req.ClinicalDifferenceStatement,
	})
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK, "Case approved", dto.CaseDecisionResponse{
			Case:         caseObj,
			Prescription: toPrescriptionResponse(presc),
		},
	))
}

// Reject records a rejection with a coded reason.
func (h *Handler) Reject(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	id, ok := h.parseCaseID(c)
	if !ok {
		return
	}

	var req dto.RejectCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return
	}

	caseObj, err := h.service.Reject(c.Request.Context(), userID, id, RejectInput{
		ReasonCode: domain.RejectReasonCode(req.ReasonCode),
		ReasonText: req.ReasonText,
		Note:       req.Note,
	})
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK, "Case rejected", dto.CaseDecisionResponse{Case: caseObj},
	))
}

// RequestInfo sends a case back to the patient for more information.
func (h *Handler) RequestInfo(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	id, ok := h.parseCaseID(c)
	if !ok {
		return
	}

	var req dto.RequestInfoCaseRequest
	if err := bindOptionalJSON(c, &req); err != nil {
		return
	}

	caseObj, err := h.service.RequestInfo(c.Request.Context(), userID, id, RequestInfoInput{
		Note: req.Note,
	})
	if err != nil {
		h.handleErr(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.NewSuccessResponse(
		http.StatusOK, "Information requested", dto.CaseDecisionResponse{Case: caseObj},
	))
}

// parseCaseID parses the :id path param, writing a 400 and returning false on failure.
func (h *Handler) parseCaseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid case id", dto.ErrCodeValidation, err.Error(),
		))
		return uuid.Nil, false
	}
	return id, true
}

// bindOptionalJSON binds a body that may be empty (all-optional request). An empty
// body is fine; a malformed one writes a 400 and returns the error.
func bindOptionalJSON(c *gin.Context, req any) error {
	if c.Request.ContentLength == 0 {
		return nil
	}
	if err := c.ShouldBindJSON(req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error(),
		))
		return err
	}
	return nil
}

func toPrescriptionResponse(p *domain.Prescription) *dto.PrescriptionResponse {
	if p == nil {
		return nil
	}
	productID := ""
	if p.PharmacyProductID != nil {
		productID = *p.PharmacyProductID
	}
	return &dto.PrescriptionResponse{
		ID:                p.ID.String(),
		CaseID:            p.CaseID.String(),
		Molecule:          string(p.Molecule),
		Strength:          p.Strength,
		Carrier:           string(p.Additive),
		Sig:               p.Sig,
		Quantity:          p.Quantity,
		DaysSupply:        p.DaysSupply,
		Pharmacy:          string(p.Pharmacy),
		PharmacyProductID: productID,
		Lines:             toRxLines(p.Lines),
		EsignSignedAt:     p.EsignSignedAt,
		EsignContentHash:  p.EsignContentHash,
	}
}

func (h *Handler) handleErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrCaseNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(
			http.StatusNotFound, "Case not found", dto.ErrCodeCaseNotFound, err.Error(),
		))
	case errors.Is(err, domain.ErrPhysicianNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(
			http.StatusNotFound, "Physician not found", dto.ErrCodePhysicianNotFound, err.Error(),
		))
	case errors.Is(err, domain.ErrCaseAlreadyDecided):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(
			http.StatusConflict, "Case has already been decided", dto.ErrCodeCaseAlreadyDecided, err.Error(),
		))
	case errors.Is(err, domain.ErrCaseClaimedByAnother):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(
			http.StatusConflict, "Case is being reviewed by another physician", dto.ErrCodeCaseClaimed, err.Error(),
		))
	case errors.Is(err, domain.ErrRedFlagLocksApproval):
		c.JSON(http.StatusUnprocessableEntity, dto.NewErrorResponse(
			http.StatusUnprocessableEntity, "Red flag blocks approval", dto.ErrCodeRedFlagLocked, err.Error(),
		))
	case errors.Is(err, domain.ErrNoEligiblePharmacy):
		c.JSON(http.StatusUnprocessableEntity, dto.NewErrorResponse(
			http.StatusUnprocessableEntity, "No pharmacy serves the patient's state", dto.ErrCodeNoEligiblePharmacy, err.Error(),
		))
	case errors.Is(err, domain.ErrValidationFailed):
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(
			http.StatusBadRequest, "Invalid request", dto.ErrCodeValidation, err.Error(),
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
