package store

import "testing"

func TestNullableNumbersAcceptPointers(t *testing.T) {
	duration, depth := 2100.4, 25.0
	if got := nullableInt64(&duration); got == nil || *got != 2100 {
		t.Fatalf("nullableInt64(*float64) = %v, expected 2100", got)
	}
	if got := nullableFloat64(&depth); got == nil || *got != 25 {
		t.Fatalf("nullableFloat64(*float64) = %v, expected 25", got)
	}
	var missing *float64
	if got := nullableInt64(missing); got != nil {
		t.Fatalf("nullableInt64(nil *float64) = %v, expected nil", *got)
	}
	if got := nullableFloat64(missing); got != nil {
		t.Fatalf("nullableFloat64(nil *float64) = %v, expected nil", *got)
	}
}

func TestRedactDatabaseURL(t *testing.T) {
	cases := map[string]string{
		"postgresql://dive:secret@localhost:5432/dive": "postgresql://dive:***@localhost:5432/dive",
		"postgresql://localhost:5432/dive":             "postgresql://localhost:5432/dive",
		"":                                             "",
	}
	for input, expected := range cases {
		if got := RedactDatabaseURL(input); got != expected {
			t.Fatalf("RedactDatabaseURL(%q) = %q, expected %q", input, got, expected)
		}
	}
}

func TestPublicDiveStripsEquipment(t *testing.T) {
	fields := map[string]any{
		"equipment_ids": []any{"top"},
		"logbook": map[string]any{
			"buddy":              "Kai",
			"equipment_ids":      []any{"reg-1"},
			"equipment_snapshot": []any{map[string]any{"serial": "SN-123"}},
		},
		"tanks": []any{map[string]any{"volume": 12.0}},
	}
	dive := publicDive(Dive{ID: 1, UserID: "user_a", DiveUID: "uid", Fields: fields})
	logbook := dive.Fields["logbook"].(map[string]any)
	if _, ok := logbook["equipment_ids"]; ok {
		t.Fatalf("equipment ids published")
	}
	if _, ok := logbook["equipment_snapshot"]; ok {
		t.Fatalf("equipment snapshot published")
	}
	if _, ok := dive.Fields["equipment_ids"]; ok {
		t.Fatalf("top-level equipment ids published")
	}
	if logbook["buddy"] != "Kai" || dive.Fields["tanks"] == nil {
		t.Fatalf("fields shown on the public page were removed: %+v", dive.Fields)
	}
	if dive.UserID != "" || dive.DiveUID != "" {
		t.Fatalf("identifiers published")
	}
	if _, ok := fields["logbook"].(map[string]any)["equipment_ids"]; !ok {
		t.Fatalf("publicDive mutated the source fields")
	}
}

func TestTruncateTextKeepsValidUTF8(t *testing.T) {
	if got := truncateText("aé", 2); got != "a" {
		t.Fatalf("truncateText split a rune: %q", got)
	}
	if got := truncateText("abc", 5); got != "abc" {
		t.Fatalf("truncateText changed short text: %q", got)
	}
}
