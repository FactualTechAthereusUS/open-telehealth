package mapper

import (
	"encoding/json"
	"strconv"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// =============================================================================
// USER MAPPERS
// =============================================================================

func DBUserToDomain(u *db.User) *domain.User {
	if u == nil {
		return nil
	}
	return &domain.User{
		ID:                 u.ID,
		Email:              u.Email,
		PasswordHash:       u.PasswordHash,
		Role:               domain.UserRole(u.Role),
		Status:             domain.UserStatus(u.Status),
		EmailVerified:      u.EmailVerified,
		MustChangePassword: u.MustChangePassword,
		AuthProvider:       domain.AuthProvider(u.AuthProvider),
		FirstName:          u.FirstName,
		LastName:           u.LastName,
		Phone:              u.Phone,
		Country:            u.Country,
		DateOfBirth:        PgDateToTimePtr(u.DateOfBirth),
		AvatarURL:          u.AvatarUrl,
		CreatedAt:          u.CreatedAt,
		UpdatedAt:          u.UpdatedAt,
		DeletedAt:          PgTimestamptzToTimePtr(u.DeletedAt),
	}
}

// =============================================================================
// PHYSICIAN MAPPERS
// =============================================================================

func DBPhysicianToDomain(p *db.Physician) *domain.Physician {
	if p == nil {
		return nil
	}
	return &domain.Physician{
		ID:          p.ID,
		UserID:      p.UserID,
		NPI:         p.Npi,
		DEA:         p.Dea,
		DEAExp:      PgDateToTimePtr(p.DeaExp),
		Credentials: p.Credentials,
		Status:      domain.PhysicianStatus(p.Status),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
	}
}

func DBPhysicianLicenseToDomain(l *db.PhysicianLicense) *domain.PhysicianLicense {
	if l == nil {
		return nil
	}
	return &domain.PhysicianLicense{
		ID:            l.ID,
		PhysicianID:   l.PhysicianID,
		State:         l.State,
		LicenseNumber: l.LicenseNumber,
		ExpiresAt:     PgDateToTimePtr(l.ExpiresAt),
		Status:        domain.PhysicianLicenseStatus(l.Status),
		CreatedAt:     l.CreatedAt,
		UpdatedAt:     l.UpdatedAt,
	}
}

// =============================================================================
// PATIENT MAPPERS
// =============================================================================

func DBPatientToDomain(p *db.Patient) *domain.Patient {
	if p == nil {
		return nil
	}
	return &domain.Patient{
		ID:          p.ID,
		UserID:      PgUUIDToUUIDPtr(p.UserID),
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		DateOfBirth: p.DateOfBirth.Time,
		SexAtBirth:  p.SexAtBirth,
		Email:       p.Email,
		Phone:       p.Phone,
		ShipStreet:  p.ShipStreet,
		ShipApt:     p.ShipApt,
		ShipCity:    p.ShipCity,
		ShipState:   p.ShipState,
		ShipZip:     p.ShipZip,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

// =============================================================================
// INTAKE MAPPERS
// =============================================================================

func DBIntakeToDomain(i *db.Intake) *domain.Intake {
	if i == nil {
		return nil
	}
	return &domain.Intake{
		ID:                        i.ID,
		PatientID:                 PgUUIDToUUID(i.PatientID),
		HeightIn:                  DecimalStringToFloat(i.HeightIn),
		WeightLb:                  DecimalStringToFloat(i.WeightLb),
		BMI:                       DecimalStringToFloat(i.Bmi),
		MTCHistory:                domain.TriState(i.MtcHistory),
		MEN2History:               domain.TriState(i.Men2History),
		HypersensitivityGLP1:      i.HypersensitivityGlp1,
		HypersensitivitySubstance: i.HypersensitivitySubstance,
		PregnantOrBreastfeeding:   i.PregnantOrBreastfeeding,
		TryingToConceive:          i.TryingToConceive,
		ActivePancreatitis:        i.ActivePancreatitis,
		Type1Diabetes:             i.Type1Diabetes,
		DKAHistory:                i.DkaHistory,
		PancreatitisHistory:       i.PancreatitisHistory,
		Comorbidities:             i.Comorbidities,
		GLP1Use:                   i.Glp1Use,
		GLP1LastInjectionDate:     PgDateToTimePtr(i.Glp1LastInjectionDate),
		GLP1MonthsOnTherapy:       Int32PtrToIntPtr(i.Glp1MonthsOnTherapy),
		GLP1MedicationName:        i.Glp1MedicationName,
		CurrentMedications:        i.CurrentMedications,
		Allergies:                 i.Allergies,
		MedicalConditions:         i.MedicalConditions,
		PastSurgeries:             i.PastSurgeries,
		Answers:                   json.RawMessage(i.Answers),
		SchemaVersion:             int(i.SchemaVersion),
		CreatedAt:                 i.CreatedAt,
		UpdatedAt:                 i.UpdatedAt,
	}
}

// =============================================================================
// CASE MAPPERS
// =============================================================================

func DBCaseToDomain(c *db.Case) *domain.Case {
	if c == nil {
		return nil
	}
	var decision *domain.CaseDecision
	if c.Decision != nil {
		d := domain.CaseDecision(*c.Decision)
		decision = &d
	}
	return &domain.Case{
		ID:                  c.ID,
		PatientID:           PgUUIDToUUID(c.PatientID),
		IntakeID:            PgUUIDToUUIDPtr(c.IntakeID),
		Type:                domain.CaseType(c.Type),
		Status:              domain.CaseStatus(c.Status),
		AssignedState:       c.AssignedState,
		SubscriptionID:      PgUUIDToUUIDPtr(c.SubscriptionID),
		BoxSequence:         int(c.BoxSequence),
		Product:             domain.Product(c.Product),
		Plan:                domain.Plan(c.Plan),
		FlagStatus:          domain.FlagStatus(c.FlagStatus),
		FlagSnapshot:        json.RawMessage(c.FlagSnapshot),
		ReviewedBy:          PgUUIDToUUIDPtr(c.ReviewedBy),
		ReviewedAt:          PgTimestamptzToTimePtr(c.ReviewedAt),
		Decision:            decision,
		RejectReasonCode:    c.RejectReasonCode,
		RejectReasonText:    c.RejectReasonText,
		PhysicianNote:       c.PhysicianNote,
		InfoRequests:        json.RawMessage(c.InfoRequests),
		AssignedPhysicianID: PgUUIDToUUIDPtr(c.AssignedPhysicianID),
		ClaimedAt:           PgTimestamptzToTimePtr(c.ClaimedAt),
		SubmittedAt:         c.SubmittedAt,
		CreatedAt:           c.CreatedAt,
		UpdatedAt:           c.UpdatedAt,
	}
}

// =============================================================================
// SUBSCRIPTION MAPPERS
// =============================================================================

func DBSubscriptionToDomain(s *db.Subscription) *domain.Subscription {
	if s == nil {
		return nil
	}
	product := ""
	if s.Product != nil {
		product = *s.Product
	}
	amount := 0
	if s.AmountCents != nil {
		amount = int(*s.AmountCents)
	}
	fee := 0
	if s.DoctorFeeCents != nil {
		fee = int(*s.DoctorFeeCents)
	}
	return &domain.Subscription{
		ID:                    s.ID,
		PatientID:             s.PatientID,
		CaseID:                PgUUIDToUUIDPtr(s.CaseID),
		Plan:                  domain.Plan(s.Plan),
		Product:               domain.Product(product),
		Status:                domain.SubscriptionStatus(s.Status),
		AmountCents:           amount,
		DoctorFeeCents:        fee,
		StartedAt:             s.StartedAt,
		CurrentPeriodEnd:      PgTimestamptzToTimePtr(s.CurrentPeriodEnd),
		StripeCustomerID:      s.StripeCustomerID,
		StripeSubscriptionID:  s.StripeSubscriptionID,
		StripePaymentIntentID: s.StripePaymentIntentID,
		StripeSetupIntentID:   s.StripeSetupIntentID,
		StripePaymentMethodID: s.StripePaymentMethodID,
		CardLast4:             s.CardLast4,
		CardBrand:             s.CardBrand,
		PriorityReview:        s.PriorityReview,
		ShippingProtection:    s.ShippingProtection,
		CreatedAt:             s.CreatedAt,
		UpdatedAt:             s.UpdatedAt,
	}
}

// =============================================================================
// PLAN PRICE MAPPERS
// =============================================================================

func DBPlanPriceToDomain(p *db.PlanPrice) *domain.PlanPrice {
	if p == nil {
		return nil
	}
	var renewal *int
	if p.RenewalPriceCents != nil {
		v := int(*p.RenewalPriceCents)
		renewal = &v
	}
	return &domain.PlanPrice{
		Product:           domain.Product(p.Product),
		Plan:              domain.Plan(p.Plan),
		CycleMonths:       int(p.CycleMonths),
		PriceCents:        int(p.PriceCents),
		RenewalPriceCents: renewal,
		DoctorFeeCents:    int(p.DoctorFeeCents),
		PlanName:          p.PlanName,
	}
}

// =============================================================================
// PRESCRIPTION MAPPERS
// =============================================================================

func DBPrescriptionToDomain(p *db.Prescription) *domain.Prescription {
	if p == nil {
		return nil
	}
	var lines []domain.DoseLine
	if len(p.Lines) > 0 {
		_ = json.Unmarshal(p.Lines, &lines)
	}
	return &domain.Prescription{
		ID:                          p.ID,
		CaseID:                      p.CaseID,
		PatientID:                   p.PatientID,
		PhysicianID:                 p.PhysicianID,
		Molecule:                    domain.Molecule(p.Molecule),
		Form:                        p.Form,
		Strength:                    p.Strength,
		Additive:                    domain.Additive(p.Carrier),
		Sig:                         p.Sig,
		Quantity:                    int(p.Quantity),
		DaysSupply:                  int(p.DaysSupply),
		Refills:                     int(p.Refills),
		Pharmacy:                    domain.Pharmacy(p.Pharmacy),
		PharmacyProductID:           p.PharmacyProductID,
		ClinicalDifferenceStatement: p.ClinicalDifferenceStatement,
		Lines:                       lines,
		PhysicianNPI:                p.PhysicianNpi,
		PhysicianDEA:                p.PhysicianDea,
		EsignContentHash:            p.EsignContentHash,
		EsignAttestation:            p.EsignAttestation,
		EsignSignedAt:               p.EsignSignedAt,
		TransmissionStatus:          domain.TransmissionStatus(p.TransmissionStatus),
		TransmittedAt:               PgTimestamptzToTimePtr(p.TransmittedAt),
		CreatedAt:                   p.CreatedAt,
		UpdatedAt:                   p.UpdatedAt,
	}
}

func DBPaymentToDomain(p *db.Payment) *domain.Payment {
	if p == nil {
		return nil
	}
	return &domain.Payment{
		ID:               p.ID,
		StripeInvoiceID:  p.StripeInvoiceID,
		PatientID:        p.PatientID,
		SubscriptionID:   p.SubscriptionID,
		AmountCents:      int(p.AmountCents),
		HostedInvoiceURL: p.HostedInvoiceUrl,
		PaidAt:           p.PaidAt,
		CreatedAt:        p.CreatedAt,
	}
}

func DBPharmacyOrderToDomain(o *db.PharmacyOrder) *domain.PharmacyOrder {
	if o == nil {
		return nil
	}
	return &domain.PharmacyOrder{
		ID:                o.ID,
		PrescriptionID:    o.PrescriptionID,
		PharmacyCode:      o.PharmacyCode,
		ReferenceID:       o.ReferenceID,
		ExternalOrderID:   o.ExternalOrderID,
		TransmitStatus:    o.TransmitStatus,
		FulfillmentStatus: o.FulfillmentStatus,
		TrackingNumber:    o.TrackingNumber,
		TransmitAttempts:  int(o.TransmitAttempts),
		LastError:         o.LastError,
		TransmittedAt:     PgTimestamptzToTimePtr(o.TransmittedAt),
		ShippedAt:         PgTimestamptzToTimePtr(o.ShippedAt),
		DeliveredAt:       PgTimestamptzToTimePtr(o.DeliveredAt),
		StatusUpdatedAt:   PgTimestamptzToTimePtr(o.StatusUpdatedAt),
		CreatedAt:         o.CreatedAt,
		UpdatedAt:         o.UpdatedAt,
	}
}

// =============================================================================
// REFRESH TOKEN MAPPERS
// =============================================================================

func DBRefreshTokenToDomain(rt *db.RefreshToken) *domain.RefreshToken {
	if rt == nil {
		return nil
	}
	return &domain.RefreshToken{
		ID:         rt.ID,
		UserID:     rt.UserID,
		TokenHash:  rt.TokenHash,
		DeviceInfo: rt.DeviceInfo,
		IPAddress:  rt.IpAddress,
		UserAgent:  rt.UserAgent,
		ExpiresAt:  rt.ExpiresAt,
		RevokedAt:  PgTimestamptzToTimePtr(rt.RevokedAt),
		CreatedAt:  rt.CreatedAt,
	}
}

// =============================================================================
// PASSWORD RESET TOKEN MAPPERS
// =============================================================================

func DBPasswordResetTokenToDomain(t *db.PasswordResetToken) *domain.PasswordResetToken {
	if t == nil {
		return nil
	}
	return &domain.PasswordResetToken{
		ID:        t.ID,
		UserID:    t.UserID,
		TokenHash: t.TokenHash,
		ExpiresAt: t.ExpiresAt,
		UsedAt:    PgTimestamptzToTimePtr(t.UsedAt),
		CreatedAt: t.CreatedAt,
	}
}

// =============================================================================
// EMAIL VERIFICATION TOKEN MAPPERS
// =============================================================================

func DBEmailVerificationTokenToDomain(t *db.EmailVerificationToken) *domain.EmailVerificationToken {
	if t == nil {
		return nil
	}
	return &domain.EmailVerificationToken{
		ID:        t.ID,
		UserID:    t.UserID,
		TokenHash: t.TokenHash,
		ExpiresAt: t.ExpiresAt,
		UsedAt:    PgTimestamptzToTimePtr(t.UsedAt),
		CreatedAt: t.CreatedAt,
	}
}

// =============================================================================
// HELPER FUNCTIONS — pointer ↔ pgx native nullable type conversion
// Use these when going from domain types into sqlc-generated query params.
// =============================================================================

// TimePtrToPgTimestamptz converts *time.Time → pgtype.Timestamptz.
func TimePtrToPgTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{Valid: false}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// PgTimestamptzToTimePtr converts pgtype.Timestamptz → *time.Time.
func PgTimestamptzToTimePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	tt := t.Time
	return &tt
}

// TimePtrToPgDate converts *time.Time → pgtype.Date (date-only, no time component).
func TimePtrToPgDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{Valid: false}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

// PgDateToTimePtr converts pgtype.Date → *time.Time.
func PgDateToTimePtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

// PgNumericToFloatPtr converts pgtype.Numeric → *float64. sqlc emits
// pgtype.Numeric (not the string override) for nullable NUMERIC columns such as
// a LEFT JOIN result. Returns nil when the value is SQL NULL.
func PgNumericToFloatPtr(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	v := f.Float64
	return &v
}

// Int32PtrToIntPtr converts *int32 (sqlc nullable INT) → *int.
func Int32PtrToIntPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

// IntPtrToInt32Ptr converts *int → *int32 (sqlc nullable INT param).
func IntPtrToInt32Ptr(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v)
	return &n
}

// UUIDPtrToPgUUID converts *uuid.UUID → pgtype.UUID.
func UUIDPtrToPgUUID(u *uuid.UUID) pgtype.UUID {
	if u == nil {
		return pgtype.UUID{Valid: false}
	}
	return pgtype.UUID{Bytes: *u, Valid: true}
}

// PgUUIDToUUIDPtr converts pgtype.UUID → *uuid.UUID.
func PgUUIDToUUIDPtr(p pgtype.UUID) *uuid.UUID {
	if !p.Valid {
		return nil
	}
	u := uuid.UUID(p.Bytes)
	return &u
}

// PgUUIDToUUID converts pgtype.UUID → uuid.UUID, yielding uuid.Nil when SQL NULL.
// Used for columns that are nullable only for draft rows (case/intake patient_id):
// finalized rows always carry a real id, and draft-only readers tolerate Nil.
func PgUUIDToUUID(p pgtype.UUID) uuid.UUID {
	if !p.Valid {
		return uuid.Nil
	}
	return uuid.UUID(p.Bytes)
}

// UUIDToPgUUID converts a non-nil uuid.UUID → pgtype.UUID (Valid=true). Passing
// uuid.Nil writes the zero UUID, not SQL NULL — use UUIDPtrToPgUUID for nullable.
func UUIDToPgUUID(u uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: u, Valid: true}
}

// =============================================================================
// DECIMAL HELPERS — sqlc emits string for DECIMAL columns. Use these to
// round-trip between Go's float64 and the string repr.
// =============================================================================

// DecimalStringToFloat parses a DECIMAL column (string) → float64.
// Returns 0 if the input is empty or unparseable.
func DecimalStringToFloat(s string) float64 {
	if s == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

// FloatToDecimalString converts a float64 → DECIMAL column (string).
func FloatToDecimalString(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
