package intake

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/attribution"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// cookieSession is the patient session cookie — checkout auto-login is always a
// patient, and the /patient/* role middleware reads exactly this name.
var cookieSession = middleware.SessionCookieNameForRole("patient")

// CookieOptions controls how the session cookie is written. Domain is
// ".yourdomain.com" in prod (shared across subdomains) and empty locally; Secure +
// SameSite=None are required together for the cross-subdomain prod setup.
type CookieOptions struct {
	Domain   string
	Secure   bool
	SameSite http.SameSite
}

// ParseSameSite maps a config string to the http.SameSite mode.
func ParseSameSite(s string) http.SameSite {
	switch strings.ToLower(s) {
	case "none":
		return http.SameSiteNoneMode
	case "strict":
		return http.SameSiteStrictMode
	default:
		return http.SameSiteLaxMode
	}
}

type Handler struct {
	service Service
	cookie  CookieOptions
}

func NewHandler(service Service, cookie CookieOptions) *Handler {
	return &Handler{service: service, cookie: cookie}
}

// CheckEmail (POST /intake/check-email) is the screen-1 fail-fast: reports whether
// the email is still available so a returning customer is routed to log in early.
func (h *Handler) CheckEmail(c *gin.Context) {
	var req dto.CheckEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	available, err := h.service.CheckEmail(c.Request.Context(), req.Email, req.FirstName)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.CheckEmailResponse{Available: available}))
}

// Disqualify (POST /intake/disqualify) marks a mid-funnel lead as permanently
// ineligible after a client-side hard stop, so win-back retargeting skips it.
func (h *Handler) Disqualify(c *gin.Context) {
	var req dto.DisqualifyLeadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	if err := h.service.Disqualify(c.Request.Context(), req.Email, req.Reason); err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", nil))
}

// Submit (POST /intake/submit) provisions the patient account + case from the full
// client-side intake, logs them in via the bl_session cookie, and returns the
// account + case.
func (h *Handler) Submit(c *gin.Context) {
	var req dto.SubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}

	result, err := h.service.Submit(c.Request.Context(), req.Answers, attributionFromDTO(req.Attribution), intakeMetaSignals(c, req.Fbc, req.Fbp))
	if err != nil {
		h.handleErr(c, err)
		return
	}

	h.setSessionCookie(c, result.AccessToken, int(result.ExpiresIn))
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Intake submitted", dto.SubmitResponse{
		User: dto.NewUserResponse(result.User),
		Case: dto.NewCaseSummaryResponse(result.Case),
		Tokens: dto.TokensResponse{
			AccessToken: result.AccessToken,
			ExpiresIn:   result.ExpiresIn,
		},
	}))
}

// intakeMetaSignals gathers the ad-tracking signals for one request: fbc/fbp from the
// request body, IP + User-Agent from the HTTP request (server-observed, not client-sent).
// Used by both /intake/submit (Lead) and /patient/checkout (InitiateCheckout).
func intakeMetaSignals(c *gin.Context, fbc, fbp *string) MetaSignals {
	return MetaSignals{
		Fbc:             fbc,
		Fbp:             fbp,
		ClientIP:        c.ClientIP(),
		ClientUserAgent: c.Request.UserAgent(),
	}
}

// attributionFromDTO maps the optional first-touch attribution blob to the repo
// input; landing_at defaults to now if the client omitted it.
func attributionFromDTO(a *dto.AttributionInput) *attribution.UserAttributionInput {
	if a == nil {
		return nil
	}
	landingAt := time.Now()
	if a.LandingAt != nil {
		landingAt = *a.LandingAt
	}
	return &attribution.UserAttributionInput{
		Fbclid:         a.Fbclid,
		Gclid:          a.Gclid,
		Ttclid:         a.Ttclid,
		UtmSource:      a.UtmSource,
		UtmMedium:      a.UtmMedium,
		UtmCampaign:    a.UtmCampaign,
		UtmContent:     a.UtmContent,
		UtmTerm:        a.UtmTerm,
		UtmID:          a.UtmID,
		AffiliateRef:   a.AffiliateRef,
		LandingURL:     a.LandingURL,
		LandingReferer: a.LandingReferer,
		LandingAt:      landingAt,
	}
}

// UpdateMyIntake (PUT /patients/me/intake) lets a logged-in patient edit their intake
// before paying. Re-writes their existing awaiting_payment case; 409 once it's paid.
func (h *Handler) UpdateMyIntake(c *gin.Context) {
	var req dto.SubmitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	userID := middleware.MustParseUserID(c)
	caseObj, err := h.service.UpdateIntake(c.Request.Context(), userID, req.Answers)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Intake updated", dto.NewCaseSummaryResponse(caseObj)))
}

// CompleteCheckout (POST /checkout/complete) creates the Stripe subscription for the
// patient's chosen plan and returns the client secret the browser confirms the first
// charge with. The case advances to review from the payment webhook, not here.
func (h *Handler) CompleteCheckout(c *gin.Context) {
	var req dto.CheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	plan, ok := planFromString(req.Plan)
	if !ok {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid plan", dto.ErrCodeValidation, "unknown plan: "+req.Plan))
		return
	}
	product, ok := productFromString(req.Product)
	if !ok {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid product", dto.ErrCodeValidation, "unknown product: "+req.Product))
		return
	}

	userID := middleware.MustParseUserID(c)
	addr := domain.ShippingAddress{
		Street: req.ShipStreet,
		Apt:    req.ShipApt,
		City:   req.ShipCity,
		State:  req.ShipState,
		Zip:    req.ShipZip,
	}
	sig := intakeMetaSignals(c, req.Fbc, req.Fbp)
	result, err := h.service.CompleteCheckout(c.Request.Context(), userID, product, plan, addr, req.PriorityReview, req.ShippingProtection, sig)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Checkout started", dto.CheckoutResponse{ClientSecret: result.ClientSecret}))
}

// GetPrices (GET /prices) returns the public, server-owned plan prices so the
// checkout shows exactly what will be charged. No auth — prices are public.
func (h *Handler) GetPrices(c *gin.Context) {
	prices, err := h.service.ListPrices(c.Request.Context())
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewPricesResponse(prices, priorityReviewFeeCents, shippingProtectionFeeCents)))
}

// GetMyCase (GET /patients/me/case) returns the logged-in patient's own case.
func (h *Handler) GetMyCase(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	mc, err := h.service.GetMyCase(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewMyCaseResponse(mc.Case, mc.Patient, mc.Intake, mc.GoalWeightLb)))
}

// GetMySubscription (GET /patients/me/subscription) returns the logged-in patient's plan.
func (h *Handler) GetMySubscription(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	sub, err := h.service.GetMySubscription(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewMySubscriptionResponse(sub)))
}

// GetMyPrescription (GET /patient/prescription) returns the logged-in patient's
// current prescription (their box's titration steps). 404 until one is approved.
func (h *Handler) GetMyPrescription(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	rx, err := h.service.GetMyPrescription(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewMyPrescriptionResponse(rx)))
}

// GetMyShipment (GET /patient/shipment) returns the logged-in patient's current shipment
// (their latest prescription's pharmacy fulfillment record). 404 until an order exists.
func (h *Handler) GetMyShipment(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	v, err := h.service.GetMyShipment(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewMyShipmentResponse(v.Order, v.Prescription)))
}

// GetMyShipments (GET /patient/shipments) returns the logged-in patient's full
// order history, newest first.
func (h *Handler) GetMyShipments(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	orders, err := h.service.GetMyShipments(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	items := make([]dto.MyShipmentListItem, 0, len(orders))
	for _, o := range orders {
		items = append(items, dto.NewMyShipmentListItem(o))
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", items))
}

// ConfirmDelivery (POST /patient/shipments/:id/delivered) records the patient's
// "yes, it arrived". The pharmacy feed stops at carrier pickup, so this is the only
// delivery signal we get. 404 when the order isn't theirs or hasn't shipped yet;
// confirming twice is a no-op.
func (h *Handler) ConfirmDelivery(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "invalid order id", "invalid_order_id", ""))
		return
	}
	order, err := h.service.ConfirmDelivery(c.Request.Context(), userID, orderID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", gin.H{
		"delivered_at": order.DeliveredAt,
		"stage":        domain.ShipmentStage(order.FulfillmentStatus, order.DeliveredAt),
	}))
}

// GetMyShippingAddress (GET /patient/shipping-address) returns the current
// delivery address.
func (h *Handler) GetMyShippingAddress(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	p, err := h.service.GetMyShippingAddress(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewMyShippingAddressResponse(p)))
}

// UpdateMyShippingAddress (PUT /patient/shipping-address) updates the delivery
// address; the next pharmacy send picks it up. State is support-only.
func (h *Handler) UpdateMyShippingAddress(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	var req dto.UpdateMyShippingAddressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	p, err := h.service.UpdateMyShippingAddress(c.Request.Context(), userID, intakeShippingParams(req))
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Shipping address updated", dto.NewMyShippingAddressResponse(p)))
}

// UpdateMyProfile (PUT /patient/profile) renames the patient (clinical record +
// auth account together).
func (h *Handler) UpdateMyProfile(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	var req dto.UpdateMyProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request body", dto.ErrCodeValidation, err.Error()))
		return
	}
	p, err := h.service.UpdateMyProfile(c.Request.Context(), userID, strings.TrimSpace(req.FirstName), strings.TrimSpace(req.LastName))
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "Profile updated", dto.MyProfileResponse{FirstName: p.FirstName, LastName: p.LastName}))
}

func intakeShippingParams(req dto.UpdateMyShippingAddressRequest) ShippingAddressParams {
	return ShippingAddressParams{
		Street: strings.TrimSpace(req.Street),
		Apt:    strings.TrimSpace(req.Apt),
		City:   strings.TrimSpace(req.City),
		Zip:    strings.TrimSpace(req.Zip),
	}
}

// GetMyBillingHistory (GET /patient/billing-history) returns the patient's paid
// charges plus the derived upcoming charge.
func (h *Handler) GetMyBillingHistory(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	v, err := h.service.GetMyBillingHistory(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", dto.NewMyBillingHistoryResponse(v.Payments, v.Sub)))
}

// GetMyCases (GET /patients/me/cases) lists the logged-in patient's submitted cases.
func (h *Handler) GetMyCases(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	views, err := h.service.GetMyCases(c.Request.Context(), userID)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	items := make([]dto.MyCaseListItemResponse, 0, len(views))
	for _, v := range views {
		items = append(items, toMyCaseListItem(v))
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", items))
}

// GetMyCaseDetail (GET /patients/me/cases/:id) returns one of the patient's own
// cases with intake answers. Ownership is enforced in the service (404 otherwise).
func (h *Handler) GetMyCaseDetail(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid case id", dto.ErrCodeValidation, err.Error()))
		return
	}
	v, err := h.service.GetMyCaseDetail(c.Request.Context(), userID, id)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", toMyCaseDetail(v)))
}

// AnswerInfoRequest handles POST /patients/me/cases/:id/info-answer — the patient's
// reply to the physician's open request-info question. Requeues the case on success.
func (h *Handler) AnswerInfoRequest(c *gin.Context) {
	userID := middleware.MustParseUserID(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid case id", dto.ErrCodeValidation, err.Error()))
		return
	}
	var req dto.AnswerInfoRequestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Invalid request", dto.ErrCodeValidation, err.Error()))
		return
	}
	updated, err := h.service.AnswerInfoRequest(c.Request.Context(), userID, id, req.Answer)
	if err != nil {
		h.handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.NewSuccessResponse(http.StatusOK, "OK", gin.H{"status": patientCaseStatus(updated.Status)}))
}

func toMyCaseListItem(v PatientCaseView) dto.MyCaseListItemResponse {
	return dto.MyCaseListItemResponse{
		ID:            v.Case.ID.String(),
		Product:       string(v.Case.Product),
		Plan:          string(v.Case.Plan),
		Type:          string(v.Case.Type),
		Status:        patientCaseStatus(v.Case.Status),
		PhysicianName: v.PhysicianName,
		SubmittedAt:   v.Case.SubmittedAt,
	}
}

func toMyCaseDetail(v *PatientCaseDetailView) dto.MyCaseDetailResponse {
	resp := dto.MyCaseDetailResponse{
		MyCaseListItemResponse: toMyCaseListItem(v.PatientCaseView),
		PhysicianNote:          v.Case.PhysicianNote,
		InfoRequests:           domain.ParseInfoRequests(v.Case.InfoRequests),
		Intake:                 []dto.MyCaseIntakeSection{},
	}
	if v.PhysicianName != nil {
		cred := ""
		if v.PhysicianCredentials != nil {
			cred = *v.PhysicianCredentials
		}
		resp.Physician = &dto.MyCasePhysicianResponse{Name: *v.PhysicianName, Credentials: cred}
	}
	if v.Intake != nil {
		start := v.StartWeightLb
		resp.Weight = &dto.MyCaseWeightResponse{StartLb: &start, CurrentLb: &start, GoalLb: v.GoalWeightLb}
		resp.Intake = groupPatientIntake(v.Intake, v.GoalWeightLb)
	}
	author := ""
	if v.PhysicianName != nil {
		author = *v.PhysicianName
	}
	for _, n := range v.Notes {
		body := ""
		if n.Body != nil {
			body = *n.Body
		}
		resp.Notes = append(resp.Notes, dto.MyCaseTreatmentNote{
			ID:     n.ID.String(),
			Date:   n.CreatedAt,
			Author: author,
			Body:   body,
		})
	}
	return resp
}

// patientCaseStatus maps the internal case status to the canonical UI status the
// patient portal renders (StatusBadge keys).
func patientCaseStatus(s domain.CaseStatus) string {
	switch s {
	case domain.CaseStatusApproved:
		return "approved"
	case domain.CaseStatusRejected:
		return "denied"
	case domain.CaseStatusCompleted:
		return "completed"
	case domain.CaseStatusAwaitingInfo, domain.CaseStatusAwaitingPatientResponse:
		return "needs_info"
	default:
		return "in_review"
	}
}

// groupPatientIntake renders the patient's own intake answers into the labeled
// sections the case-detail screen shows. Uses the typed intake columns (the same
// values the physician reviews).
func groupPatientIntake(in *domain.Intake, goalWeightLb *float64) []dto.MyCaseIntakeSection {
	basics := []dto.MyCaseIntakeField{
		{Label: "Height", Value: heightLabel(in.HeightIn)},
		{Label: "Current weight", Value: num(in.WeightLb) + " lbs"},
		{Label: "BMI", Value: strconv.FormatFloat(in.BMI, 'f', 1, 64)},
	}
	if goalWeightLb != nil {
		basics = append(basics, dto.MyCaseIntakeField{Label: "Goal weight", Value: num(*goalWeightLb) + " lbs"})
	}
	return []dto.MyCaseIntakeSection{
		{Section: "Basics & Vitals", Fields: basics},
		{Section: "GLP-1 History", Fields: []dto.MyCaseIntakeField{
			{Label: "Taken a GLP-1 before", Value: yesNo(in.GLP1Use)},
			{Label: "Last injection", Value: dateOrDash(in.GLP1LastInjectionDate)},
			{Label: "Months on medication", Value: intOrDash(in.GLP1MonthsOnTherapy)},
			{Label: "Medication", Value: strOrDash(in.GLP1MedicationName)},
		}},
		{Section: "Medical History", Fields: []dto.MyCaseIntakeField{
			{Label: "Current medications", Value: strOrDash(in.CurrentMedications)},
			{Label: "Drug allergies", Value: strOrDash(in.Allergies)},
			{Label: "Medical conditions", Value: strOrDash(in.MedicalConditions)},
			{Label: "Past surgeries", Value: strOrDash(in.PastSurgeries)},
		}},
		{Section: "Safety Checks", Fields: []dto.MyCaseIntakeField{
			{Label: "Thyroid cancer (MTC) history", Value: string(in.MTCHistory)},
			{Label: "MEN2 history", Value: string(in.MEN2History)},
			{Label: "Hypersensitivity to GLP-1", Value: yesNo(in.HypersensitivityGLP1)},
			{Label: "Pregnant or breastfeeding", Value: yesNo(in.PregnantOrBreastfeeding)},
			{Label: "Trying to conceive", Value: yesNo(in.TryingToConceive)},
			{Label: "Active pancreatitis", Value: yesNo(in.ActivePancreatitis)},
			{Label: "Pancreatitis history", Value: yesNo(in.PancreatitisHistory)},
			{Label: "Type 1 diabetes", Value: yesNo(in.Type1Diabetes)},
			{Label: "DKA history", Value: yesNo(in.DKAHistory)},
		}},
	}
}

func heightLabel(totalIn float64) string {
	ti := int(totalIn + 0.5)
	return fmt.Sprintf("%d' %d\"", ti/12, ti%12)
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func strOrDash(s *string) string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return "—"
	}
	return *s
}

func intOrDash(n *int) string {
	if n == nil {
		return "—"
	}
	return strconv.Itoa(*n)
}

func dateOrDash(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.Format("Jan 2, 2006")
}

// ---------------------------------------------------------------------------
// cookies
// ---------------------------------------------------------------------------

func (h *Handler) setSessionCookie(c *gin.Context, token string, maxAge int) {
	c.SetSameSite(h.cookie.SameSite)
	c.SetCookie(cookieSession, token, maxAge, "/", h.cookie.Domain, h.cookie.Secure, true)
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func planFromString(s string) (domain.Plan, bool) {
	switch domain.Plan(s) {
	case domain.PlanMonthly, domain.PlanThreeMonth, domain.PlanSixMonth, domain.PlanTwelveMonth:
		return domain.Plan(s), true
	default:
		return "", false
	}
}

func productFromString(s string) (domain.Product, bool) {
	switch domain.Product(s) {
	case domain.ProductSemaInjectable, domain.ProductTirzInjectable:
		return domain.Product(s), true
	default:
		return "", false
	}
}

func (h *Handler) handleErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrCaseNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(http.StatusNotFound, "No active assessment", dto.ErrCodeCaseNotFound, err.Error()))
	case errors.Is(err, domain.ErrIntakeNotFound), errors.Is(err, domain.ErrPatientNotFound), errors.Is(err, domain.ErrSubscriptionNotFound), errors.Is(err, domain.ErrPrescriptionNotFound), errors.Is(err, domain.ErrPharmacyOrderNotFound):
		c.JSON(http.StatusNotFound, dto.NewErrorResponse(http.StatusNotFound, "Not found", dto.ErrCodeCaseNotFound, err.Error()))
	case errors.Is(err, domain.ErrCaseAlreadyDecided):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(http.StatusConflict, "Assessment already submitted", dto.ErrCodeCaseAlreadyDecided, err.Error()))
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		c.JSON(http.StatusConflict, dto.NewErrorResponse(http.StatusConflict, "An account with this email already exists", dto.ErrCodeEmailExists, err.Error()))
	case errors.Is(err, domain.ErrValidationFailed):
		c.JSON(http.StatusBadRequest, dto.NewErrorResponse(http.StatusBadRequest, "Assessment is incomplete", dto.ErrCodeValidation, err.Error()))
	default:
		c.JSON(http.StatusInternalServerError, dto.NewErrorResponse(http.StatusInternalServerError, "Something went wrong", dto.ErrCodeInternalError, err.Error()))
	}
}
