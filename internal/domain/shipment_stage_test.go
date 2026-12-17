package domain

import (
	"testing"
	"time"
)

func TestShipmentStage(t *testing.T) {
	status := func(s string) *string { return &s }
	delivered := time.Now()

	cases := []struct {
		name        string
		status      *string
		deliveredAt *time.Time
		wantStep    int
		wantLabel   string
	}{
		// The four pre-pickup statuses LifeFile sends all read the same to a patient.
		{"scheduled", status("scheduled"), nil, 3, "Pharmacy"},
		{"ready for fulfillment", status("ready_for_fulfillment"), nil, 3, "Pharmacy"},
		{"fulfillment", status("fulfillment"), nil, 3, "Pharmacy"},
		{"final verification", status("final_verification"), nil, 3, "Pharmacy"},

		{"shipped", status("shipped"), nil, 4, "Shipped"},

		// Transmitted but the pharmacy hasn't pushed yet, and anything unrecognized,
		// stay at "Pharmacy" rather than claiming progress we can't observe.
		{"no status yet", nil, nil, 3, "Pharmacy"},
		{"unknown status", status("unknown"), nil, 3, "Pharmacy"},

		// Patient confirmed it arrived — the only source of a delivery signal.
		{"delivered", status("shipped"), &delivered, 4, "Delivered"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ShipmentStage(tc.status, tc.deliveredAt)
			if got.Step != tc.wantStep || got.Label != tc.wantLabel {
				t.Errorf("ShipmentStage() = {%d, %q}, want {%d, %q}",
					got.Step, got.Label, tc.wantStep, tc.wantLabel)
			}
		})
	}
}
