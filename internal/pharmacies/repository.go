package pharmacies

import (
	"context"
	"encoding/json"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository reads pharmacy reference data. Coverage is the set of states each
// pharmacy is licensed to ship to; the prescribing resolver consumes it to pick
// the filling pharmacy for a patient's state.
type Repository interface {
	GetCoverage(ctx context.Context) (map[domain.Pharmacy][]string, error)
	GetFormulations(ctx context.Context) (map[domain.Product][]CatalogEntry, error)
	GetDosingLadders(ctx context.Context) (map[domain.Product]map[domain.Pharmacy][]domain.DosingStep, error)
	GetPolicies(ctx context.Context) (map[domain.Pharmacy]domain.PharmacyPolicy, error)
}

// CatalogEntry is one pharmacy's version of a product (its "formulation"): the
// additive/carrier it uses and the physician-facing SKU. The prescribing pre-fill
// turns these into routing candidates for the patient's state.
type CatalogEntry struct {
	Pharmacy domain.Pharmacy
	Carrier  domain.Additive
	SKU      string
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

// GetCoverage returns each active pharmacy mapped to the states it serves. The
// pharmacy code column matches the domain.Pharmacy enum values 1:1.
func (r *repository) GetCoverage(ctx context.Context) (map[domain.Pharmacy][]string, error) {
	rows, err := r.q.ListPharmacyCoverage(ctx)
	if err != nil {
		return nil, err
	}
	coverage := make(map[domain.Pharmacy][]string)
	for _, row := range rows {
		ph := domain.Pharmacy(row.Code)
		coverage[ph] = append(coverage[ph], row.State)
	}
	return coverage, nil
}

// GetFormulations returns the catalog grouped by product — each product mapped to
// its pharmacy versions in priority order (primary first). Only LifeFile is
// seeded today; Partner B / Partner C backups are added when confirmed.
func (r *repository) GetFormulations(ctx context.Context) (map[domain.Product][]CatalogEntry, error) {
	rows, err := r.q.ListFormulations(ctx)
	if err != nil {
		return nil, err
	}
	catalog := make(map[domain.Product][]CatalogEntry)
	for _, row := range rows {
		p := domain.Product(row.Product)
		catalog[p] = append(catalog[p], CatalogEntry{
			Pharmacy: domain.Pharmacy(row.Pharmacy),
			Carrier:  domain.Additive(row.Carrier),
			SKU:      row.Sku,
		})
	}
	return catalog, nil
}

// GetDosingLadders returns the titration ladders grouped by product then pharmacy,
// each ladder ordered lowest rung first. The pre-fill picks the chosen pharmacy's
// ladder and defaults to its first step.
func (r *repository) GetDosingLadders(ctx context.Context) (map[domain.Product]map[domain.Pharmacy][]domain.DosingStep, error) {
	rows, err := r.q.ListDosingSteps(ctx)
	if err != nil {
		return nil, err
	}
	ladders := make(map[domain.Product]map[domain.Pharmacy][]domain.DosingStep)
	for _, row := range rows {
		product := domain.Product(row.Product)
		pharmacy := domain.Pharmacy(row.Pharmacy)
		if ladders[product] == nil {
			ladders[product] = make(map[domain.Pharmacy][]domain.DosingStep)
		}
		var lines []domain.DoseLine
		if len(row.Lines) > 0 {
			if err := json.Unmarshal(row.Lines, &lines); err != nil {
				return nil, err
			}
		}
		ladders[product][pharmacy] = append(ladders[product][pharmacy], domain.DosingStep{
			Label:      row.Label,
			Kind:       domain.DoseKind(row.Kind),
			ProductID:  row.ProductID,
			DrugName:   row.DrugName,
			Strength:   row.Strength,
			QtyML:      int(row.QtyMl),
			DaysSupply: int(row.DaysSupply),
			Sig:        row.Sig,
			Lines:      lines,
		})
	}
	return ladders, nil
}

// GetPolicies returns each active pharmacy's operational policy (refill handling,
// BUD windows, copy cap) keyed by pharmacy. Drives Rx generation and box cadence.
func (r *repository) GetPolicies(ctx context.Context) (map[domain.Pharmacy]domain.PharmacyPolicy, error) {
	rows, err := r.q.ListPharmacyPolicies(ctx)
	if err != nil {
		return nil, err
	}
	policies := make(map[domain.Pharmacy]domain.PharmacyPolicy)
	for _, row := range rows {
		ph := domain.Pharmacy(row.Pharmacy)
		policies[ph] = domain.PharmacyPolicy{
			Pharmacy:        ph,
			HonorsRefills:   row.HonorsRefills,
			SealedBUDDays:   int(row.SealedBudDays),
			PunctureBUDDays: int(row.PunctureBudDays),
			MaxRxPerMonth:   int(row.MaxRxPerMonth),
		}
	}
	return policies, nil
}
