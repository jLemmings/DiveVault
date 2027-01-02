package importers

import (
	"strings"
	"testing"
)

func firstCSVRow(t *testing.T, csvText string) (map[string]any, []map[string]any) {
	t.Helper()
	preview, err := CSVPreview(csvText)
	if err != nil {
		t.Fatalf("CSVPreview returned error: %v", err)
	}
	if len(preview.Rows) == 0 {
		t.Fatalf("CSVPreview returned no rows")
	}
	return preview.Rows[0], preview.Payloads
}

func TestCSVPreviewStripsUTF8BOM(t *testing.T) {
	row, payloads := firstCSVRow(t, "\ufeffstarted_at,duration_seconds,max_depth_m\n2026-01-01T10:00:00Z,2100,25\n")
	if valid, _ := row["valid"].(bool); !valid || len(payloads) != 1 {
		t.Fatalf("row = %#v, expected a valid row (BOM must not become part of the header)", row)
	}
}

func TestCSVPreviewAcceptsShortRows(t *testing.T) {
	// The trailing empty "site" cell was dropped by the exporting tool.
	row, payloads := firstCSVRow(t, "started_at,duration_seconds,max_depth_m,site\n2026-01-01T10:00:00Z,2100,25\n")
	if valid, _ := row["valid"].(bool); !valid || len(payloads) != 1 {
		t.Fatalf("row = %#v, expected a valid row", row)
	}
}

func TestCSVPreviewAcceptsBareQuotesInNotes(t *testing.T) {
	row, payloads := firstCSVRow(t, "started_at,duration_seconds,max_depth_m,notes\n2026-01-01T10:00:00Z,2100,25,5\" wetsuit\n")
	if valid, _ := row["valid"].(bool); !valid || len(payloads) != 1 {
		t.Fatalf("row = %#v, expected a valid row", row)
	}
	logbook := payloads[0]["fields"].(map[string]any)["logbook"].(map[string]any)
	if logbook["notes"] != `5" wetsuit` {
		t.Fatalf("notes = %q", logbook["notes"])
	}
}

func TestCSVPreviewRejectsNaNAndInfinity(t *testing.T) {
	for _, value := range []string{"NaN", "Inf", "-Inf", "+Inf"} {
		row, payloads := firstCSVRow(t, "started_at,duration_seconds,max_depth_m\n2026-01-01T10:00:00Z,2100,"+value+"\n")
		if valid, _ := row["valid"].(bool); valid || len(payloads) != 0 {
			t.Errorf("max_depth_m=%s: row = %#v, expected an invalid row", value, row)
		}
	}
	if ParseFloat("NaN") != nil || ParseFloat("Inf") != nil {
		t.Fatalf("ParseFloat must reject NaN and Inf")
	}
}

func TestCSVPreviewNormalizesStartedAt(t *testing.T) {
	cases := []struct {
		header   string
		values   string
		expected string
	}{
		{"date,time", "2026-05-03,9:30", "2026-05-03T09:30:00"},
		{"date,time", "2026-05-03,09:05", "2026-05-03T09:05:00"},
		{"date,time", "2026-05-03,09:05:07", "2026-05-03T09:05:07"},
		{"started_at", "2026-05-03 10:15", "2026-05-03T10:15:00"},
		{"started_at", "2026-05-03T10:15", "2026-05-03T10:15:00"},
		{"started_at", "2026-05-03T10:15:00Z", "2026-05-03T10:15:00Z"},
		{"started_at", "2026-05-03T10:15:00+02:00", "2026-05-03T10:15:00+02:00"},
	}
	for _, tc := range cases {
		row, payloads := firstCSVRow(t, tc.header+",duration_minutes,max_depth_m\n"+tc.values+",45,18\n")
		if valid, _ := row["valid"].(bool); !valid {
			t.Errorf("%s=%s: row = %#v, expected valid", tc.header, tc.values, row)
			continue
		}
		if got := payloads[0]["started_at"]; got != tc.expected {
			t.Errorf("%s=%s: started_at = %v, expected %s", tc.header, tc.values, got, tc.expected)
		}
	}
}

func TestCSVPreviewRejectsUnparseableStartedAt(t *testing.T) {
	for _, value := range []string{"05/01/2026 10:00", "tomorrow", "2026-13-01T10:00:00"} {
		row, _ := firstCSVRow(t, "started_at,duration_minutes,max_depth_m\n"+value+",45,18\n")
		if valid, _ := row["valid"].(bool); valid {
			t.Errorf("started_at=%q: expected an invalid row", value)
			continue
		}
		errors, _ := row["errors"].([]string)
		if len(errors) == 0 || !strings.Contains(errors[0], "started_at") {
			t.Errorf("started_at=%q: errors = %v, expected a started_at error", value, errors)
		}
	}
}

// Subsurface attribute lookups take names in priority order; a site written
// with name before uuid must still be found by its uuid.
func TestSubsurfaceFindsSiteByUUIDRegardlessOfAttributeOrder(t *testing.T) {
	xml := `<divelog><divesites><site name="Blue Hole" uuid="abc" gps="47.1 8.2"/></divesites><dive number="1" date="2026-01-02" time="10:30" duration="42 min" divesiteid="abc"><divecomputer><depth max="30 m"/></divecomputer></dive></divelog>`
	preview, err := SubsurfacePreview(xml)
	if err != nil {
		t.Fatalf("SubsurfacePreview returned error: %v", err)
	}
	if got := preview.Rows[0]["site"]; got != "Blue Hole" {
		t.Fatalf("site = %v, expected Blue Hole", got)
	}
}
