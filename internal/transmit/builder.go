// Package transmit closes the approve→pharmacy gap: BuildOrder maps a signed
// prescription into the gateway's Order shape, and the outbox worker submits
// pending pharmacy_orders through the pharmacy gateway.
package transmit

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/pharmacygateway"
)

// LifeFile dispensing constants (docs/lifefile/LIFEFILE-INTEGRATION.md §4–5).
const (
	shippingServiceCode = 7780 // UPS Next Day Air
	drugForm            = "Inj Sol"
	drugScheduleCode    = "L"

	syringeProductID    = 202554458
	SyringeDrugName     = `Subcutaneous Syringe 31G x 5/16" 1mL`
	syringeDrugForm     = "Inj"
	syringeScheduleCode = "O"
)

// SyringesForBox: 10 per 28-day box, 20 per 84-day box. Exported because the
// admin order view shows the same supply line the pharmacy is sent, and a
// dispensing quantity must not be restated anywhere it could drift from this.
func SyringesForBox(daysSupply int) int {
	if daysSupply >= 84 {
		return 20
	}
	return 10
}

// BuildOrder maps a signed prescription (+ its patient, prescriber, and the
// case's assigned state) into the pharmacy-agnostic Order.
//
// Line rules (LIFEFILE-INTEGRATION.md §4.1/4.3): one rxs[] line per product —
// per-month drug lines collapse into one line with the summed vial count
// (quantity = number of 1 mL vials) and every dose step in directions — plus a
// syringe line. daysSupply is the box supply (28/84) on every line.
//
// referenceID is the pharmacy_orders reference (the prescription id) — the key
// the Data Push echoes back. newUUID mints a fresh v4 per line (required on
// every rxType:new).
func BuildOrder(
	p *domain.Prescription,
	patient *domain.Patient,
	phys *domain.Physician,
	licenseState string,
	referenceID string,
	messageID int,
	newUUID func() string,
) (pharmacygateway.Order, error) {
	if len(p.Lines) == 0 {
		return pharmacygateway.Order{}, fmt.Errorf("prescription %s has no drug lines", p.ID)
	}
	// Trim stray whitespace off every free-text field before it reaches the pharmacy
	// (e.g. a "Doe " with a trailing space). Trimming first also makes the address
	// completeness check reject whitespace-only values.
	street := strings.TrimSpace(patient.ShipStreet)
	apt := strings.TrimSpace(patient.ShipApt)
	city := strings.TrimSpace(patient.ShipCity)
	state := strings.TrimSpace(patient.ShipState)
	zip := strings.TrimSpace(patient.ShipZip)
	if street == "" || city == "" || state == "" || zip == "" {
		return pharmacygateway.Order{}, fmt.Errorf("prescription %s: patient shipping address incomplete", p.ID)
	}

	// Collapse per-month lines into one line per product, preserving order.
	type group struct {
		first domain.DoseLine
		qty   int
		sigs  []string
	}
	var productOrder []string
	groups := map[string]*group{}
	for _, l := range p.Lines {
		if l.ProductID == "" {
			return pharmacygateway.Order{}, fmt.Errorf("prescription %s: line %q has no product id", p.ID, l.Label)
		}
		g, ok := groups[l.ProductID]
		if !ok {
			g = &group{first: l}
			groups[l.ProductID] = g
			productOrder = append(productOrder, l.ProductID)
		}
		g.qty += l.QtyML
		g.sigs = append(g.sigs, labeledSig(l))
	}

	dateWritten := p.EsignSignedAt.UTC().Format("2006-01-02")
	lines := make([]pharmacygateway.OrderLine, 0, len(productOrder)+1)
	for _, pid := range productOrder {
		g := groups[pid]
		productID, err := strconv.Atoi(pid)
		if err != nil {
			return pharmacygateway.Order{}, fmt.Errorf("prescription %s: bad product id %q", p.ID, pid)
		}
		directions := g.first.Sig
		if len(g.sigs) > 1 {
			directions = strings.Join(g.sigs, " ")
		}
		lines = append(lines, pharmacygateway.OrderLine{
			LFProductID:   productID,
			DrugName:      g.first.DrugName,
			DrugStrength:  g.first.Strength,
			DrugForm:      drugForm,
			Quantity:      strconv.Itoa(g.qty),
			QuantityUnits: "mL",
			Directions:    directions,
			DaysSupply:    p.DaysSupply,
			Refills:       0,
			ScheduleCode:  drugScheduleCode,
			RxType:        "new",
			UUID:          newUUID(),
			DateWritten:   dateWritten,
			// 503A significant-difference note goes on the compounded drug line only,
			// not the syringe supply line.
			ClinicalDifferenceStatement: p.ClinicalDifferenceStatement,
		})
	}

	syringes := SyringesForBox(p.DaysSupply)
	lines = append(lines, pharmacygateway.OrderLine{
		LFProductID:   syringeProductID,
		DrugName:      SyringeDrugName,
		DrugForm:      syringeDrugForm,
		Quantity:      strconv.Itoa(syringes),
		QuantityUnits: "each",
		Directions:    fmt.Sprintf(`Dispense %d syringes 31G x 5/16" 1mL and %d alcohol prep pads to use as directed for injections.`, syringes, syringes),
		DaysSupply:    p.DaysSupply,
		Refills:       0,
		ScheduleCode:  syringeScheduleCode,
		RxType:        "new",
		UUID:          newUUID(),
		DateWritten:   dateWritten,
	})

	prescriberFirst, prescriberLast := "", ""
	if phys.FirstName != nil {
		prescriberFirst = strings.TrimSpace(*phys.FirstName)
	}
	if phys.LastName != nil {
		prescriberLast = strings.TrimSpace(*phys.LastName)
	}
	phone := ""
	if patient.Phone != nil {
		phone = strings.TrimSpace(*patient.Phone)
	}

	return pharmacygateway.Order{
		MessageID:   messageID,
		ReferenceID: referenceID,
		Patient: pharmacygateway.Patient{
			FirstName:    strings.TrimSpace(patient.FirstName),
			LastName:     strings.TrimSpace(patient.LastName),
			Gender:       lfGender(patient.SexAtBirth),
			DateOfBirth:  patient.DateOfBirth.UTC().Format("2006-01-02"),
			AddressLine1: street,
			AddressLine2: apt,
			City:         city,
			State:        state,
			Zip:          zip,
			PhoneMobile:  phone,
			Email:        strings.TrimSpace(patient.Email),
		},
		Prescriber: pharmacygateway.Prescriber{
			NPI:          p.PhysicianNPI,
			FirstName:    prescriberFirst,
			LastName:     prescriberLast,
			LicenseState: licenseState,
		},
		Shipping: pharmacygateway.Shipping{
			AddressLine1: street,
			AddressLine2: apt,
			City:         city,
			State:        state,
			Zip:          zip,
			ServiceCode:  shippingServiceCode,
		},
		Lines: lines,
	}, nil
}

// labeledSig prefixes a month label ("Month 2: Inject …") so collapsed multi-month
// directions stay unambiguous; sigs that already carry a week range keep it too.
func labeledSig(l domain.DoseLine) string {
	if l.Label == "" {
		return l.Sig
	}
	return l.Label + ": " + l.Sig
}

func lfGender(sexAtBirth string) string {
	switch strings.ToLower(sexAtBirth) {
	case "male":
		return "m"
	case "female":
		return "f"
	}
	return "u"
}
