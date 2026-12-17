package dto

import (
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

// MyPrescriptionStep is one titration step of the patient's current box. For a
// multi-line box (sema Version 1) there are three (Month 1/2/3); a single-line /
// consolidated box has one derived from the headline dose.
type MyPrescriptionStep struct {
	Label      string `json:"label"`
	Strength   string `json:"strength"`
	Sig        string `json:"sig"`
	DaysSupply int    `json:"days_supply"`
}

// MyPrescriptionResponse is the signed-in patient's current prescription for the
// plan view. The frontend computes which step the patient is on from started_at +
// the steps' cumulative days_supply, so no server-side clock is needed.
type MyPrescriptionResponse struct {
	Drug      string               `json:"drug"`
	Strength  string               `json:"strength"`
	Sig       string               `json:"sig"`
	Steps     []MyPrescriptionStep `json:"steps"`
	StartedAt time.Time            `json:"started_at"`
}

func moleculeLabel(m domain.Molecule) string {
	switch m {
	case domain.MoleculeTirzepatide:
		return "Tirzepatide Injectable"
	case domain.MoleculeSemaglutide:
		return "Semaglutide Injectable"
	default:
		return string(m)
	}
}

func NewMyPrescriptionResponse(rx *domain.Prescription) MyPrescriptionResponse {
	steps := make([]MyPrescriptionStep, 0, len(rx.Lines))
	for _, l := range rx.Lines {
		steps = append(steps, MyPrescriptionStep{
			Label:      l.Label,
			Strength:   l.Strength,
			Sig:        l.Sig,
			DaysSupply: l.DaysSupply,
		})
	}
	// Single-line / consolidated boxes keep lines empty — derive one step from the
	// headline so the schedule always has at least one card.
	if len(steps) == 0 {
		steps = append(steps, MyPrescriptionStep{
			Label:      "Current dose",
			Strength:   rx.Strength,
			Sig:        rx.Sig,
			DaysSupply: rx.DaysSupply,
		})
	}
	return MyPrescriptionResponse{
		Drug:      moleculeLabel(rx.Molecule),
		Strength:  rx.Strength,
		Sig:       rx.Sig,
		Steps:     steps,
		StartedAt: rx.CreatedAt,
	}
}
