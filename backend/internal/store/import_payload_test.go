package store

import (
	"testing"

	"github.com/jlemmings/divevault/backend/internal/importers"
)

// Importers and the store share an untyped payload map. If an importer puts a
// value there that the store cannot read (such as a pointer), the dive is saved
// with NULL columns while the preview still looks right (issue #224). These
// tests run real importer output through the same extraction InsertDiveRecord
// uses.

func TestCSVImportPayloadFillsDiveColumns(t *testing.T) {
	payloads, _, err := importers.CSVPayloads("dive_uid,started_at,duration_seconds,max_depth_m,avg_depth_m,site\ntest-001,2026-01-01T10:00:00Z,2100,25,12.5,Test Reef\n")
	if err != nil {
		t.Fatalf("CSVPayloads returned error: %v", err)
	}
	metrics := diveMetricsFromPayload(payloads[0])
	assertInt64(t, "duration_seconds", metrics.DurationSeconds, 2100)
	assertFloat64(t, "max_depth_m", metrics.MaxDepthM, 25)
	assertFloat64(t, "avg_depth_m", metrics.AvgDepthM, 12.5)
}

func TestCSVImportPayloadFillsDurationFromMinutes(t *testing.T) {
	payloads, _, err := importers.CSVPayloads("date,time,duration_minutes,max_depth_m\n2026-01-01,09:05,45,21\n")
	if err != nil {
		t.Fatalf("CSVPayloads returned error: %v", err)
	}
	metrics := diveMetricsFromPayload(payloads[0])
	assertInt64(t, "duration_seconds", metrics.DurationSeconds, 2700)
	assertFloat64(t, "max_depth_m", metrics.MaxDepthM, 21)
	if metrics.AvgDepthM != nil {
		t.Fatalf("avg_depth_m = %v, expected nil when the CSV has no value", *metrics.AvgDepthM)
	}
}

func TestSubsurfaceImportPayloadFillsDiveColumns(t *testing.T) {
	xml := `<divelog><dive number="7" date="2026-01-02" time="10:30" duration="42 min"><divecomputer model="Perdix"><depth max="30 m" mean="12 m"/></divecomputer></dive></divelog>`
	payloads, _, err := importers.SubsurfacePayloads(xml)
	if err != nil {
		t.Fatalf("SubsurfacePayloads returned error: %v", err)
	}
	metrics := diveMetricsFromPayload(payloads[0])
	assertInt64(t, "duration_seconds", metrics.DurationSeconds, 2520)
	assertFloat64(t, "max_depth_m", metrics.MaxDepthM, 30)
	assertFloat64(t, "avg_depth_m", metrics.AvgDepthM, 12)
}

func assertInt64(t *testing.T, name string, got *int64, expected int64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, expected %d", name, expected)
	}
	if *got != expected {
		t.Fatalf("%s = %d, expected %d", name, *got, expected)
	}
}

func assertFloat64(t *testing.T, name string, got *float64, expected float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = nil, expected %v", name, expected)
	}
	if *got != expected {
		t.Fatalf("%s = %v, expected %v", name, *got, expected)
	}
}
