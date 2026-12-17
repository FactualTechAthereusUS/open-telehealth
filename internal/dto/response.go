package dto

type APIResponse struct {
	Success    bool        `json:"success"`
	StatusCode int         `json:"status_code"`
	Message    string      `json:"message"`
	Data       interface{} `json:"data,omitempty"`
	Error      *APIError   `json:"error,omitempty"`
}

type APIError struct {
	Code    string `json:"code"`
	Details string `json:"details"`
}

func NewSuccessResponse(statusCode int, message string, data interface{}) APIResponse {
	return APIResponse{
		Success:    true,
		StatusCode: statusCode,
		Message:    message,
		Data:       data,
	}
}

func NewErrorResponse(statusCode int, message string, code string, details string) APIResponse {
	return APIResponse{
		Success:    false,
		StatusCode: statusCode,
		Message:    message,
		Error: &APIError{
			Code:    code,
			Details: details,
		},
	}
}

// Common error codes
const (
	ErrCodeValidation               = "VALIDATION_ERROR"
	ErrCodeInvalidCreds             = "INVALID_CREDENTIALS"
	ErrCodeInvalidToken             = "INVALID_TOKEN"
	ErrCodeTokenExpired             = "TOKEN_EXPIRED"
	ErrCodeEmailExists              = "EMAIL_ALREADY_EXISTS"
	ErrCodeEmailNotVerified         = "EMAIL_NOT_VERIFIED"
	ErrCodeWeakPassword             = "WEAK_PASSWORD"
	ErrCodeAlreadyVerified          = "ALREADY_VERIFIED"
	ErrCodeUnauthorized             = "UNAUTHORIZED"
	ErrCodeForbidden                = "FORBIDDEN"
	ErrCodeAccountSuspended         = "ACCOUNT_SUSPENDED"
	ErrCodeAccountBanned            = "ACCOUNT_BANNED"
	ErrCodeUserNotFound             = "USER_NOT_FOUND"
	ErrCodeRateLimited              = "RATE_LIMITED"
	ErrCodeInternalError            = "INTERNAL_ERROR"
	ErrCodeIncorrectPassword        = "INCORRECT_PASSWORD"
	ErrCodePasswordChangeNotAllowed = "PASSWORD_CHANGE_NOT_ALLOWED"
	ErrCodePhysicianNotFound        = "PHYSICIAN_NOT_FOUND"
	ErrCodePhysicianAlreadyExists   = "PHYSICIAN_ALREADY_EXISTS"
	ErrCodeCaseNotFound             = "CASE_NOT_FOUND"
	ErrCodeCaseAlreadyDecided       = "CASE_ALREADY_DECIDED"
	ErrCodeCaseClaimed              = "CASE_CLAIMED_BY_ANOTHER"
	ErrCodeRedFlagLocked            = "RED_FLAG_LOCKED"
	ErrCodeNoEligiblePharmacy       = "NO_ELIGIBLE_PHARMACY"
	ErrCodeCheckInNotFound          = "CHECK_IN_NOT_FOUND"
	ErrCodeHeldBoxNotFound          = "HELD_BOX_NOT_FOUND"
)

type PaginatedResponse struct {
	Items      interface{} `json:"items"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
}
