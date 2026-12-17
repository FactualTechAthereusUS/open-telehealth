// Package attribution stores ad-click attribution for Meta CAPI: a first-touch
// user_attribution row (per patient) and a per-checkout meta_attribution row (keyed
// by the Stripe payment-intent id). Both hold only ad-click ids + machine data —
// never PHI. Writes are best-effort at the call sites (they never block checkout).
package attribution

import (
	"context"
	"errors"
	"time"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/mapper"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const providerStripe = "stripe"

type UserAttributionInput struct {
	PatientID      uuid.UUID
	Fbclid         *string
	Gclid          *string
	Ttclid         *string
	UtmSource      *string
	UtmMedium      *string
	UtmCampaign    *string
	UtmContent     *string
	UtmTerm        *string
	UtmID          *string
	AffiliateRef   *string
	LandingURL     *string
	LandingReferer *string
	LandingAt      time.Time
}

// UserAttribution is the slice the Purchase fallback needs: rebuild fbc from the
// original fbclid + landing time when no per-checkout row exists.
type UserAttribution struct {
	Fbclid    *string
	LandingAt time.Time
}

type MetaAttributionInput struct {
	PaymentIntentID string
	PatientID       uuid.UUID
	Fbc             string
	Fbp             *string
	ClientIP        *string
	ClientUserAgent *string
}

// MetaAttribution is the fresh, per-checkout identifiers for the Purchase event.
type MetaAttribution struct {
	Fbc             string
	Fbp             *string
	ClientIP        *string
	ClientUserAgent *string
}

type Repository interface {
	InsertUserAttribution(ctx context.Context, in UserAttributionInput) error
	// GetUserAttribution returns nil (no error) when the patient has no row.
	GetUserAttribution(ctx context.Context, patientID uuid.UUID) (*UserAttribution, error)
	InsertMetaAttribution(ctx context.Context, in MetaAttributionInput) error
	// GetMetaAttribution returns nil (no error) when there is no row for the pi.
	GetMetaAttribution(ctx context.Context, paymentIntentID string) (*MetaAttribution, error)
	MarkMetaAttributionSent(ctx context.Context, paymentIntentID string) error
}

type repository struct {
	q *db.Queries
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{q: db.New(pool)}
}

func (r *repository) InsertUserAttribution(ctx context.Context, in UserAttributionInput) error {
	return r.q.InsertUserAttribution(ctx, db.InsertUserAttributionParams{
		PatientID:      in.PatientID,
		Fbclid:         in.Fbclid,
		Gclid:          in.Gclid,
		Ttclid:         in.Ttclid,
		UtmSource:      in.UtmSource,
		UtmMedium:      in.UtmMedium,
		UtmCampaign:    in.UtmCampaign,
		UtmContent:     in.UtmContent,
		UtmTerm:        in.UtmTerm,
		UtmID:          in.UtmID,
		AffiliateRef:   in.AffiliateRef,
		LandingUrl:     in.LandingURL,
		LandingReferer: in.LandingReferer,
		LandingAt:      in.LandingAt,
	})
}

func (r *repository) GetUserAttribution(ctx context.Context, patientID uuid.UUID) (*UserAttribution, error) {
	row, err := r.q.GetUserAttribution(ctx, patientID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &UserAttribution{Fbclid: row.Fbclid, LandingAt: row.LandingAt}, nil
}

func (r *repository) InsertMetaAttribution(ctx context.Context, in MetaAttributionInput) error {
	return r.q.InsertMetaAttribution(ctx, db.InsertMetaAttributionParams{
		Provider:          providerStripe,
		ProviderPaymentID: in.PaymentIntentID,
		PatientID:         mapper.UUIDToPgUUID(in.PatientID),
		Fbc:               in.Fbc,
		Fbp:               in.Fbp,
		ClientIpAddress:   in.ClientIP,
		ClientUserAgent:   in.ClientUserAgent,
	})
}

func (r *repository) GetMetaAttribution(ctx context.Context, paymentIntentID string) (*MetaAttribution, error) {
	row, err := r.q.GetMetaAttribution(ctx, db.GetMetaAttributionParams{
		Provider:          providerStripe,
		ProviderPaymentID: paymentIntentID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &MetaAttribution{
		Fbc:             row.Fbc,
		Fbp:             row.Fbp,
		ClientIP:        row.ClientIpAddress,
		ClientUserAgent: row.ClientUserAgent,
	}, nil
}

func (r *repository) MarkMetaAttributionSent(ctx context.Context, paymentIntentID string) error {
	return r.q.MarkMetaAttributionSent(ctx, db.MarkMetaAttributionSentParams{
		Provider:          providerStripe,
		ProviderPaymentID: paymentIntentID,
	})
}
