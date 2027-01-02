package store

import (
	"math"
	"sort"
)

// samplePreviewPoints is about how many samples a dive list sends per dive:
// enough for the small profiles drawn in lists, a fraction of a full dive.
const samplePreviewPoints = 32

// samplePreviewKeys are the sample values lists read.
var samplePreviewKeys = []string{"time_seconds", "time_unit", "depth_m", "temperature_c", "tank_pressure_bar"}

// samplePreview picks up to maxPoints evenly spaced samples, plus the samples
// that hold the extremes the app reads from a list (deepest point, highest
// and lowest tank pressure, first and coldest temperature), so figures such as
// pressure used and water temperature match the full samples.
func samplePreview(samples []any, maxPoints int) []any {
	if len(samples) == 0 {
		return nil
	}
	picked := map[int]bool{}
	if len(samples) <= maxPoints {
		for index := range samples {
			picked[index] = true
		}
	} else {
		last := len(samples) - 1
		for point := 0; point < maxPoints; point++ {
			picked[int(math.Round(float64(point*last)/float64(maxPoints-1)))] = true
		}
		for _, index := range sampleExtremes(samples) {
			picked[index] = true
		}
	}
	indexes := make([]int, 0, len(picked))
	for index := range picked {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	preview := make([]any, 0, len(indexes))
	for _, index := range indexes {
		sample, ok := samples[index].(map[string]any)
		if !ok {
			continue
		}
		point := map[string]any{}
		for _, key := range samplePreviewKeys {
			if value, ok := sample[key]; ok {
				point[key] = value
			}
		}
		preview = append(preview, point)
	}
	return preview
}

func sampleExtremes(samples []any) []int {
	deepest, highPressure, lowPressure, coldest, firstTemperature := -1, -1, -1, -1, -1
	var maxDepth, maxPressure, minPressure, minTemperature float64
	for index, entry := range samples {
		sample, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if depth, ok := sample["depth_m"].(float64); ok && (deepest < 0 || depth > maxDepth) {
			deepest, maxDepth = index, depth
		}
		if temperature, ok := sample["temperature_c"].(float64); ok {
			if firstTemperature < 0 {
				firstTemperature = index
			}
			if coldest < 0 || temperature < minTemperature {
				coldest, minTemperature = index, temperature
			}
		}
		for _, pressure := range samplePressures(sample["tank_pressure_bar"]) {
			if pressure <= 0 {
				continue
			}
			if highPressure < 0 || pressure > maxPressure {
				highPressure, maxPressure = index, pressure
			}
			if lowPressure < 0 || pressure < minPressure {
				lowPressure, minPressure = index, pressure
			}
		}
	}
	extremes := []int{}
	for _, index := range []int{deepest, highPressure, lowPressure, coldest, firstTemperature} {
		if index >= 0 {
			extremes = append(extremes, index)
		}
	}
	return extremes
}

// samplePressures reads a tank pressure stored as one number (200) or per
// tank ({"primary": 200}).
func samplePressures(value any) []float64 {
	switch typed := value.(type) {
	case float64:
		return []float64{typed}
	case map[string]any:
		pressures := []float64{}
		for _, item := range typed {
			if pressure, ok := item.(float64); ok {
				pressures = append(pressures, pressure)
			}
		}
		return pressures
	}
	return nil
}
