package domain

import "errors"

// Authentication errors
var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailAlreadyExists = errors.New("email already exists")
	ErrUserNotFound       = errors.New("user not found")
	ErrAccountSuspended   = errors.New("account is suspended")
	ErrAccountBanned      = errors.New("account is banned")
)

// Token errors
var (
	ErrInvalidToken = errors.New("invalid token")
	ErrTokenExpired = errors.New("token has expired")
	ErrTokenRevoked = errors.New("token has been revoked")
	ErrTokenUsed    = errors.New("token has already been used")
)

// Password errors
var (
	ErrWeakPassword             = errors.New("password does not meet requirements")
	ErrPasswordTooShort         = errors.New("password must be at least 8 characters")
	ErrPasswordTooLong          = errors.New("password must not exceed 20 characters")
	ErrPasswordNoUppercase      = errors.New("password must contain at least one uppercase letter")
	ErrPasswordNoLowercase      = errors.New("password must contain at least one lowercase letter")
	ErrPasswordNoNumber         = errors.New("password must contain at least one number")
	ErrPasswordNoSpecial        = errors.New("password must contain at least one special character")
	ErrIncorrectPassword        = errors.New("current password is incorrect")
	ErrPasswordChangeNotAllowed = errors.New("password change is not available for this account")
)

// Email verification errors
var (
	ErrEmailNotVerified = errors.New("email is not verified")
	ErrAlreadyVerified  = errors.New("email is already verified")
)

// Physician errors
var (
	ErrPhysicianNotFound      = errors.New("physician not found")
	ErrPhysicianAlreadyExists = errors.New("physician already exists")
)

// Case pipeline errors
var (
	ErrPatientNotFound       = errors.New("patient not found")
	ErrIntakeNotFound        = errors.New("intake not found")
	ErrCaseNotFound          = errors.New("case not found")
	ErrPrescriptionNotFound  = errors.New("prescription not found")
	ErrCaseAlreadyDecided    = errors.New("case has already been decided")
	ErrRedFlagLocksApproval  = errors.New("case has a red flag; approval is blocked")
	ErrNoEligiblePharmacy    = errors.New("no pharmacy serves the patient's state")
	ErrSubscriptionNotFound  = errors.New("subscription not found")
	ErrPlanPriceNotFound     = errors.New("plan price not found")
	ErrCaseClaimedByAnother  = errors.New("case claimed by another physician")
	ErrPharmacyOrderNotFound = errors.New("pharmacy order not found")
	ErrPharmacyNotFound      = errors.New("pharmacy not found")
	// ErrReorderAlreadyExists: a reorder case for this renewal invoice already exists
	// (the unique stripe_invoice_id guard). The caller treats it as a no-op.
	ErrReorderAlreadyExists = errors.New("reorder already exists for this invoice")
	// ErrHeldBoxNotFound: the patient has no box held awaiting a check-in (its renewal
	// payment hasn't landed yet), so a check-in approval has nothing to sign + ship.
	ErrHeldBoxNotFound = errors.New("no held box awaiting check-in for this patient")
)

// Check-in / continuation errors
var (
	ErrCheckInNotFound = errors.New("check-in not found")
)

// General errors
var (
	ErrValidationFailed = errors.New("validation failed")
	ErrInternalServer   = errors.New("internal server error")
	ErrUnauthorized     = errors.New("unauthorized")
	ErrForbidden        = errors.New("forbidden")
)

// Rate limiting
var (
	ErrRateLimited = errors.New("too many requests, please try again later")
)
