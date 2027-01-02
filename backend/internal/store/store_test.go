package store

import (
	"encoding/json"
	"strings"
	"testing"
)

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

func TestPublicDiveFieldsCopyOnlyPublicEntries(t *testing.T) {
	fields := map[string]any{
		"equipment_ids":  []any{"top"},
		"internal_token": "top-secret",
		"manual_entry":   true,
		"dive_mode_code": 2.0,
		"logbook": map[string]any{
			"status":             "complete",
			"site":               "Reef",
			"buddy":              "Kai",
			"notes":              "Shared note",
			"equipment_ids":      []any{"reg-1"},
			"equipment_snapshot": []any{map[string]any{"serial": "SN-123"}},
			"private_reminder":   "call insurer",
		},
		"tanks":    []any{map[string]any{"volume": 12.0, "beginpressure_bar": 200.0, "serial": "TANK-SN"}},
		"gasmixes": []any{map[string]any{"oxygen_fraction": 0.32, "owner_note": "x"}},
		"location": map[string]any{"name": "Blue Hole", "lat": 27.5, "lon": 34.5, "owner_id": "user_a"},
	}
	public := publicDiveFields(fields)
	body, err := json.Marshal(PublicDive{ID: 1, Fields: public})
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, private := range []string{"equipment", "SN-123", "TANK-SN", "top-secret", "internal_token", "call insurer", "owner_note", "owner_id", "user_a"} {
		if strings.Contains(text, private) {
			t.Fatalf("public dive contains %q: %s", private, text)
		}
	}
	if public.Logbook.Buddy != "Kai" || public.Logbook.Notes != "Shared note" || public.Logbook.Status != "complete" {
		t.Fatalf("logbook entries shown on the public page are missing: %+v", public.Logbook)
	}
	if len(public.Tanks) != 1 || *public.Tanks[0].Volume != 12 || *public.GasMixes[0].OxygenFraction != 0.32 {
		t.Fatalf("tank and gas are missing: %s", text)
	}
	if public.Location == nil || public.Location.Name != "Blue Hole" || *public.Location.Lat != 27.5 {
		t.Fatalf("location = %+v", public.Location)
	}
	if !public.ManualEntry || public.DiveModeCode == nil || *public.DiveModeCode != 2 {
		t.Fatalf("manual entry or dive mode missing: %s", text)
	}
}

func TestPublicLocationReadsImporterKeys(t *testing.T) {
	if got := publicLocation(map[string]any{"location": "Dahab"}); got == nil || got.Name != "Dahab" || got.Lat != nil {
		t.Fatalf("named location = %+v", got)
	}
	got := publicLocation(map[string]any{"gps": map[string]any{"latitude": "28.5", "longitude": 34.5}})
	if got == nil || *got.Lat != 28.5 || *got.Lon != 34.5 {
		t.Fatalf("gps location = %+v", got)
	}
	if got := publicLocation(map[string]any{"gps": map[string]any{"lat": 120.0, "lon": 34.5}}); got != nil {
		t.Fatalf("out-of-range position published: %+v", got)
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
