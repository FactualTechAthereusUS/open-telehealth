package webhooks

import (
	"encoding/json"
	"testing"
)

// The webhook must resolve the subscription id from both invoice shapes: pre-Basil
// (top-level `subscription`) and 2025-03-31.basil+ (parent.subscription_details).
func TestInvoicePaid_SubscriptionID(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "basil shape (parent.subscription_details)",
			raw:  `{"object":"invoice","parent":{"type":"subscription_details","subscription_details":{"subscription":"sub_basil"}},"period_end":1700000000}`,
			want: "sub_basil",
		},
		{
			name: "pre-basil shape (top-level subscription)",
			raw:  `{"object":"invoice","subscription":"sub_old","period_end":1700000000}`,
			want: "sub_old",
		},
		{
			name: "basil wins when both present",
			raw:  `{"object":"invoice","subscription":"sub_old","parent":{"subscription_details":{"subscription":"sub_basil"}}}`,
			want: "sub_basil",
		},
		{
			name: "one-off invoice (no subscription)",
			raw:  `{"object":"invoice","parent":{"type":"quote_details"}}`,
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var inv invoicePaid
			if err := json.Unmarshal([]byte(tc.raw), &inv); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got := inv.subscriptionID(); got != tc.want {
				t.Errorf("subscriptionID() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInvoicePaid_PeriodEnd(t *testing.T) {
	var inv invoicePaid
	if err := json.Unmarshal([]byte(`{"period_end":1700000000}`), &inv); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if inv.PeriodEnd != 1700000000 {
		t.Errorf("PeriodEnd = %d, want 1700000000", inv.PeriodEnd)
	}
}

func TestInvoicePaid_ServicePeriodEnd(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int64
	}{
		{
			// First invoice: invoice-level period is the billing run (short), the
			// subscription line carries the real cycle end; the addon line is zero-length.
			name: "line period wins over invoice period",
			raw:  `{"period_end":1700000000,"lines":{"data":[{"period":{"end":1715000000}},{"period":{"end":1700000000}}]}}`,
			want: 1715000000,
		},
		{
			name: "no lines falls back to invoice period_end",
			raw:  `{"period_end":1700000000}`,
			want: 1700000000,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var inv invoicePaid
			if err := json.Unmarshal([]byte(tt.raw), &inv); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got := inv.servicePeriodEnd(); got != tt.want {
				t.Errorf("servicePeriodEnd() = %d, want %d", got, tt.want)
			}
		})
	}
}
