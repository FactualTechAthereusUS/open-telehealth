package meta

import "testing"

func TestNormalizeEmailAndPhone(t *testing.T) {
	if got := normalizeEmail("  Sarah@Example.com "); got != "sarah@example.com" {
		t.Errorf("normalizeEmail = %q", got)
	}
	if got := normalizePhone("+1 (555) 123-4567"); got != "15551234567" {
		t.Errorf("normalizePhone = %q", got)
	}
}

func TestHashSHA256Deterministic(t *testing.T) {
	got := hashSHA256("sarah@example.com")
	if len(got) != 64 {
		t.Fatalf("hash length = %d, want 64", len(got))
	}
	if hashSHA256("sarah@example.com") != got {
		t.Error("hash not deterministic")
	}
}

func TestBuildUserData_HashesPIIOmitsEmpty(t *testing.T) {
	m := buildUserData(UserData{
		Email:    "A@B.com",
		Phone:    "555-000-1111",
		Fbc:      "fb.1.123.abc",
		ClientIP: "1.2.3.4",
		// FirstName/LastName/City/... left empty → must be omitted
	})
	if _, ok := m["fn"]; ok {
		t.Error("empty first name should be omitted")
	}
	if m["fbc"] != "fb.1.123.abc" {
		t.Error("fbc should be sent plain")
	}
	em, ok := m["em"].(string)
	if !ok || em == "A@B.com" || len(em) != 64 {
		t.Errorf("email must be hashed, got %v", m["em"])
	}
	// Same email, different case/whitespace → same hash.
	if buildUserData(UserData{Email: "a@b.com"})["em"] != em {
		t.Error("email hash must be case/space-insensitive")
	}
}

func TestBuildPayload_Shape(t *testing.T) {
	p := buildPayload(Event{
		Name:    EventPurchase,
		EventID: "pi_123",
		User:    UserData{Email: "a@b.com", Fbc: "fb.1.1.x"},
		Custom:  CustomData{Value: 711.00, Currency: "usd", ContentName: "Your Company 3-Month Plan", OrderID: "pi_123"},
	}, 1700000000, "TEST123")

	if p["test_event_code"] != "TEST123" {
		t.Error("test_event_code missing")
	}
	data, ok := p["data"].([]any)
	if !ok || len(data) != 1 {
		t.Fatalf("data must be a 1-element slice, got %v", p["data"])
	}
	ev := data[0].(map[string]any)
	if ev["event_name"] != "Purchase" || ev["event_id"] != "pi_123" || ev["action_source"] != "website" {
		t.Errorf("event header wrong: %v", ev)
	}
	if ev["event_time"].(int64) != 1700000000 {
		t.Errorf("event_time wrong: %v", ev["event_time"])
	}
	custom := ev["custom_data"].(map[string]any)
	if custom["value"] != 711.00 || custom["content_name"] != "Your Company 3-Month Plan" {
		t.Errorf("custom_data wrong: %v", custom)
	}
	// No test code → key omitted.
	if _, ok := buildPayload(Event{Name: EventPurchase, EventID: "x"}, 1, "")["test_event_code"]; ok {
		t.Error("empty test code should be omitted")
	}
}
