package pharmacygateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// LifeFileConfig holds the LifeFile connection details. Load from env / secrets
// manager — never hardcode (these are production credentials).
type LifeFileConfig struct {
	BaseURL      string
	APIUsername  string
	APIPassword  string
	VendorID     string
	LocationID   string
	APINetworkID string
	PracticeID   int
	PayorType    string // "doc" | "pat". "doc": Your Company pays LifeFile wholesale and bills the patient itself (our cash-pay model). Confirmed.
	// TestMode overwrites the outbound patient name + DOB with LifeFile's flagged
	// test patient so a live send is never compounded/shipped. TEMPORARY — see config.
	TestMode bool
}

// LifeFile's pre-flagged test patient. Chad flags Test / Test so the team does
// NOT compound or ship it (no sandbox exists). TestMode masks the outbound identity
// with these; the stored prescription keeps the real patient.
const (
	testPatientFirstName = "Test"
	testPatientLastName  = "Test"
	testPatientDOB       = "1985-04-15" // yyyy-mm-dd
)

// LifeFileGateway implements PharmacyGateway over the LifeFile API.
type LifeFileGateway struct {
	cfg    LifeFileConfig
	client *http.Client
}

// NewLifeFileGateway builds the gateway. A nil-safe default HTTP client is used.
func NewLifeFileGateway(cfg LifeFileConfig) *LifeFileGateway {
	return &LifeFileGateway{cfg: cfg, client: &http.Client{Timeout: 30 * time.Second}}
}

func (g *LifeFileGateway) Code() string { return "lifefile" }

// --- LifeFile wire format (POST /order body) --------------------------------

type lfMessage struct {
	ID       int    `json:"id"`
	SentTime string `json:"sentTime,omitempty"`
}

type lfGeneral struct {
	ReferenceID string `json:"referenceId,omitempty"`
	Memo        string `json:"memo,omitempty"`
	StatusID    string `json:"statusId,omitempty"`
}

type lfPrescriber struct {
	NPI          string `json:"npi"`
	FirstName    string `json:"firstName,omitempty"`
	LastName     string `json:"lastName"`
	LicenseState string `json:"licenseState,omitempty"`
}

type lfPractice struct {
	ID int `json:"id,omitempty"`
}

type lfPatient struct {
	LastName    string `json:"lastName"`
	FirstName   string `json:"firstName"`
	Gender      string `json:"gender"`
	DateOfBirth string `json:"dateOfBirth"`
	Address1    string `json:"address1,omitempty"`
	Address2    string `json:"address2,omitempty"`
	City        string `json:"city,omitempty"`
	State       string `json:"state,omitempty"`
	Zip         string `json:"zip,omitempty"`
	PhoneMobile string `json:"phoneMobile,omitempty"`
	Email       string `json:"email,omitempty"`
}

type lfShipping struct {
	RecipientType      string `json:"recipientType,omitempty"`
	RecipientFirstName string `json:"recipientFirstName,omitempty"`
	RecipientLastName  string `json:"recipientLastName,omitempty"`
	AddressLine1       string `json:"addressLine1,omitempty"`
	AddressLine2       string `json:"addressLine2,omitempty"`
	City               string `json:"city,omitempty"`
	State              string `json:"state,omitempty"`
	ZipCode            string `json:"zipCode,omitempty"`
	Service            int    `json:"service,omitempty"`
}

type lfBilling struct {
	PayorType string `json:"payorType,omitempty"`
}

type lfRx struct {
	RxType                      string `json:"rxType"`
	DrugName                    string `json:"drugName"`
	DrugStrength                string `json:"drugStrength,omitempty"`
	DrugForm                    string `json:"drugForm,omitempty"`
	LFProductID                 int    `json:"lfProductID,omitempty"`
	Quantity                    string `json:"quantity,omitempty"`
	QuantityUnits               string `json:"quantityUnits,omitempty"`
	Directions                  string `json:"directions,omitempty"`
	Refills                     int    `json:"refills"`
	DateWritten                 string `json:"dateWritten,omitempty"`
	DaysSupply                  int    `json:"daysSupply,omitempty"`
	ScheduleCode                string `json:"scheduleCode,omitempty"`
	UUID                        string `json:"uuid,omitempty"`
	ClinicalDifferenceStatement string `json:"clinicalDifferenceStatement,omitempty"`
}

type lfOrder struct {
	General    lfGeneral    `json:"general"`
	Prescriber lfPrescriber `json:"prescriber"`
	Practice   lfPractice   `json:"practice"`
	Patient    lfPatient    `json:"patient"`
	Shipping   lfShipping   `json:"shipping"`
	Billing    lfBilling    `json:"billing,omitempty"`
	Rxs        []lfRx       `json:"rxs"`
}

type lfOrderRequest struct {
	Message lfMessage `json:"message"`
	Order   lfOrder   `json:"order"`
}

// buildPayload maps our pharmacy-agnostic Order to the LifeFile request body.
// Pure function — no network — so it is fully unit-testable (dry run).
func (g *LifeFileGateway) buildPayload(o Order) lfOrderRequest {
	// In test mode, mask the outbound patient identity (name + DOB) with the
	// pre-flagged test patient so the order is recognised and NOT shipped. The
	// shipping recipient name is masked too so the whole order reads consistently.
	patientFirst, patientLast, patientDOB := o.Patient.FirstName, o.Patient.LastName, o.Patient.DateOfBirth
	if g.cfg.TestMode {
		patientFirst, patientLast, patientDOB = testPatientFirstName, testPatientLastName, testPatientDOB
	}

	rxs := make([]lfRx, 0, len(o.Lines))
	for _, l := range o.Lines {
		rxType := l.RxType
		if rxType == "" {
			rxType = "new" // LifeFile does not honor refills
		}
		rxs = append(rxs, lfRx{
			RxType:                      rxType,
			DrugName:                    l.DrugName,
			DrugStrength:                l.DrugStrength,
			DrugForm:                    l.DrugForm,
			LFProductID:                 l.LFProductID,
			Quantity:                    l.Quantity,
			QuantityUnits:               l.QuantityUnits,
			Directions:                  l.Directions,
			Refills:                     l.Refills,
			DateWritten:                 l.DateWritten,
			DaysSupply:                  l.DaysSupply,
			ScheduleCode:                l.ScheduleCode,
			UUID:                        l.UUID,
			ClinicalDifferenceStatement: l.ClinicalDifferenceStatement,
		})
	}

	return lfOrderRequest{
		Message: lfMessage{ID: o.MessageID},
		Order: lfOrder{
			General: lfGeneral{ReferenceID: o.ReferenceID},
			Prescriber: lfPrescriber{
				NPI:          o.Prescriber.NPI,
				FirstName:    o.Prescriber.FirstName,
				LastName:     o.Prescriber.LastName,
				LicenseState: o.Prescriber.LicenseState,
			},
			Practice: lfPractice{ID: g.cfg.PracticeID},
			Patient: lfPatient{
				LastName:    patientLast,
				FirstName:   patientFirst,
				Gender:      o.Patient.Gender,
				DateOfBirth: patientDOB,
				Address1:    o.Patient.AddressLine1,
				Address2:    o.Patient.AddressLine2,
				City:        o.Patient.City,
				State:       o.Patient.State,
				Zip:         o.Patient.Zip,
				PhoneMobile: o.Patient.PhoneMobile,
				Email:       o.Patient.Email,
			},
			Shipping: lfShipping{
				RecipientType:      "patient",
				RecipientFirstName: patientFirst,
				RecipientLastName:  patientLast,
				AddressLine1:       o.Shipping.AddressLine1,
				AddressLine2:       o.Shipping.AddressLine2,
				City:               o.Shipping.City,
				State:              o.Shipping.State,
				ZipCode:            o.Shipping.Zip,
				Service:            o.Shipping.ServiceCode,
			},
			Billing: lfBilling{PayorType: g.cfg.PayorType},
			Rxs:     rxs,
		},
	}
}

// SubmitOrder builds the LifeFile payload and POSTs it. NOTE: this hits the live
// LifeFile API (no sandbox) — only call it against a real/test-coordinated order.
func (g *LifeFileGateway) SubmitOrder(ctx context.Context, o Order) (*OrderResult, error) {
	body, err := json.Marshal(g.buildPayload(o))
	if err != nil {
		return nil, fmt.Errorf("marshal order: %w", err)
	}

	DebugBlock("YOUR COMPANY  →  LIFEFILE   ORDER   ref="+o.ReferenceID, body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.BaseURL+"/order", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(g.cfg.APIUsername, g.cfg.APIPassword)
	req.Header.Set("X-Vendor-ID", g.cfg.VendorID)
	req.Header.Set("X-Location-ID", g.cfg.LocationID)
	req.Header.Set("X-API-Network-ID", g.cfg.APINetworkID)

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lifefile request: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	DebugBlock(fmt.Sprintf("LIFEFILE  →  YOUR COMPANY   RESPONSE   ref=%s  http=%d", o.ReferenceID, resp.StatusCode), raw)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("lifefile status %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Type    string          `json:"type"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse lifefile response: %w", err)
	}
	if parsed.Type == "error" {
		return nil, fmt.Errorf("lifefile error: %s", parsed.Message)
	}

	var data struct {
		OrderID json.Number `json:"orderId"`
	}
	_ = json.Unmarshal(parsed.Data, &data)

	return &OrderResult{ExternalOrderID: data.OrderID.String(), Raw: raw}, nil
}

// debugBlock writes a bordered, pretty-indented JSON block straight to stdout —
// which, under LOG_FILE, is the app log — so the payload stays human-readable
// (vertical) even under the production JSON log handler that would otherwise
// escape its newlines. One atomic write so it can't interleave with other lines.
// TEMPORARY launch-debug aid — logs PHI; remove before real patients.
func DebugBlock(title string, jsonBody []byte) {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, jsonBody, "", "  "); err != nil {
		pretty.Reset()
		pretty.Write(jsonBody)
	}
	fmt.Fprintf(os.Stdout, "\n════════════════ %s ════════════════\n%s\n═══════════════════════════════════════════════════════════════\n\n", title, pretty.String())
}

// CheckStatus is a stub for now — LifeFile is webhook-first (Data Push). Kept on
// the interface because other pharmacies (or a fallback path) will need polling.
func (g *LifeFileGateway) CheckStatus(ctx context.Context, externalOrderID string) (*OrderStatus, error) {
	return nil, ErrNotImplemented
}

// lfDataPush is one object in LifeFile's LifeFile Data Push array.
type lfDataPush struct {
	FillID           string `json:"fillId"`
	RxNumber         string `json:"rxNumber"`
	OrderID          string `json:"orderId"`
	ReferenceID      string `json:"referenceId"`
	RxStatus         string `json:"rxStatus"`
	RxStatusDateTime string `json:"rxStatusDateTime"`
	TrackingNumber   string `json:"trackingNumber"`
	// DeliveryService is the human-readable shipping service ("UPS next day air."),
	// the only carrier name LifeFile gives us. shipCarrier is their shipping
	// platform ("EASYPOST"), not the carrier, so it is deliberately not read.
	DeliveryService string `json:"deliveryService"`
}

// lfStatusMap normalizes LifeFile's rxStatus strings to our lifecycle codes.
var lfStatusMap = map[string]OrderStatusCode{
	"Rx Scheduled":          StatusScheduled,
	"Ready for Fulfillment": StatusReadyForFulfillment,
	"Fulfillment":           StatusFulfillment,
	"Final Verification":    StatusFinalVerification,
	"Rx Shipping Pickup":    StatusShipped,
}

// ParseWebhook decodes a LifeFile Data Push (a JSON array) into normalized
// updates. Auth is enforced by the HTTP handler, not here.
func (g *LifeFileGateway) ParseWebhook(headers map[string]string, body []byte) ([]StatusUpdate, error) {
	var pushes []lfDataPush
	if err := json.Unmarshal(body, &pushes); err != nil {
		return nil, fmt.Errorf("parse data push: %w", err)
	}

	updates := make([]StatusUpdate, 0, len(pushes))
	for _, p := range pushes {
		status, ok := lfStatusMap[p.RxStatus]
		if !ok {
			status = StatusUnknown
		}
		raw, _ := json.Marshal(p)
		updates = append(updates, StatusUpdate{
			ReferenceID:     p.ReferenceID,
			ExternalOrderID: p.OrderID,
			FillID:          p.FillID,
			RxNumber:        p.RxNumber,
			Status:          status,
			RawStatus:       p.RxStatus,
			TrackingNumber:  p.TrackingNumber,
			DeliveryService: p.DeliveryService,
			StatusAt:        p.RxStatusDateTime,
			Raw:             raw,
		})
	}
	return updates, nil
}
