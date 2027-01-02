package store

import (
	"encoding/json"
	"testing"
)

func longDive(count int) []any {
	samples := make([]any, count)
	for index := range samples {
		samples[index] = map[string]any{
			"time_seconds":      float64(index * 10),
			"depth_m":           float64(index % 20),
			"temperature_c":     24.0,
			"tank_pressure_bar": map[string]any{"primary": 200.0 - float64(index)/10},
			"heart_rate":        90.0,
		}
	}
	return samples
}

func TestSamplePreviewIsSmallAndKeepsExtremes(t *testing.T) {
	samples := longDive(1000)
	// Extremes that fall between the evenly spaced points.
	samples[333].(map[string]any)["depth_m"] = 31.5
	samples[517].(map[string]any)["temperature_c"] = 19.0
	samples[2].(map[string]any)["tank_pressure_bar"] = map[string]any{"primary": 232.0}
	samples[998].(map[string]any)["tank_pressure_bar"] = map[string]any{"primary": 41.0}

	preview := samplePreview(samples, samplePreviewPoints)
	if len(preview) > samplePreviewPoints+5 {
		t.Fatalf("preview has %d samples", len(preview))
	}
	found := map[string]bool{}
	for index, entry := range preview {
		point := entry.(map[string]any)
		if _, ok := point["heart_rate"]; ok {
			t.Fatalf("preview kept a value lists do not read: %v", point)
		}
		if index > 0 && point["time_seconds"].(float64) <= preview[index-1].(map[string]any)["time_seconds"].(float64) {
			t.Fatalf("preview is not in time order")
		}
		found["depth"] = found["depth"] || point["depth_m"] == 31.5
		found["cold"] = found["cold"] || point["temperature_c"] == 19.0
		pressure := point["tank_pressure_bar"].(map[string]any)["primary"]
		found["high"] = found["high"] || pressure == 232.0
		found["low"] = found["low"] || pressure == 41.0
	}
	for _, key := range []string{"depth", "cold", "high", "low"} {
		if !found[key] {
			t.Fatalf("preview lost the %s extreme", key)
		}
	}
	if first := preview[0].(map[string]any)["time_seconds"]; first != 0.0 {
		t.Fatalf("preview does not start at the first sample: %v", first)
	}
	if last := preview[len(preview)-1].(map[string]any)["time_seconds"]; last != 9990.0 {
		t.Fatalf("preview does not end at the last sample: %v", last)
	}

	full, _ := json.Marshal(samples)
	small, _ := json.Marshal(preview)
	if len(small)*20 > len(full) {
		t.Fatalf("preview is %d bytes for %d bytes of samples", len(small), len(full))
	}
}

func TestSamplePreviewKeepsShortDivesWhole(t *testing.T) {
	samples := longDive(5)
	if preview := samplePreview(samples, samplePreviewPoints); len(preview) != 5 {
		t.Fatalf("preview of 5 samples has %d", len(preview))
	}
	if preview := samplePreview(nil, samplePreviewPoints); preview != nil {
		t.Fatalf("preview of no samples = %v", preview)
	}
}

func TestParseRestoreMode(t *testing.T) {
	for input, expected := range map[string]RestoreMode{"": RestoreMerge, "merge": RestoreMerge, "Replace": RestoreReplace, " preview ": RestorePreview} {
		if mode, ok := ParseRestoreMode(input); !ok || mode != expected {
			t.Fatalf("ParseRestoreMode(%q) = %q, %v", input, mode, ok)
		}
	}
	if _, ok := ParseRestoreMode("overwrite"); ok {
		t.Fatalf("unknown mode accepted")
	}
}
