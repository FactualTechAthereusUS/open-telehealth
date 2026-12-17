package patients

import (
	"context"
	"errors"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CreatePatientParams struct {
	UserID      *uuid.UUID
	FirstName   string
	LastName    string
	DateOfBirth time.Time
	SexAtBirth  string
	Email       string
	Phone       *string
	ShipState   string
}

// UpdatePatientParams edits a patient's identity/shipping fields before payment.
// Email is the account key and is not updated here.
type UpdatePatientParams struct {
	PatientID   uuid.UUID
	FirstName   string
	LastName    string
	DateOfBirth time.Time
	SexAtBirth  string
	Phone       *string
	ShipState   string
}

// UpdateShippingAddressParams captures the delivery address at checkout.
type UpdateShippingAddressParams struct {
	PatientID uuid.UUID
	Street    string
	Apt       string
	City      string
	State     string
	Zip       string
}

type CreateIntakeParams struct {
	PatientID uuid.UUID

	HeightIn float64
	WeightLb float64
	BMI      float64

	MTCHistory  domain.TriState
	MEN2History domain.TriState

	HypersensitivityGLP1      bool
	HypersensitivitySubstance *string
	PregnantOrBreastfeeding   bool
	TryingToConceive          bool
	ActivePancreatitis        bool
	Type1Diabetes             bool
	DKAHistory                bool
	PancreatitisHistory       bool

	Comorbidities []string

	GLP1Use               bool
	GLP1LastInjectionDate *time.Time
	GLP1MonthsOnTherapy   *int
	GLP1MedicationName    *string

	CurrentMedications *string
	Allergies          *string
	MedicalConditions  *string
	PastSurgeries      *string

	Answers       []byte
	SchemaVersion int
}

// PromoteIntakeParams writes the structured clinical columns of a draft intake at
// submit (from the collected answers). It carries every field the flag engine
// reads; answers/schema_version/patient_id are set on other paths.
type PromoteIntakeParams struct {
	IntakeID uuid.UUID

	HeightIn float64
	WeightLb float64
	BMI      float64

	MTCHistory  domain.TriState
	MEN2History domain.TriState

	HypersensitivityGLP1      bool
	HypersensitivitySubstance *string
	PregnantOrBreastfeeding   bool
	TryingToConceive          bool
	ActivePancreatitis        bool
	Type1Diabetes             bool
	DKAHistory                bool
	PancreatitisHistory       bool

	Comorbidities []string

	GLP1Use               bool
	GLP1LastInjectionDate *time.Time
	GLP1MonthsOnTherapy   *int
	GLP1MedicationName    *string

	CurrentMedications *string
	Allergies          *string
	MedicalConditions  *string
	PastSurgeries      *string
}

type Repository interface {
	CreatePatient(ctx context.Context, params CreatePatientParams) (*domain.Patient, error)
	GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error)
	GetPatientByUserID(ctx context.Context, userID uuid.UUID) (*domain.Patient, error)
	CreateIntake(ctx context.Context, params CreateIntakeParams) (*domain.Intake, error)
	GetIntakeByID(ctx context.Context, id uuid.UUID) (*domain.Intake, error)

	// Intake creation at submit: create the record, attach the patient, and write
	// the structured clinical columns from the collected answers.
	CreateDraftIntake(ctx context.Context, answers []byte) (*domain.Intake, error)
	PromoteIntake(ctx context.Context, params PromoteIntakeParams) (*domain.Intake, error)
	SetIntakePatient(ctx context.Context, intakeID, patientID uuid.UUID) (*domain.Intake, error)

	// Edit-before-payment.
	UpdatePatient(ctx context.Context, params UpdatePatientParams) (*domain.Patient, error)
	// Checkout: capture the delivery address for the pharmacy send.
	UpdateShippingAddress(ctx context.Context, params UpdateShippingAddressParams) (*domain.Patient, error)
	UpdateIntakeAnswers(ctx context.Context, intakeID uuid.UUID, answers []byte) (*domain.Intake, error)

	// WithTx returns a copy of this repository bound to tx.
	WithTx(tx pgx.Tx) Repository
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) WithTx(tx pgx.Tx) Repository {
	return &repository{q: r.q.WithTx(tx)}
}

func (r *repository) CreatePatient(ctx context.Context, p CreatePatientParams) (*domain.Patient, error) {
	dob := p.DateOfBirth
	row, err := r.q.CreatePatient(ctx, db.CreatePatientParams{
		UserID:      mapper.UUIDPtrToPgUUID(p.UserID),
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		DateOfBirth: mapper.TimePtrToPgDate(&dob),
		SexAtBirth:  p.SexAtBirth,
		Email:       p.Email,
		Phone:       p.Phone,
		ShipState:   p.ShipState,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBPatientToDomain(row), nil
}

func (r *repository) UpdatePatient(ctx context.Context, p UpdatePatientParams) (*domain.Patient, error) {
	dob := p.DateOfBirth
	row, err := r.q.UpdatePatient(ctx, db.UpdatePatientParams{
		ID:          p.PatientID,
		FirstName:   p.FirstName,
		LastName:    p.LastName,
		DateOfBirth: mapper.TimePtrToPgDate(&dob),
		SexAtBirth:  p.SexAtBirth,
		Phone:       p.Phone,
		ShipState:   p.ShipState,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPatientNotFound
		}
		return nil, err
	}
	return mapper.DBPatientToDomain(row), nil
}

func (r *repository) UpdateShippingAddress(ctx context.Context, p UpdateShippingAddressParams) (*domain.Patient, error) {
	row, err := r.q.UpdatePatientShippingAddress(ctx, db.UpdatePatientShippingAddressParams{
		ID:         p.PatientID,
		ShipStreet: p.Street,
		ShipApt:    p.Apt,
		ShipCity:   p.City,
		ShipState:  p.State,
		ShipZip:    p.Zip,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPatientNotFound
		}
		return nil, err
	}
	return mapper.DBPatientToDomain(row), nil
}

func (r *repository) UpdateIntakeAnswers(ctx context.Context, intakeID uuid.UUID, answers []byte) (*domain.Intake, error) {
	if len(answers) == 0 {
		answers = []byte("{}")
	}
	row, err := r.q.UpdateIntakeAnswers(ctx, db.UpdateIntakeAnswersParams{
		ID:      intakeID,
		Answers: answers,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrIntakeNotFound
		}
		return nil, err
	}
	return mapper.DBIntakeToDomain(row), nil
}

func (r *repository) GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error) {
	row, err := r.q.GetPatientByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPatientNotFound
		}
		return nil, err
	}
	return mapper.DBPatientToDomain(row), nil
}

func (r *repository) GetPatientByUserID(ctx context.Context, userID uuid.UUID) (*domain.Patient, error) {
	row, err := r.q.GetPatientByUserID(ctx, mapper.UUIDToPgUUID(userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPatientNotFound
		}
		return nil, err
	}
	return mapper.DBPatientToDomain(row), nil
}

func (r *repository) CreateDraftIntake(ctx context.Context, answers []byte) (*domain.Intake, error) {
	if len(answers) == 0 {
		answers = []byte("{}")
	}
	row, err := r.q.CreateDraftIntake(ctx, db.CreateDraftIntakeParams{
		Answers:       answers,
		SchemaVersion: 1,
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBIntakeToDomain(row), nil
}

func (r *repository) PromoteIntake(ctx context.Context, p PromoteIntakeParams) (*domain.Intake, error) {
	comorbidities := p.Comorbidities
	if comorbidities == nil {
		comorbidities = []string{}
	}
	row, err := r.q.PromoteIntakeClinical(ctx, db.PromoteIntakeClinicalParams{
		ID:                        p.IntakeID,
		HeightIn:                  mapper.FloatToDecimalString(p.HeightIn),
		WeightLb:                  mapper.FloatToDecimalString(p.WeightLb),
		Bmi:                       mapper.FloatToDecimalString(p.BMI),
		MtcHistory:                string(p.MTCHistory),
		Men2History:               string(p.MEN2History),
		HypersensitivityGlp1:      p.HypersensitivityGLP1,
		HypersensitivitySubstance: p.HypersensitivitySubstance,
		PregnantOrBreastfeeding:   p.PregnantOrBreastfeeding,
		TryingToConceive:          p.TryingToConceive,
		ActivePancreatitis:        p.ActivePancreatitis,
		Type1Diabetes:             p.Type1Diabetes,
		DkaHistory:                p.DKAHistory,
		PancreatitisHistory:       p.PancreatitisHistory,
		Comorbidities:             comorbidities,
		Glp1Use:                   p.GLP1Use,
		Glp1LastInjectionDate:     mapper.TimePtrToPgDate(p.GLP1LastInjectionDate),
		Glp1MonthsOnTherapy:       mapper.IntPtrToInt32Ptr(p.GLP1MonthsOnTherapy),
		Glp1MedicationName:        p.GLP1MedicationName,
		CurrentMedications:        p.CurrentMedications,
		Allergies:                 p.Allergies,
		MedicalConditions:         p.MedicalConditions,
		PastSurgeries:             p.PastSurgeries,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrIntakeNotFound
		}
		return nil, err
	}
	return mapper.DBIntakeToDomain(row), nil
}

func (r *repository) SetIntakePatient(ctx context.Context, intakeID, patientID uuid.UUID) (*domain.Intake, error) {
	row, err := r.q.SetIntakePatient(ctx, db.SetIntakePatientParams{
		ID:        intakeID,
		PatientID: mapper.UUIDToPgUUID(patientID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrIntakeNotFound
		}
		return nil, err
	}
	return mapper.DBIntakeToDomain(row), nil
}

func (r *repository) CreateIntake(ctx context.Context, p CreateIntakeParams) (*domain.Intake, error) {
	comorbidities := p.Comorbidities
	if comorbidities == nil {
		comorbidities = []string{}
	}
	answers := p.Answers
	if len(answers) == 0 {
		answers = []byte("{}")
	}
	row, err := r.q.CreateIntake(ctx, db.CreateIntakeParams{
		PatientID:                 mapper.UUIDToPgUUID(p.PatientID),
		HeightIn:                  mapper.FloatToDecimalString(p.HeightIn),
		WeightLb:                  mapper.FloatToDecimalString(p.WeightLb),
		Bmi:                       mapper.FloatToDecimalString(p.BMI),
		MtcHistory:                string(p.MTCHistory),
		Men2History:               string(p.MEN2History),
		HypersensitivityGlp1:      p.HypersensitivityGLP1,
		HypersensitivitySubstance: p.HypersensitivitySubstance,
		PregnantOrBreastfeeding:   p.PregnantOrBreastfeeding,
		TryingToConceive:          p.TryingToConceive,
		ActivePancreatitis:        p.ActivePancreatitis,
		Type1Diabetes:             p.Type1Diabetes,
		DkaHistory:                p.DKAHistory,
		PancreatitisHistory:       p.PancreatitisHistory,
		Comorbidities:             comorbidities,
		Glp1Use:                   p.GLP1Use,
		Glp1LastInjectionDate:     mapper.TimePtrToPgDate(p.GLP1LastInjectionDate),
		Glp1MonthsOnTherapy:       mapper.IntPtrToInt32Ptr(p.GLP1MonthsOnTherapy),
		Glp1MedicationName:        p.GLP1MedicationName,
		CurrentMedications:        p.CurrentMedications,
		Allergies:                 p.Allergies,
		MedicalConditions:         p.MedicalConditions,
		PastSurgeries:             p.PastSurgeries,
		Answers:                   answers,
		SchemaVersion:             int32(p.SchemaVersion),
	})
	if err != nil {
		return nil, err
	}
	return mapper.DBIntakeToDomain(row), nil
}

func (r *repository) GetIntakeByID(ctx context.Context, id uuid.UUID) (*domain.Intake, error) {
	row, err := r.q.GetIntakeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrIntakeNotFound
		}
		return nil, err
	}
	return mapper.DBIntakeToDomain(row), nil
}
