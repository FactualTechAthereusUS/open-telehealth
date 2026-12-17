package transmit

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/google/uuid"
)

func testPatient() *domain.Patient {
	phone := "5555555555"
	return &domain.Patient{
		ID: uuid.New(), FirstName: "Jane", LastName: "Doe",
		DateOfBirth: time.Date(1990, 3, 5, 0, 0, 0, 0, time.UTC),
		SexAtBirth:  "female", Email: "jane@example.com", Phone: &phone,
		ShipStreet: "1 Main St", ShipApt: "Apt 2", ShipCity: "Austin", ShipState: "TX", ShipZip: "78701",
	}
}

func testPhysician() *domain.Physician {
	first, last := "Frank", "Suppa"
	return &domain.Physician{ID: uuid.New(), FirstName: &first, LastName: &last}
}

func testPrescription(daysSupply int, lines []domain.DoseLine) *domain.Prescription {
	return &domain.Prescription{
		ID: uuid.New(), CaseID: uuid.New(), PatientID: uuid.New(), PhysicianID: uuid.New(),
		Molecule: domain.Molecule("tirzepatide"), Strength: "22mg-4mg/mL MDV",
		DaysSupply: daysSupply, PhysicianNPI: "1700199213",
		EsignSignedAt: time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC),
		Lines:         lines,
	}
}

func seqUUID() func() string {
	n := 0
	return func() string {
		n++
		return fmt.Sprintf("uuid-%d", n)
	}
}

// Tirz 84-day titration: three per-month lines, one product — must collapse into
// ONE drug line with the summed vial count and all dose steps in directions.
func TestBuildOrder_ConsolidatesTirz84Day(t *testing.T) {
	p := testPrescription(84, []domain.DoseLine{
		{Label: "Month 1", ProductID: "202355193", DrugName: "SE22-Tirzepatide/Pyridoxine", Strength: "22mg-4mg/mL MDV", QtyML: 1, DaysSupply: 28, Sig: "Inject 2.2mg weekly."},
		{Label: "Month 2", ProductID: "202355193", DrugName: "SE22-Tirzepatide/Pyridoxine", Strength: "22mg-4mg/mL MDV", QtyML: 1, DaysSupply: 28, Sig: "Inject 4.4mg weekly."},
		{Label: "Month 3", ProductID: "202355193", DrugName: "SE22-Tirzepatide/Pyridoxine", Strength: "22mg-4mg/mL MDV", QtyML: 2, DaysSupply: 28, Sig: "Inject 6.6mg weekly."},
	})

	order, err := BuildOrder(p, testPatient(), testPhysician(), "TX", "ref-1", 42, seqUUID())
	if err != nil {
		t.Fatalf("BuildOrder: %v", err)
	}
	if len(order.Lines) != 2 {
		t.Fatalf("lines = %d, want 2 (drug + syringes)", len(order.Lines))
	}
	drug := order.Lines[0]
	if drug.Quantity != "4" {
		t.Errorf("drug quantity = %q, want 4 (1+1+2 vials)", drug.Quantity)
	}
	if drug.DaysSupply != 84 {
		t.Errorf("drug daysSupply = %d, want 84 (box supply)", drug.DaysSupply)
	}
	for _, want := range []string{"Month 1: Inject 2.2mg weekly.", "Month 2: Inject 4.4mg weekly.", "Month 3: Inject 6.6mg weekly."} {
		if !strings.Contains(drug.Directions, want) {
			t.Errorf("directions missing %q: %s", want, drug.Directions)
		}
	}
	syr := order.Lines[1]
	if syr.LFProductID != syringeProductID || syr.Quantity != "20" || syr.DaysSupply != 84 {
		t.Errorf("syringe line = %+v, want product %d qty 20 days 84", syr, syringeProductID)
	}
	if drug.UUID == syr.UUID || drug.UUID == "" {
		t.Errorf("lines must carry distinct non-empty uuids: %q vs %q", drug.UUID, syr.UUID)
	}
}

// Sema 84-day titration spans two products — the one 3-line case: 1.5 mg/mL for
// months 1–2 (qty 3), 5 mg/mL for month 3 (qty 1), plus syringes.
func TestBuildOrder_Sema84DayTwoProducts(t *testing.T) {
	p := testPrescription(84, []domain.DoseLine{
		{Label: "Month 1", ProductID: "202468305", DrugName: "SE1.5-Semaglutide/Pyridoxine", Strength: "1.5mg-8mg/mL MDV", QtyML: 1, DaysSupply: 28, Sig: "Weeks 1-4: Inject 0.21 mg weekly."},
		{Label: "Month 2", ProductID: "202468305", DrugName: "SE1.5-Semaglutide/Pyridoxine", Strength: "1.5mg-8mg/mL MDV", QtyML: 2, DaysSupply: 28, Sig: "Weeks 5-8: Inject 0.42 mg weekly."},
		{Label: "Month 3", ProductID: "201234168", DrugName: "SE5-Semaglutide/Pyridoxine", Strength: "5mg-8mg/mL MDV", QtyML: 1, DaysSupply: 28, Sig: "Weeks 9-12: Inject 0.88 mg weekly."},
	})

	order, err := BuildOrder(p, testPatient(), testPhysician(), "TX", "ref-2", 42, seqUUID())
	if err != nil {
		t.Fatalf("BuildOrder: %v", err)
	}
	if len(order.Lines) != 3 {
		t.Fatalf("lines = %d, want 3 (two drug products + syringes)", len(order.Lines))
	}
	if order.Lines[0].LFProductID != 202468305 || order.Lines[0].Quantity != "3" {
		t.Errorf("line 1 = product %d qty %s, want 202468305 qty 3", order.Lines[0].LFProductID, order.Lines[0].Quantity)
	}
	if order.Lines[1].LFProductID != 201234168 || order.Lines[1].Quantity != "1" {
		t.Errorf("line 2 = product %d qty %s, want 201234168 qty 1", order.Lines[1].LFProductID, order.Lines[1].Quantity)
	}
	// Month 3's single-line group keeps its sig verbatim (no label prefix).
	if order.Lines[1].Directions != "Weeks 9-12: Inject 0.88 mg weekly." {
		t.Errorf("line 2 directions = %q", order.Lines[1].Directions)
	}
	if order.Lines[2].Quantity != "20" {
		t.Errorf("syringes = %q, want 20 for an 84-day box", order.Lines[2].Quantity)
	}
}

// Monthly box: one drug line as-is + 10 syringes; patient/prescriber mapping.
func TestBuildOrder_Monthly(t *testing.T) {
	p := testPrescription(28, []domain.DoseLine{
		{Label: "Month 1", ProductID: "202468305", DrugName: "SE1.5-Semaglutide/Pyridoxine", Strength: "1.5mg-8mg/mL MDV", QtyML: 1, DaysSupply: 28, Sig: "Weeks 1-4: Inject 0.21 mg weekly."},
	})

	order, err := BuildOrder(p, testPatient(), testPhysician(), "TX", "ref-3", 7, seqUUID())
	if err != nil {
		t.Fatalf("BuildOrder: %v", err)
	}
	if len(order.Lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(order.Lines))
	}
	if order.Lines[0].Directions != "Weeks 1-4: Inject 0.21 mg weekly." {
		t.Errorf("single-line directions must be the sig verbatim, got %q", order.Lines[0].Directions)
	}
	if order.Lines[1].Quantity != "10" {
		t.Errorf("syringes = %q, want 10 for a 28-day box", order.Lines[1].Quantity)
	}
	if order.Patient.Gender != "f" || order.Patient.DateOfBirth != "1990-03-05" {
		t.Errorf("patient mapping wrong: %+v", order.Patient)
	}
	if order.Prescriber.NPI != "1700199213" || order.Prescriber.LicenseState != "TX" {
		t.Errorf("prescriber mapping wrong: %+v", order.Prescriber)
	}
	if order.Shipping.ServiceCode != shippingServiceCode {
		t.Errorf("shipping service = %d, want %d", order.Shipping.ServiceCode, shippingServiceCode)
	}
	if order.ReferenceID != "ref-3" {
		t.Errorf("referenceID = %q", order.ReferenceID)
	}
	if order.Lines[0].DateWritten != "2026-07-19" {
		t.Errorf("dateWritten = %q, want the e-sign date", order.Lines[0].DateWritten)
	}
}

func TestBuildOrder_Errors(t *testing.T) {
	if _, err := BuildOrder(testPrescription(28, nil), testPatient(), testPhysician(), "TX", "r", 1, seqUUID()); err == nil {
		t.Error("no drug lines must error")
	}

	p := testPrescription(28, []domain.DoseLine{{Label: "Month 1", ProductID: "202468305", DrugName: "x", QtyML: 1, Sig: "s"}})
	noAddr := testPatient()
	noAddr.ShipStreet = ""
	if _, err := BuildOrder(p, noAddr, testPhysician(), "TX", "r", 1, seqUUID()); err == nil {
		t.Error("missing shipping address must error")
	}

	bad := testPrescription(28, []domain.DoseLine{{Label: "Month 1", ProductID: "not-a-number", DrugName: "x", QtyML: 1, Sig: "s"}})
	if _, err := BuildOrder(bad, testPatient(), testPhysician(), "TX", "r", 1, seqUUID()); err == nil {
		t.Error("non-numeric product id must error")
	}
}
