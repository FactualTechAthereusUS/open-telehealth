package cases

import (
	"testing"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
)

func TestAutoReorderAllowed(t *testing.T) {
	tests := []struct {
		name   string
		plan   domain.Plan
		boxSeq int
		want   bool
	}{
		// Monthly: box 1 is the first fill; 2 and 3 ship in-quarter; 4 starts a new
		// quarter (needs a check-in); 5 and 6 are in the next quarter; 7 is a quarter start.
		{"monthly box2 in-quarter", domain.PlanMonthly, 2, true},
		{"monthly box3 in-quarter", domain.PlanMonthly, 3, true},
		{"monthly box4 quarter start", domain.PlanMonthly, 4, false},
		{"monthly box5 in-quarter", domain.PlanMonthly, 5, true},
		{"monthly box6 in-quarter", domain.PlanMonthly, 6, true},
		{"monthly box7 quarter start", domain.PlanMonthly, 7, false},
		// Every multi-month plan's next box is a new quarter -> check-in slice, never here.
		{"three_month box2", domain.PlanThreeMonth, 2, false},
		{"six_month box2", domain.PlanSixMonth, 2, false},
		{"twelve_month box2", domain.PlanTwelveMonth, 2, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := autoReorderAllowed(tc.plan, tc.boxSeq); got != tc.want {
				t.Errorf("autoReorderAllowed(%s, %d) = %v, want %v", tc.plan, tc.boxSeq, got, tc.want)
			}
		})
	}
}

func TestReorderDoseIndex(t *testing.T) {
	tests := []struct {
		name      string
		boxSeq    int
		ladderLen int
		want      int
	}{
		{"box2 -> rung 1", 2, 3, 1},
		{"box3 -> rung 2", 3, 3, 2},
		{"box past ladder clamps to top", 5, 3, 2},
		{"box1 -> rung 0", 1, 3, 0},
		{"defensive: zero box clamps to 0", 0, 3, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := reorderDoseIndex(tc.boxSeq, tc.ladderLen); got != tc.want {
				t.Errorf("reorderDoseIndex(%d, %d) = %d, want %d", tc.boxSeq, tc.ladderLen, got, tc.want)
			}
		})
	}
}
