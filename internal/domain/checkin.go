package domain

import (
	"time"

	"github.com/google/uuid"
)

type CheckInStatus string

const (
	CheckInStatusPending   CheckInStatus = "pending"
	CheckInStatusSubmitted CheckInStatus = "submitted"
	CheckInStatusReviewed  CheckInStatus = "reviewed"
)

// CheckInAnswer is one self-describing answer. The question text + type are snapshotted
// alongside the answer so a stored check-in stays interpretable as a medical record,
// even after the code-defined question schema changes.
type CheckInAnswer struct {
	Key      string `json:"key"`
	Question string `json:"question"`
	Type     string `json:"type"`
	Answer   string `json:"answer"`
}

// CheckIn is one 90-day continuation check-in for a patient (rolling per-patient clock).
type CheckIn struct {
	ID            uuid.UUID       `json:"id"`
	PatientID     uuid.UUID       `json:"patient_id"`
	CycleIndex    int             `json:"cycle_index"`
	SchemaVersion int             `json:"schema_version"`
	Answers       []CheckInAnswer `json:"answers"`
	Status        CheckInStatus   `json:"status"`
	DueAt         time.Time       `json:"due_at"`
	CaseID        *uuid.UUID      `json:"case_id,omitempty"`
	SubmittedAt   *time.Time      `json:"submitted_at,omitempty"`
	ReviewedBy    *uuid.UUID      `json:"reviewed_by,omitempty"`
	ReviewedAt    *time.Time      `json:"reviewed_at,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}
