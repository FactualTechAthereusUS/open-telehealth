package pricing

import (
	"context"
	"errors"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository looks up the server-owned price for a (product, plan).
type Repository interface {
	GetPrice(ctx context.Context, product domain.Product, plan domain.Plan) (*domain.PlanPrice, error)
	// ListPrices returns every active price, for the public checkout display.
	ListPrices(ctx context.Context) ([]*domain.PlanPrice, error)
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) GetPrice(ctx context.Context, product domain.Product, plan domain.Plan) (*domain.PlanPrice, error) {
	row, err := r.q.GetPlanPrice(ctx, db.GetPlanPriceParams{
		Product: string(product),
		Plan:    string(plan),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrPlanPriceNotFound
		}
		return nil, err
	}
	return mapper.DBPlanPriceToDomain(row), nil
}

func (r *repository) ListPrices(ctx context.Context) ([]*domain.PlanPrice, error) {
	rows, err := r.q.ListPlanPrices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.PlanPrice, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapper.DBPlanPriceToDomain(row))
	}
	return out, nil
}
