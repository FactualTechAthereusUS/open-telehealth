package container

import (
	"github.com/FactualTechAthereusUS/open-telehealth/internal/auth"
)

// intakeSessionIssuer adapts the auth JWT provider to intake.SessionIssuer so the
// intake package can mint an auto-login access token without importing auth.
type intakeSessionIssuer struct {
	authProvider auth.AuthProvider
}

func (i intakeSessionIssuer) IssueAccessToken(userID, email, role string) (string, int64, error) {
	tp, err := i.authProvider.GenerateTokenPair(userID, email, role)
	if err != nil {
		return "", 0, err
	}
	return tp.AccessToken, tp.ExpiresIn, nil
}
