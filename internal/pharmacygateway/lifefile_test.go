package pharmacygateway

import (
	"encoding/json"
	"strings"
	"testing"
)

// Compile-time check that LifeFileGateway satisfies the strategy interface.
var _ PharmacyGateway = (*LifeFileGateway)(nil)

// sampleTirzOrder is a confirmed-format tirz 84-day titration (one drug line with
// the escalation in the directions) + the separate syringe line. Uses a TEST
// patient/address — no real PHI, no network call.
func sampleTirzOrder() Order {
	return Order{
		MessageID:   1001,
		ReferenceID: "presc_test_0001",
		Patient: Patient{
			FirstName: "Test", LastName: "Patient", Gender: "f",
			DateOfBirth:  "1990-05-14",
			AddressLine1: "123 Test St", City: "Austin", State: "TX", Zip: "78701",
			PhoneMobile: "(512) 555-0100", Email: "test@example.com",
		},
		Prescriber: Prescriber{NPI: "1477783827", FirstName: "Scott", LastName: "Nass", LicenseState: "TX"},
		Shipping:   Shipping{AddressLine1: "123 Test St", City: "Austin", State: "TX", Zip: "78701", ServiceCode: 7780},
		Lines: []OrderLine{
			{
				LFProductID: 202355193, DrugName: "SE22- Tirzepatide/Pyridoxine",
				DrugStrength: "22mg--4mg/mL MDV", DrugForm: "Inj Sol",
				Quantity: "4", QuantityUnits: "ml",
				Directions: "Weeks 1-4 Inject 2.2mg (10 units) subcutaneously weekly. Weeks 5-8 Inject 4.4mg (20 units) subcutaneously weekly. Weeks 9-12 Inject 6.6mg (30 units) subcutaneously weekly. Discard 28 days after vial puncture.",
				DaysSupply: 84, Refills: 0, ScheduleCode: "L",
				RxType: "new", UUID: "11111111-1111-4111-8111-111111111111", DateWritten: "2026-07-11",
			},
			{
				LFProductID: 202554458, DrugName: "Subcutaneous Syringe 31G x 5/16\" 1mL",
				DrugForm: "Inj", Quantity: "20", QuantityUnits: "each",
				Directions: "Dispense 20 syringes 31G x 5/16\" 1mL and 20 alcohol prep pads to use as directed for injections.",
				DaysSupply: 84, Refills: 0, ScheduleCode: "O",
				RxType: "new", UUID: "22222222-2222-4222-8222-222222222222", DateWritten: "2026-07-11",
			},
		},
	}
}

func newTestGateway() *LifeFileGateway {
	return NewLifeFileGateway(LifeFileConfig{PracticeID: 0, PayorType: "doc"})
}

func TestBuildPayload_Structure(t *testing.T) {
	g := newTestGateway()
	got := g.buildPayload(sampleTirzOrder())

	if got.Message.ID != 1001 {
		t.Errorf("message.id = %d, want 1001", got.Message.ID)
	}
	if got.Order.General.ReferenceID != "presc_test_0001" {
		t.Errorf("referenceId = %q", got.Order.General.ReferenceID)
	}
	if got.Order.Prescriber.NPI != "1477783827" {
		t.Errorf("prescriber.npi = %q", got.Order.Prescriber.NPI)
	}
	if got.Order.Practice.ID != 0 {
		t.Errorf("practice.id = %d, want 0", got.Order.Practice.ID)
	}
	if got.Order.Patient.DateOfBirth != "1990-05-14" {
		t.Errorf("patient.dateOfBirth = %q", got.Order.Patient.DateOfBirth)
	}
	if got.Order.Shipping.Service != 7780 {
		t.Errorf("shipping.service = %d, want 7780", got.Order.Shipping.Service)
	}
	if got.Order.Billing.PayorType != "doc" {
		t.Errorf("billing.payorType = %q, want doc", got.Order.Billing.PayorType)
	}

	if len(got.Order.Rxs) != 2 {
		t.Fatalf("rxs length = %d, want 2 (drug + syringe)", len(got.Order.Rxs))
	}
	drug, syringe := got.Order.Rxs[0], got.Order.Rxs[1]

	if drug.ScheduleCode != "L" {
		t.Errorf("drug scheduleCode = %q, want L", drug.ScheduleCode)
	}
	if syringe.ScheduleCode != "O" {
		t.Errorf("syringe scheduleCode = %q, want O", syringe.ScheduleCode)
	}
	if drug.Refills != 0 || syringe.Refills != 0 {
		t.Errorf("refills must be 0 (LifeFile honors no refills)")
	}
	if drug.RxType != "new" || drug.UUID == "" {
		t.Errorf("new Rx must carry rxType=new + a uuid, got type=%q uuid=%q", drug.RxType, drug.UUID)
	}
	if !strings.Contains(drug.Directions, "Weeks 9-12") {
		t.Errorf("titration directions missing the final step: %q", drug.Directions)
	}
}

func TestParseWebhook_DataPush(t *testing.T) {
	g := newTestGateway()
	// The array shape + fields are from docs/lifefile/original-source/Data push Elements.md.
	body := []byte(`[
	  {"pharmacyLocation":"lifefilepharmacy","fillId":"123456789","rxNumber":"123456",
	   "orderId":"12345678","referenceId":"presc_test_0001","rxStatus":"Rx Shipping Pickup",
	   "rxStatusDateTime":"2024-08-21T09:24:24","trackingNumber":"1Z99VXXXXXXXX91502"},
	  {"pharmacyLocation":"lifefilepharmacy","fillId":"123456790","rxNumber":"123457",
	   "orderId":"12345678","referenceId":"presc_test_0001","rxStatus":"Something New"}
	]`)

	updates, err := g.ParseWebhook(nil, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if len(updates) != 2 {
		t.Fatalf("got %d updates, want 2", len(updates))
	}

	shipped := updates[0]
	if shipped.ReferenceID != "presc_test_0001" {
		t.Errorf("referenceId = %q", shipped.ReferenceID)
	}
	if shipped.ExternalOrderID != "12345678" {
		t.Errorf("orderId = %q", shipped.ExternalOrderID)
	}
	if shipped.Status != StatusShipped {
		t.Errorf("status = %q, want %q", shipped.Status, StatusShipped)
	}
	if shipped.TrackingNumber != "1Z99VXXXXXXXX91502" {
		t.Errorf("tracking = %q", shipped.TrackingNumber)
	}

	// An unrecognized status must degrade to StatusUnknown, not error out.
	if updates[1].Status != StatusUnknown {
		t.Errorf("unmapped status = %q, want %q", updates[1].Status, StatusUnknown)
	}
}

// TestBuildPayload_DryRun prints the exact JSON we would POST — run with -v.
func TestBuildPayload_DryRun(t *testing.T) {
	g := newTestGateway()
	body, err := json.MarshalIndent(g.buildPayload(sampleTirzOrder()), "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	t.Logf("LifeFile POST /order body:\n%s", body)
}
