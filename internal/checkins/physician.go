package checkins

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/google/uuid"
)

// PhysicianDirectory resolves the signed-in physician's active licensed states. Wired
// to the physicians service in the container (interface segregation, like cases).
type PhysicianDirectory interface {
	LicensedStates(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// PhysicianQueueItem is one continuation-queue card: a submitted check-in plus the
// basic patient info the physician sees at a glance. The full Q&A lives behind the
// per-patient history call (the modal), not here.
type PhysicianQueueItem struct {
	CheckInID        uuid.UUID
	PatientID        uuid.UUID
	PatientName      string
	State            string
	Product          string // "" when unknown
	DoseStrength     string // "" when unknown
	BoxSequence      int    // 0 when unknown
	CycleIndex       int
	SubmittedAt      *time.Time
	BaselineWeightLb *float64 // first intake weight; nil when unknown
	CurrentWeightLb  *float64 // parsed from this check-in's answers; nil when not answered
}

// ListForPhysician returns the continuation queue for the signed-in physician: the
// submitted, not-yet-reviewed check-ins for patients in states they're licensed in.
func (s *service) ListForPhysician(ctx context.Context, physicianUserID uuid.UUID) ([]PhysicianQueueItem, error) {
	states, err := s.physicians.LicensedStates(ctx, physicianUserID)
	if err != nil {
		return nil, err
	}
	if len(states) == 0 {
		return []PhysicianQueueItem{}, nil
	}
	return s.repo.ListSubmittedForStates(ctx, states)
}

// GetPatientHistoryForPhysician returns a patient's full check-in history (newest first)
// for the modal. Scope-gated: the physician must be licensed in the patient's state.
func (s *service) GetPatientHistoryForPhysician(ctx context.Context, physicianUserID, patientID uuid.UUID) ([]*domain.CheckIn, error) {
	states, err := s.physicians.LicensedStates(ctx, physicianUserID)
	if err != nil {
		return nil, err
	}
	patient, err := s.patients.GetPatientByID(ctx, patientID)
	if err != nil {
		return nil, err
	}
	if !containsState(states, patient.ShipState) {
		return nil, domain.ErrForbidden
	}
	return s.repo.ListByPatientID(ctx, patientID)
}

func containsState(states []string, state string) bool {
	for _, s := range states {
		if strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(state)) {
			return true
		}
	}
	return false
}

func parseFloatPtr(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

// currentWeightFromAnswers pulls the current_weight_lb answer (a string) out of the
// self-describing answers, so the card can show weight-since-start.
func currentWeightFromAnswers(answers []domain.CheckInAnswer) *float64 {
	for _, a := range answers {
		if a.Key == "current_weight_lb" {
			return parseFloatPtr(a.Answer)
		}
	}
	return nil
}
