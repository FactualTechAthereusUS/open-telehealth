package meta

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// Event names Meta recognizes (standard events).
const (
	EventPurchase         = "Purchase"
	EventInitiateCheckout = "InitiateCheckout"
	// EventLead fires when the intake is submitted — the top-of-funnel signal Meta
	// needs volume of. It carries NO clinical data: no product, no dose, no answer.
	EventLead = "Lead"
)

// UserData is the raw (unhashed) identifiers for one person. The client hashes the
// PII fields (em/ph/fn/ln/ct/st/zp/external_id) with SHA-256 before sending; the
// machine fields (fbc/fbp/ip/ua) go plain. NEVER put clinical data here.
type UserData struct {
	Email, Phone, FirstName, LastName, City, State, Zip, ExternalID string
	Fbc, Fbp, ClientIP, ClientUserAgent                            string
}

// CustomData is the commercial detail — value + generic plan label only. No molecule/dose.
type CustomData struct {
	Value       float64
	Currency    string
	ContentName string // generic plan label, e.g. "Your Company 3-Month Plan"
	OrderID     string
}

type Event struct {
	Name    string // EventPurchase / EventInitiateCheckout
	EventID string // = the Stripe payment-intent id (dedups Meta retries)
	User    UserData
	Custom  CustomData
}

var nonDigits = regexp.MustCompile(`\D`)

func hashSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// normalizeEmail: trim + lowercase before hashing (Meta hashes the same way).
func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// normalizePhone: digits only (no +, spaces, dashes) before hashing.
func normalizePhone(s string) string { return nonDigits.ReplaceAllString(s, "") }

// buildUserData hashes PII and attaches machine ids, omitting any empty field.
func buildUserData(u UserData) map[string]any {
	m := map[string]any{}
	if u.Email != "" {
		m["em"] = hashSHA256(normalizeEmail(u.Email))
	}
	if p := normalizePhone(u.Phone); p != "" {
		m["ph"] = hashSHA256(p)
	}
	if u.FirstName != "" {
		m["fn"] = hashSHA256(strings.ToLower(strings.TrimSpace(u.FirstName)))
	}
	if u.LastName != "" {
		m["ln"] = hashSHA256(strings.ToLower(strings.TrimSpace(u.LastName)))
	}
	if u.City != "" {
		m["ct"] = hashSHA256(strings.ToLower(strings.TrimSpace(u.City)))
	}
	if u.State != "" {
		m["st"] = hashSHA256(strings.ToLower(strings.TrimSpace(u.State)))
	}
	if u.Zip != "" {
		m["zp"] = hashSHA256(strings.TrimSpace(u.Zip))
	}
	if u.ExternalID != "" {
		m["external_id"] = hashSHA256(u.ExternalID)
	}
	if u.Fbc != "" {
		m["fbc"] = u.Fbc
	}
	if u.Fbp != "" {
		m["fbp"] = u.Fbp
	}
	if u.ClientIP != "" {
		m["client_ip_address"] = u.ClientIP
	}
	if u.ClientUserAgent != "" {
		m["client_user_agent"] = u.ClientUserAgent
	}
	return m
}

// buildPayload assembles the full Graph API request body for one event.
func buildPayload(e Event, eventTime int64, testEventCode string) map[string]any {
	custom := map[string]any{}
	if e.Custom.Value > 0 {
		custom["value"] = e.Custom.Value
	}
	if e.Custom.Currency != "" {
		custom["currency"] = e.Custom.Currency
	}
	if e.Custom.ContentName != "" {
		custom["content_name"] = e.Custom.ContentName
	}
	if e.Custom.OrderID != "" {
		custom["order_id"] = e.Custom.OrderID
	}

	event := map[string]any{
		"event_name":    e.Name,
		"event_time":    eventTime,
		"event_id":      e.EventID,
		"action_source": "website",
		"user_data":     buildUserData(e.User),
		"custom_data":   custom,
	}

	payload := map[string]any{"data": []any{event}}
	if testEventCode != "" {
		payload["test_event_code"] = testEventCode
	}
	return payload
}
