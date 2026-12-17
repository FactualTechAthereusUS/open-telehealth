// Package webhooks receives inbound pharmacy status pushes. Auth is a per-pharmacy
// shared secret (BasicAuth password or Bearer token) checked against the SHA-256
// hash stored in pharmacy_webhook_tokens.
package webhooks

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"

	db "github.com/FactualTechAthereusUS/open-telehealth/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Verifier authenticates an inbound webhook by comparing SHA-256 of the presented
// shared secret against the active stored hash for that pharmacy + environment.
type Verifier struct {
	q *db.Queries
}

func NewVerifier(pool *pgxpool.Pool) *Verifier {
	return &Verifier{q: db.New(pool)}
}

// Verify reports whether presentedSecret matches the active token. A missing token
// returns (false, nil) — treat as unauthenticated, not an error.
func (v *Verifier) Verify(ctx context.Context, pharmacyCode, environment, presentedSecret string) (bool, error) {
	hash, err := v.q.GetActiveWebhookTokenHash(ctx, db.GetActiveWebhookTokenHashParams{
		PharmacyCode: pharmacyCode,
		Environment:  environment,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	sum := sha256.Sum256([]byte(presentedSecret))
	got := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(hash)) == 1, nil
}
