package store

import (
	"context"
	"encoding/json"
)

// The public profile is the only data DiveVault serves without signing in.
// Every value in it is copied field by field into the types below, so a new
// field stored on a dive or profile stays private until it is added here on
// purpose. Identifiers, import payloads, raw data, samples, equipment (with
// serial numbers) and card documents are never part of it.

// PublicProfile is what visitors see about the diver.
type PublicProfile struct {
	Name                 string   `json:"name"`
	PublicSlug           string   `json:"public_slug"`
	PublicDivesEnabled   bool     `json:"public_dives_enabled"`
	LogbookDisplayFields []string `json:"logbook_display_fields"`
}

// PublicDive is what visitors see about one dive in the logbook.
type PublicDive struct {
	ID              int64            `json:"id"`
	Vendor          string           `json:"vendor"`
	Product         string           `json:"product"`
	StartedAt       *string          `json:"started_at"`
	DurationSeconds *int64           `json:"duration_seconds"`
	MaxDepthM       *float64         `json:"max_depth_m"`
	AvgDepthM       *float64         `json:"avg_depth_m"`
	Fields          PublicDiveFields `json:"fields"`
}

type PublicDiveFields struct {
	ManualEntry         bool            `json:"manual_entry,omitempty"`
	Source              string          `json:"source,omitempty"`
	DiveModeCode        *int64          `json:"dive_mode_code,omitempty"`
	TemperatureSurfaceC *float64        `json:"temperature_surface_c,omitempty"`
	TemperatureMinimumC *float64        `json:"temperature_minimum_c,omitempty"`
	TemperatureMaximumC *float64        `json:"temperature_maximum_c,omitempty"`
	GasMixes            []PublicGasMix  `json:"gasmixes,omitempty"`
	Tanks               []PublicTank    `json:"tanks,omitempty"`
	Location            *PublicLocation `json:"location,omitempty"`
	Logbook             PublicLogbook   `json:"logbook"`
}

type PublicGasMix struct {
	OxygenFraction *float64 `json:"oxygen_fraction,omitempty"`
	HeliumFraction *float64 `json:"helium_fraction,omitempty"`
}

type PublicTank struct {
	Volume           *float64 `json:"volume,omitempty"`
	BeginPressureBar *float64 `json:"beginpressure_bar,omitempty"`
	EndPressureBar   *float64 `json:"endpressure_bar,omitempty"`
	O2Percent        *float64 `json:"o2_percent,omitempty"`
	HePercent        *float64 `json:"he_percent,omitempty"`
}

// PublicLocation is where the dive computer or import placed the dive.
type PublicLocation struct {
	Name string   `json:"name,omitempty"`
	Lat  *float64 `json:"lat,omitempty"`
	Lon  *float64 `json:"lon,omitempty"`
}

// PublicLogbook holds the logbook entries the public page shows. The sharing
// setting tells the owner that notes, buddy and guide names are public.
type PublicLogbook struct {
	Status             string `json:"status"`
	Site               string `json:"site,omitempty"`
	Buddy              string `json:"buddy,omitempty"`
	Guide              string `json:"guide,omitempty"`
	WeatherDescription string `json:"weather_description,omitempty"`
	Visibility         string `json:"visibility,omitempty"`
	WetsuitDescription string `json:"wetsuit_description,omitempty"`
	WeightDescription  string `json:"weight_description,omitempty"`
	Notes              string `json:"notes,omitempty"`
}

// PublicProfile returns the public logbook behind slug: the newest limit
// committed dives and the number of committed dives in all. It returns a nil
// profile when there is no such public logbook, sharing is off or the account
// is deactivated.
func (db *DB) PublicProfile(ctx context.Context, slug string, limit int) (*PublicProfile, []PublicDive, int, error) {
	var userID, name, publicSlug string
	var displayJSON []byte
	err := db.conn().QueryRow(ctx, `
        SELECT p.user_id, p.name, p.public_slug, p.logbook_display_fields_json FROM user_profile p
        WHERE p.public_dives_enabled=TRUE AND p.public_slug=$1
          AND NOT EXISTS (SELECT 1 FROM auth_users a WHERE a.id=p.user_id AND a.is_active=FALSE)
    `, cleanText(slug)).Scan(&userID, &name, &publicSlug, &displayJSON)
	if isNoRows(err) {
		return nil, nil, 0, nil
	}
	if err != nil {
		return nil, nil, 0, err
	}
	profile := &PublicProfile{Name: name, PublicSlug: publicSlug, PublicDivesEnabled: true, LogbookDisplayFields: stringList(decodeSlice(displayJSON))}

	// Only dives committed to the logbook are public: imports still waiting
	// for review may hold notes and names the owner has not checked yet.
	const committed = `user_id=$1 AND fields_json->'logbook'->>'status'='complete'`
	var total int
	if err := db.conn().QueryRow(ctx, "SELECT COUNT(*) FROM dives WHERE "+committed, userID).Scan(&total); err != nil {
		return nil, nil, 0, err
	}
	rows, err := db.conn().Query(ctx, `
        SELECT id, vendor, product, started_at, duration_seconds, duration_ms, max_depth_m, avg_depth_m, fields_json
        FROM dives WHERE `+committed+` ORDER BY started_at DESC NULLS LAST, id DESC LIMIT $2
    `, userID, limit)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	dives := []PublicDive{}
	for rows.Next() {
		var dive PublicDive
		var durationMS *int64
		var fieldsJSON []byte
		if err := rows.Scan(&dive.ID, &dive.Vendor, &dive.Product, &dive.StartedAt, &dive.DurationSeconds, &durationMS, &dive.MaxDepthM, &dive.AvgDepthM, &fieldsJSON); err != nil {
			return nil, nil, 0, err
		}
		if dive.DurationSeconds == nil && durationMS != nil {
			value := *durationMS / 1000
			dive.DurationSeconds = &value
		}
		dive.Fields = publicDiveFields(decodeMap(fieldsJSON))
		dives = append(dives, dive)
	}
	return profile, dives, total, rows.Err()
}

// publicDiveFields copies the public entries out of a dive's stored fields.
func publicDiveFields(fields map[string]any) PublicDiveFields {
	logbook := mapValue(fields["logbook"])
	public := PublicDiveFields{
		ManualEntry:         fields["manual_entry"] == true,
		Source:              stringValue(fields["source"]),
		DiveModeCode:        nullableInt64(fields["dive_mode_code"]),
		TemperatureSurfaceC: nullableFloat64(fields["temperature_surface_c"]),
		TemperatureMinimumC: nullableFloat64(fields["temperature_minimum_c"]),
		TemperatureMaximumC: nullableFloat64(fields["temperature_maximum_c"]),
		Location:            publicLocation(fields),
		Logbook: PublicLogbook{
			Status:             stringValue(logbook["status"]),
			Site:               stringValue(logbook["site"]),
			Buddy:              stringValue(logbook["buddy"]),
			Guide:              stringValue(logbook["guide"]),
			WeatherDescription: stringValue(logbook["weather_description"]),
			Visibility:         stringValue(logbook["visibility"]),
			WetsuitDescription: stringValue(logbook["wetsuit_description"]),
			WeightDescription:  stringValue(logbook["weight_description"]),
			Notes:              stringValue(logbook["notes"]),
		},
	}
	for _, entry := range sliceValue(fields["gasmixes"]) {
		mix := mapValue(entry)
		public.GasMixes = append(public.GasMixes, PublicGasMix{
			OxygenFraction: nullableFloat64(mix["oxygen_fraction"]),
			HeliumFraction: nullableFloat64(mix["helium_fraction"]),
		})
	}
	for _, entry := range sliceValue(fields["tanks"]) {
		tank := mapValue(entry)
		public.Tanks = append(public.Tanks, PublicTank{
			Volume:           nullableFloat64(tank["volume"]),
			BeginPressureBar: nullableFloat64(tank["beginpressure_bar"]),
			EndPressureBar:   nullableFloat64(tank["endpressure_bar"]),
			O2Percent:        nullableFloat64(tank["o2_percent"]),
			HePercent:        nullableFloat64(tank["he_percent"]),
		})
	}
	return public
}

// publicLocation reads the dive's own place: a name, a position, or both, from
// the keys dive computers and importers use.
func publicLocation(fields map[string]any) *PublicLocation {
	location := &PublicLocation{}
	if name, ok := fields["location"].(string); ok {
		location.Name = cleanText(name)
	}
	for _, key := range []string{"location", "gps", "position", "coordinates"} {
		source, ok := fields[key].(map[string]any)
		if !ok {
			continue
		}
		if location.Name == "" {
			location.Name = stringValue(source["name"])
		}
		lat := coordinate(source, "lat", "latitude")
		lon := coordinate(source, "lon", "lng", "long", "longitude")
		if location.Lat == nil && lat != nil && lon != nil && *lat >= -90 && *lat <= 90 && *lon >= -180 && *lon <= 180 {
			location.Lat, location.Lon = lat, lon
		}
	}
	if location.Name == "" && location.Lat == nil {
		return nil
	}
	return location
}

func coordinate(source map[string]any, keys ...string) *float64 {
	for _, key := range keys {
		switch value := source[key].(type) {
		case string:
			var parsed float64
			if err := json.Unmarshal([]byte(cleanText(value)), &parsed); err == nil {
				return &parsed
			}
		default:
			if parsed := nullableFloat64(value); parsed != nil {
				return parsed
			}
		}
	}
	return nil
}

func stringList(values []any) []string {
	out := []string{}
	for _, value := range values {
		if text := stringValue(value); text != "" {
			out = append(out, text)
		}
	}
	return out
}
