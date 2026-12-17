package domain

import (
	"time"

	"github.com/google/uuid"
)

type Molecule string

const (
	MoleculeSemaglutide Molecule = "semaglutide"
	MoleculeTirzepatide Molecule = "tirzepatide"
)

type Pharmacy string

const (
	PharmacyLifeFile Pharmacy = "lifefile"
	PharmacyPartnerB   Pharmacy = "partner_b"
	PharmacyPartnerC  Pharmacy = "partner_c"
)

// Additive is the compounding additive co-formulated with the active drug. NOT a
// shipping carrier — and never patient-facing (physician surfaces only).
type Additive string

const (
	AdditivePyridoxineB6 Additive = "pyridoxine_b6"
	AdditiveGlycine      Additive = "glycine"
	AdditiveNiacinamide  Additive = "niacinamide"
)

type TransmissionStatus string

const (
	TransmissionPending   TransmissionStatus = "pending"
	TransmissionSent      TransmissionStatus = "sent"
	TransmissionConfirmed TransmissionStatus = "confirmed"
	TransmissionFailed    TransmissionStatus = "failed"
)

type Prescription struct {
	ID          uuid.UUID `json:"id"`
	CaseID      uuid.UUID `json:"case_id"`
	PatientID   uuid.UUID `json:"patient_id"`
	PhysicianID uuid.UUID `json:"physician_id"`

	Molecule Molecule `json:"molecule"`
	Form     string   `json:"form"`
	Strength string   `json:"strength"`
	Additive Additive `json:"carrier"`

	Sig        string `json:"sig"`
	Quantity   int    `json:"quantity"`
	DaysSupply int    `json:"days_supply"`
	Refills    int    `json:"refills"`

	Pharmacy          Pharmacy `json:"pharmacy"`
	PharmacyProductID *string  `json:"pharmacy_product_id,omitempty"`

	// ClinicalDifferenceStatement is the prescriber's FDA 503A "significant
	// difference" note for this compound (why it is not a copy of the commercial
	// product). Sent to the pharmacy on the compounded drug lines.
	ClinicalDifferenceStatement string `json:"clinical_difference_statement"`

	// Lines is the authoritative ordered array of drug lines. The flat fields above
	// mirror the headline (first) line. A monthly Rx or a consolidated tirz Rx has
	// one line; sema Version 1 (two-vial) has three (Month 1 / 2 / 3).
	Lines []DoseLine `json:"lines"`

	PhysicianNPI string  `json:"physician_npi"`
	PhysicianDEA *string `json:"physician_dea,omitempty"`

	// E-sign record: proof this physician approved this exact prescription.
	EsignContentHash string    `json:"esign_content_hash"` // SHA-256 of the signed content (tamper-evidence)
	EsignAttestation string    `json:"esign_attestation"`  // the statement the physician agreed to
	EsignSignedAt    time.Time `json:"esign_signed_at"`

	TransmissionStatus TransmissionStatus `json:"transmission_status"`
	TransmittedAt      *time.Time         `json:"transmitted_at,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DoseLine is one drug line of a prescription (or of a dose option's expansion):
// the LifeFile order values plus the sig. A single-line option has one line; sema
// Version 1 (two-vial) has three (Month 1 / 2 / 3).
type DoseLine struct {
	Label      string `json:"label"`
	ProductID  string `json:"product_id"`
	DrugName   string `json:"drug_name"`
	Strength   string `json:"strength"`
	QtyML      int    `json:"qty_ml"`
	DaysSupply int    `json:"days_supply"`
	Sig        string `json:"sig"`
}

// DosingStep is one selectable dose option of a titration ladder for a (pharmacy,
// product): the headline LifeFile values + sig, plus DaysSupply as the BOX supply
// (28 monthly / 84 multi-month, also the ladder selector). Loaded from the
// dosing_steps catalog (seeded via migration), lowest rung first. Lines holds the
// option's expansion when it is more than one drug line (sema Version 1).
// DoseKind splits a pharmacy's dose ladder into the new-patient ramp and the
// steady doses for a patient already on a GLP-1. The pre-fill picks one based on
// the intake's glp1_use flag.
type DoseKind string

const (
	DoseKindTitration   DoseKind = "titration"
	DoseKindMaintenance DoseKind = "maintenance"
)

type DosingStep struct {
	Label      string     `json:"label"`
	Kind       DoseKind   `json:"kind"`
	ProductID  string     `json:"product_id"`
	DrugName   string     `json:"drug_name"`
	Strength   string     `json:"strength"`
	QtyML      int        `json:"qty_ml"`
	DaysSupply int        `json:"days_supply"`
	Sig        string     `json:"sig"`
	Lines      []DoseLine `json:"lines,omitempty"`
}

// ResolveLines returns the option's drug lines: the explicit multi-line expansion
// when present (sema Version 1), otherwise a single line derived from the headline
// fields (monthly rungs, consolidated tirz).
func (s DosingStep) ResolveLines() []DoseLine {
	if len(s.Lines) > 0 {
		return s.Lines
	}
	return []DoseLine{{
		Label:      s.Label,
		ProductID:  s.ProductID,
		DrugName:   s.DrugName,
		Strength:   s.Strength,
		QtyML:      s.QtyML,
		DaysSupply: s.DaysSupply,
		Sig:        s.Sig,
	}}
}
