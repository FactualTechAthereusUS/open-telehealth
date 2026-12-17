// Command seed inserts demo patients, intakes, and cases so the physician queue
// has data to work with before the patient portal exists. Each demo case is
// crafted to exercise a different safety-flag outcome. Run with the same .env as
// the server: `go run ./cmd/seed`.
package main

import (
	"context"
	"log"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/cases"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/config"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/patients"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// servedStates are the states with an active licensed physician for the demo.
var servedStates = map[string]bool{"TX": true, "FL": true, "NY": true, "AZ": true}

type demo struct {
	first, last, sex, email, state string
	dobYear                        int
	product                        domain.Product
	plan                           domain.Plan
	hoursAgo                       int
	mutate                         func(*patients.CreateIntakeParams)
}

func baseIntake(pid uuid.UUID) patients.CreateIntakeParams {
	return patients.CreateIntakeParams{
		PatientID:     pid,
		HeightIn:      66,
		WeightLb:      205,
		BMI:           33.1,
		MTCHistory:    domain.TriStateNo,
		MEN2History:   domain.TriStateNo,
		SchemaVersion: 1,
	}
}

func demos() []demo {
	return []demo{
		{"Ava", "Reed", "female", "ava@example.com", "TX", 1989, domain.ProductSemaInjectable, domain.PlanThreeMonth, 20,
			func(i *patients.CreateIntakeParams) {}}, // clean → none
		{"Marcus", "Hill", "male", "marcus@example.com", "FL", 1980, domain.ProductTirzInjectable, domain.PlanMonthly, 16,
			func(i *patients.CreateIntakeParams) { i.GLP1Use = true }}, // yellow → prior GLP-1
		{"Nina", "Barnes", "female", "nina@example.com", "AZ", 1992, domain.ProductSemaInjectable, domain.PlanSixMonth, 12,
			func(i *patients.CreateIntakeParams) { i.MEN2History = domain.TriStateUnknown }}, // yellow → unknown
		{"Ivy", "Cole", "female", "ivy@example.com", "NY", 1985, domain.ProductSemaInjectable, domain.PlanMonthly, 8,
			func(i *patients.CreateIntakeParams) { i.BMI = 26.4 }}, // red → BMI below threshold
		{"Owen", "Diaz", "male", "owen@example.com", "TX", 1978, domain.ProductTirzInjectable, domain.PlanTwelveMonth, 5,
			func(i *patients.CreateIntakeParams) { i.MTCHistory = domain.TriStateYes }}, // red → MTC
		{"Ruby", "Frost", "female", "ruby@example.com", "CA", 1990, domain.ProductSemaInjectable, domain.PlanMonthly, 2,
			func(i *patients.CreateIntakeParams) {}}, // red → state not served (CA)
		{"Leah", "Gomez", "female", "leah@example.com", "FL", 1983, domain.ProductSemaInjectable, domain.PlanThreeMonth, 1,
			func(i *patients.CreateIntakeParams) {
				i.BMI = 28.2
				i.Comorbidities = []string{domain.ComorbidityHighBloodPressure}
			}}, // none → BMI 28 rescued by comorbidity
	}
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.Database.DatabaseURL())
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	patientRepo := patients.NewRepository(pool)
	// nil directory/catalog/prescriptions/pharmacyOrders/payments/subs/tx/notifier: the
	// seed only creates cases, never reads the queue/review or records a decision.
	caseSvc := cases.NewService(cases.NewRepository(pool), patientRepo, nil, nil, nil, nil, nil, nil, nil, "", "", nil)

	now := time.Now()
	for _, d := range demos() {
		patient, err := patientRepo.CreatePatient(ctx, patients.CreatePatientParams{
			FirstName:   d.first,
			LastName:    d.last,
			DateOfBirth: time.Date(d.dobYear, time.June, 15, 0, 0, 0, 0, time.UTC),
			SexAtBirth:  d.sex,
			Email:       d.email,
			ShipState:   d.state,
		})
		if err != nil {
			log.Fatalf("create patient %s: %v", d.email, err)
		}

		ip := baseIntake(patient.ID)
		d.mutate(&ip)
		intake, err := patientRepo.CreateIntake(ctx, ip)
		if err != nil {
			log.Fatalf("create intake %s: %v", d.email, err)
		}

		submittedAt := now.Add(-time.Duration(d.hoursAgo) * time.Hour)
		c, err := caseSvc.CreateNewCase(ctx, cases.NewCaseInput{
			IntakeID:     intake.ID,
			Product:      d.product,
			Plan:         d.plan,
			ServedStates: servedStates,
			SubmittedAt:  submittedAt,
			AsOf:         now,
		})
		if err != nil {
			log.Fatalf("create case %s: %v", d.email, err)
		}

		log.Printf("seeded %-6s %-12s %-3s %-16s → %s", d.first, d.last, d.state, d.product, c.FlagStatus)
	}

	log.Printf("done — %d demo cases seeded", len(demos()))
}
