package intake

import (
	"context"
	"testing"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/attribution"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/meta"
	"github.com/google/uuid"
)

// fakeTracker records what would have been sent to Meta.
type fakeTracker struct {
	events []meta.Event
	err    error
}

func (f *fakeTracker) Track(_ context.Context, e meta.Event) error {
	f.events = append(f.events, e)
	return f.err
}

func strp(s string) *string { return &s }

func testIdentity() identity {
	return identity{
		FirstName:   "Ada",
		LastName:    "Lovelace",
		Email:       "ada@example.com",
		Phone:       strp("+1 (415) 555-0142"),
		DateOfBirth: time.Date(1990, 3, 1, 0, 0, 0, 0, time.UTC),
		SexAtBirth:  "f",
		State:       "CA",
	}
}

func TestResolveFbc(t *testing.T) {
	landing := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)

	t.Run("prefers the browser cookie", func(t *testing.T) {
		got := resolveFbc(
			MetaSignals{Fbc: strp("fb.1.111.COOKIE")},
			&attribution.UserAttributionInput{Fbclid: strp("CLICKID"), LandingAt: landing},
		)
		if got != "fb.1.111.COOKIE" {
			t.Fatalf("want the cookie value, got %q", got)
		}
	})

	t.Run("synthesizes from first-touch fbclid", func(t *testing.T) {
		got := resolveFbc(
			MetaSignals{},
			&attribution.UserAttributionInput{Fbclid: strp("CLICKID"), LandingAt: landing},
		)
		want := "fb.1.1785585600000.CLICKID"
		if got != want {
			t.Fatalf("want %q, got %q", want, got)
		}
	})

	t.Run("empty when no Meta click was ever seen", func(t *testing.T) {
		if got := resolveFbc(MetaSignals{}, nil); got != "" {
			t.Fatalf("want empty, got %q", got)
		}
		if got := resolveFbc(MetaSignals{}, &attribution.UserAttributionInput{}); got != "" {
			t.Fatalf("want empty for a nil fbclid, got %q", got)
		}
	})
}

// Organic traffic must NOT produce a Lead. Meta-only, so all three funnel events
// share one denominator and the Lead -> InitiateCheckout step stays readable.
func TestRecordIntakeForMeta_SkipsOrganic(t *testing.T) {
	for name, sig := range map[string]MetaSignals{
		"no signals at all": {},
		"empty fbc":         {Fbc: strp("")},
		"fbp but no fbc":    {Fbp: strp("fb.1.222.333")},
	} {
		t.Run(name, func(t *testing.T) {
			tr := &fakeTracker{}
			s := &service{meta: tr}
			s.recordIntakeForMeta(context.Background(), uuid.New(), uuid.New(), testIdentity(), sig, nil)
			if len(tr.events) != 0 {
				t.Fatalf("organic intake must send nothing, got %d event(s)", len(tr.events))
			}
		})
	}
}

// A Meta click with no _fbc cookie still counts — the fbclid rescue covers it.
func TestRecordIntakeForMeta_FiresOnSynthesizedFbc(t *testing.T) {
	tr := &fakeTracker{}
	s := &service{meta: tr}
	caseID := uuid.New()

	s.recordIntakeForMeta(context.Background(), caseID, uuid.New(), testIdentity(), MetaSignals{}, &attribution.UserAttributionInput{
		Fbclid:    strp("CLICKID"),
		LandingAt: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
	})

	if len(tr.events) != 1 {
		t.Fatalf("want 1 event, got %d", len(tr.events))
	}
	e := tr.events[0]
	if e.Name != meta.EventLead {
		t.Errorf("want %q, got %q", meta.EventLead, e.Name)
	}
	if e.EventID != caseID.String() {
		t.Errorf("event_id must be the case id, got %q", e.EventID)
	}
	if e.User.Fbc != "fb.1.1785585600000.CLICKID" {
		t.Errorf("fbc must be synthesized from the fbclid, got %q", e.User.Fbc)
	}
}

func TestRecordIntakeForMeta_CarriesIdentityAndSignals(t *testing.T) {
	tr := &fakeTracker{}
	s := &service{meta: tr}

	s.recordIntakeForMeta(context.Background(), uuid.New(), uuid.New(), testIdentity(), MetaSignals{
		Fbc:             strp("fb.1.111.ABC"),
		Fbp:             strp("fb.1.222.333"),
		ClientIP:        "203.0.113.7",
		ClientUserAgent: "Mozilla/5.0",
	}, nil)

	u := tr.events[0].User
	for name, got := range map[string]string{
		"email": u.Email, "first": u.FirstName, "last": u.LastName,
		"state": u.State, "phone": u.Phone, "fbc": u.Fbc, "fbp": u.Fbp,
		"ip": u.ClientIP, "ua": u.ClientUserAgent, "external_id": u.ExternalID,
	} {
		if got == "" {
			t.Errorf("%s must be populated", name)
		}
	}
}

// The compliance line: nothing clinical may ever reach Meta.
func TestRecordIntakeForMeta_CarriesNoClinicalData(t *testing.T) {
	tr := &fakeTracker{}
	s := &service{meta: tr}

	s.recordIntakeForMeta(context.Background(), uuid.New(), uuid.New(), testIdentity(), MetaSignals{Fbc: strp("fb.1.111.ABC")}, nil)

	c := tr.events[0].Custom
	if c.ContentName != "Intake" {
		t.Errorf("content_name must be the generic literal \"Intake\", got %q", c.ContentName)
	}
	if c.Value != 0 {
		t.Errorf("Lead must carry no value (it would poison value optimization), got %v", c.Value)
	}
	if c.OrderID != "" {
		t.Errorf("Lead has no order, got %q", c.OrderID)
	}
}

// A Meta outage must never break a signup.
func TestRecordIntakeForMeta_SwallowsTrackerErrors(t *testing.T) {
	s := &service{meta: &fakeTracker{err: context.DeadlineExceeded}}
	s.recordIntakeForMeta(context.Background(), uuid.New(), uuid.New(), testIdentity(), MetaSignals{Fbc: strp("fb.1.111.ABC")}, nil)
}
