package domain

import "testing"

func TestPharmacyPolicy_BoxesForPlan(t *testing.T) {
	// LifeFile: 90-day sealed BUD → 3-month boxes.
	lifeFile := PharmacyPolicy{SealedBUDDays: 90}

	cases := []struct {
		name       string
		policy     PharmacyPolicy
		planMonths int
		want       int
	}{
		{"lifefile 3-month = 1 box", lifeFile, 3, 1},
		{"lifefile 6-month = 2 boxes", lifeFile, 6, 2},
		{"lifefile 12-month = 4 boxes", lifeFile, 12, 4},
		{"lifefile 1-month = 1 box", lifeFile, 1, 1},
		{"non-multiple rounds up", lifeFile, 4, 2},   // 4 months over 3-month boxes → 2
		{"zero plan = 0", lifeFile, 0, 0},
		{"negative plan = 0", lifeFile, -1, 0},
		{"short BUD floors to 1-month boxes", PharmacyPolicy{SealedBUDDays: 20}, 3, 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.policy.BoxesForPlan(tc.planMonths); got != tc.want {
				t.Errorf("BoxesForPlan(%d) with BUD %d = %d, want %d",
					tc.planMonths, tc.policy.SealedBUDDays, got, tc.want)
			}
		})
	}
}
