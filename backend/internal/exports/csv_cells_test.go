package exports

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/jlemmings/divevault/backend/internal/store"
)

func exportRows(t *testing.T, dives []store.Dive) []map[string]string {
	t.Helper()
	body, err := DivesCSV(dives)
	if err != nil {
		t.Fatalf("DivesCSV returned error: %v", err)
	}
	records, err := csv.NewReader(strings.NewReader(string(body))).ReadAll()
	if err != nil {
		t.Fatalf("parse export: %v", err)
	}
	rows := []map[string]string{}
	for _, record := range records[1:] {
		row := map[string]string{}
		for index, header := range records[0] {
			row[header] = record[index]
		}
		rows = append(rows, row)
	}
	return rows
}

func TestDivesCSVLeavesMissingSampleValuesEmpty(t *testing.T) {
	rows := exportRows(t, []store.Dive{
		{ID: 1, DiveUID: "no-samples"},
		{ID: 2, DiveUID: "partial", Samples: []any{map[string]any{"time_seconds": 60.0, "depth_m": 10.0}}},
	})
	for _, key := range []string{"sample_time_seconds", "sample_depth_m", "sample_temperature_c", "sample_tank_pressure_bar", "sample_payload_json"} {
		if got := rows[0][key]; got != "" {
			t.Errorf("dive without samples: %s = %q, expected empty", key, got)
		}
	}
	if rows[1]["sample_depth_m"] != "10" || rows[1]["sample_temperature_c"] != "" {
		t.Errorf("partial sample: depth=%q temperature=%q", rows[1]["sample_depth_m"], rows[1]["sample_temperature_c"])
	}
	for _, row := range rows {
		for key, value := range row {
			if strings.Contains(value, "<nil>") {
				t.Errorf("%s = %q contains <nil>", key, value)
			}
		}
	}
}

func TestDivesCSVWritesPerTankPressureAsJSON(t *testing.T) {
	rows := exportRows(t, []store.Dive{
		{ID: 1, Samples: []any{map[string]any{"time_seconds": 60.0, "tank_pressure_bar": map[string]any{"primary": 200.0}}}},
	})
	if got := rows[0]["sample_tank_pressure_bar"]; got != `{"primary":200}` {
		t.Fatalf("sample_tank_pressure_bar = %q, expected JSON", got)
	}
}

func TestDivesCSVEscapesFormulaText(t *testing.T) {
	rows := exportRows(t, []store.Dive{{
		ID:      1,
		Fields:  map[string]any{"logbook": map[string]any{"site": "=HYPERLINK(\"http://evil\")", "notes": "+1 shark", "buddy": "@sam", "guide": "-guide"}},
		Samples: []any{map[string]any{"temperature_c": -1.5}},
	}})
	expected := map[string]string{"site": `'=HYPERLINK("http://evil")`, "notes": "'+1 shark", "buddy": "'@sam", "guide": "'-guide"}
	for key, want := range expected {
		if got := rows[0][key]; got != want {
			t.Errorf("%s = %q, expected %q", key, got, want)
		}
	}
	// Numbers are written as numbers, so a negative temperature is not escaped.
	if got := rows[0]["sample_temperature_c"]; got != "-1.5" {
		t.Errorf("sample_temperature_c = %q, expected -1.5", got)
	}
}
