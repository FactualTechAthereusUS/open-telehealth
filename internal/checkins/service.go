package checkins

import (
	"context"
	"strings"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/google/uuid"
)

// PatientLookup resolves patients for the check-in flows. Satisfied by the patients
// repository; kept as a small interface so checkins doesn't import patients.
type PatientLookup interface {
	GetPatientByUserID(ctx context.Context, userID uuid.UUID) (*domain.Patient, error)
	GetPatientByID(ctx context.Context, id uuid.UUID) (*domain.Patient, error)
}

// CaseReleaser signs + ships the box a patient's approved check-in gates. Wired to the
// cases service in the container (checkins -> cases, one-way — no import cycle). It also
// enforces the physician's state scope and that a paid held box actually exists.
type CaseReleaser interface {
	ReleaseHeldBox(ctx context.Context, physicianUserID, patientID uuid.UUID) (*domain.Case, *domain.Prescription, error)
}

// CheckInView is a pending check-in plus the question set the patient must answer.
type CheckInView struct {
	CheckIn   *domain.CheckIn
	Questions []Question
}

type Service interface {
	// GetMyCheckIn returns the signed-in patient's current pending check-in + questions.
	// ErrCheckInNotFound when nothing is due.
	GetMyCheckIn(ctx context.Context, userID uuid.UUID) (*CheckInView, error)
	// SubmitMyCheckIn records the patient's answers against their pending check-in.
	SubmitMyCheckIn(ctx context.Context, userID uuid.UUID, answers map[string]string) (*domain.CheckIn, error)

	// ListForPhysician is the physician's continuation queue (license-scoped card list).
	ListForPhysician(ctx context.Context, physicianUserID uuid.UUID) ([]PhysicianQueueItem, error)
	// GetPatientHistoryForPhysician is a patient's full check-in history for the modal.
	GetPatientHistoryForPhysician(ctx context.Context, physicianUserID, patientID uuid.UUID) ([]*domain.CheckIn, error)
	// ApproveCheckIn is the physician's continuation approval: it releases (signs + ships)
	// the patient's held box and marks the check-in reviewed. Scope + a paid held box are
	// enforced by ReleaseHeldBox.
	ApproveCheckIn(ctx context.Context, physicianUserID, checkInID uuid.UUID) (*domain.CheckIn, error)
}

type service struct {
	repo       Repository
	patients   PatientLookup
	physicians PhysicianDirectory
	releaser   CaseReleaser
}

func NewService(repo Repository, patients PatientLookup, physicians PhysicianDirectory, releaser CaseReleaser) Service {
	return &service{repo: repo, patients: patients, physicians: physicians, releaser: releaser}
}

func (s *service) GetMyCheckIn(ctx context.Context, userID uuid.UUID) (*CheckInView, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ci, err := s.repo.GetPendingByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	return &CheckInView{CheckIn: ci, Questions: Questions()}, nil
}

func (s *service) SubmitMyCheckIn(ctx context.Context, userID uuid.UUID, raw map[string]string) (*domain.CheckIn, error) {
	patient, err := s.patients.GetPatientByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ci, err := s.repo.GetPendingByPatientID(ctx, patient.ID)
	if err != nil {
		return nil, err
	}
	answers, err := buildAnswers(raw)
	if err != nil {
		return nil, err
	}
	return s.repo.Submit(ctx, ci.ID, patient.ID, answers)
}

// ApproveCheckIn releases the patient's held box (signs + ships it) and then marks the
// check-in reviewed, stamped with the signing physician and the box's case id. The
// physician's state scope and the existence of a paid held box are both enforced by
// ReleaseHeldBox, so a physician out of scope (or a box whose payment hasn't landed)
// fails there before the check-in is touched.
func (s *service) ApproveCheckIn(ctx context.Context, physicianUserID, checkInID uuid.UUID) (*domain.CheckIn, error) {
	ci, err := s.repo.GetByID(ctx, checkInID)
	if err != nil {
		return nil, err
	}
	if ci.Status != domain.CheckInStatusSubmitted {
		// Not answered yet, or already reviewed — nothing to approve.
		return nil, domain.ErrCheckInNotFound
	}

	signedCase, _, err := s.releaser.ReleaseHeldBox(ctx, physicianUserID, ci.PatientID)
	if err != nil {
		return nil, err
	}

	// ReleaseHeldBox stamps the signing physician onto the case (reviewed_by), so reuse
	// it as the check-in's reviewer — checkins needs no physician lookup of its own.
	var physicianID uuid.UUID
	if signedCase.ReviewedBy != nil {
		physicianID = *signedCase.ReviewedBy
	}
	return s.repo.MarkReviewed(ctx, ci.ID, physicianID, signedCase.ID)
}

// buildAnswers evaluates the code-defined question set against the raw answers,
// requires every ACTIVE question to be answered, and returns the self-describing
// snapshot to persist. Conditional questions are included only when active.
func buildAnswers(raw map[string]string) ([]domain.CheckInAnswer, error) {
	out := make([]domain.CheckInAnswer, 0, len(checkInQuestionsV1))
	for _, q := range checkInQuestionsV1 {
		if !q.isActive(raw) {
			continue
		}
		val := strings.TrimSpace(raw[q.Key])
		if val == "" {
			return nil, domain.ErrValidationFailed
		}
		out = append(out, domain.CheckInAnswer{
			Key:      q.Key,
			Question: q.Prompt,
			Type:     string(q.Type),
			Answer:   val,
		})
	}
	return out, nil
}
