// Package leads is the retargeting-capture store: an email + name recorded at the
// first intake screen, before any account exists, so mid-funnel abandoners can be
// chased later. The win-back sender (worker / admin API) is built on top of this.
package leads

import (
	"context"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	// Upsert records (or refreshes) a screen-1 lead.
	Upsert(ctx context.Context, email string, firstName *string) error
	// MarkConverted flips an open lead to converted once it becomes a patient.
	MarkConverted(ctx context.Context, email string) error
	// MarkDisqualified flips an open lead to disqualified after a permanent hard
	// stop, recording the reason so win-back retargeting excludes it.
	MarkDisqualified(ctx context.Context, email, reason string) error
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) Upsert(ctx context.Context, email string, firstName *string) error {
	return r.q.UpsertLead(ctx, db.UpsertLeadParams{Email: email, FirstName: firstName})
}

func (r *repository) MarkConverted(ctx context.Context, email string) error {
	return r.q.MarkLeadConverted(ctx, email)
}

func (r *repository) MarkDisqualified(ctx context.Context, email, reason string) error {
	return r.q.MarkLeadDisqualified(ctx, db.MarkLeadDisqualifiedParams{Email: email, LastStep: &reason})
}
