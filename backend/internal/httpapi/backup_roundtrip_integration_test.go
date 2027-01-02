package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jlemmings/divevault/backend/internal/migrations"
	"github.com/jlemmings/divevault/backend/internal/store"
)

// These tests export and restore backups through the HTTP API against
// PostgreSQL. They run when TEST_DATABASE_URL is set, as in CI.

func integrationServer(t *testing.T) (*Server, *store.DB, context.Context) {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open admin connection: %v", err)
	}
	t.Cleanup(admin.Close)
	schema := fmt.Sprintf("divevault_http_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`) })
	separator := "?"
	if strings.Contains(databaseURL, "?") {
		separator = "&"
	}
	db, err := store.OpenPool(ctx, databaseURL+separator+"search_path="+schema, 4)
	if err != nil {
		t.Fatalf("open test pool: %v", err)
	}
	t.Cleanup(db.Close)
	if _, err := migrations.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cfg := testConfig()
	cfg.AuthJWTSecret = testSecret
	cfg.AuthJWTIssuer = "issuer"
	cfg.AuthJWTAudience = "audience"
	cfg.AuthTokenTTLSeconds = 300
	cfg.MaxBackupExpandedBytes = 4 * cfg.MaxBackupImportBytes
	return NewServer(cfg, slog.Default(), db), db, ctx
}

func integrationUser(t *testing.T, ctx context.Context, db *store.DB, id string) (*store.AuthUser, string) {
	t.Helper()
	user, err := db.CreateAuthUser(ctx, id, id+"@example.test", "scrypt$00$00", "", "", "user")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return user, sessionToken(t, user)
}

func apiRequest(t *testing.T, server *Server, method string, path string, token string, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	return response
}

func randomPDF(t *testing.T, size int) []byte {
	t.Helper()
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	return append([]byte("%PDF-1.4\n"), data...)
}

// seedLogbook fills an account: dives with samples, gear, a sync position,
// lists and one card PDF per license.
func seedLogbook(t *testing.T, ctx context.Context, db *store.DB, userID string, dives int, samplesPerDive int, pdfs [][]byte) {
	t.Helper()
	licenses := []any{}
	for index := range pdfs {
		licenses = append(licenses, map[string]any{"id": "lic-" + strconv.Itoa(index), "company": "PADI", "certification_name": "Card " + strconv.Itoa(index)})
	}
	if _, err := db.SaveUserProfile(ctx, userID, map[string]any{
		"name": "Round Trip", "licenses": licenses, "required_logbook_fields": []any{"site", "buddy"},
		"buddies":    []any{map[string]any{"id": "buddy-1", "name": "Kai"}},
		"dive_sites": []any{map[string]any{"id": "site-1", "name": "Blue Hole", "latitude": 28.5, "longitude": 34.5}},
	}); err != nil {
		t.Fatalf("profile: %v", err)
	}
	for index, pdf := range pdfs {
		if _, err := db.SaveProfileLicensePDF(ctx, userID, "lic-"+strconv.Itoa(index), "card.pdf", "application/pdf", pdf); err != nil {
			t.Fatalf("license PDF: %v", err)
		}
	}
	if _, err := db.SaveEquipment(ctx, userID, []any{map[string]any{"id": "reg-1", "name": "Regulator", "serial": "SN-1", "year_bought": 2020.0}}); err != nil {
		t.Fatalf("equipment: %v", err)
	}
	fingerprint := "c0ffee"
	if err := db.SaveDeviceState(ctx, userID, "Shearwater", "Perdix", &fingerprint); err != nil {
		t.Fatalf("device state: %v", err)
	}
	for dive := 0; dive < dives; dive++ {
		samples := make([]any, samplesPerDive)
		for index := range samples {
			samples[index] = map[string]any{"time_seconds": float64(index * 10), "depth_m": float64(index % 30), "temperature_c": 24.0}
		}
		uid := "dive-" + strconv.Itoa(dive)
		payload := map[string]any{
			"vendor": "Shearwater", "product": "Perdix", "dive_uid": uid, "raw_sha256": "sha-" + uid,
			"raw_data_b64": base64.StdEncoding.EncodeToString([]byte("raw " + uid)), "fingerprint_hex": "fp-" + uid,
			"started_at": time.Date(2026, 1, 1+dive%28, 9, 0, 0, 0, time.UTC).Format(time.RFC3339), "duration_seconds": 2400.0, "max_depth_m": 29.0,
			"imported_at": "2026-02-01T00:00:00Z", "samples": samples,
			"fields": map[string]any{"logbook": map[string]any{"status": "complete", "site": "Blue Hole", "buddy": "Kai", "equipment_ids": []any{"reg-1"}}},
		}
		if _, err := db.InsertDiveRecord(ctx, userID, payload); err != nil {
			t.Fatalf("dive: %v", err)
		}
	}
}

// accountData is an account's data without ids and times that differ
// between two accounts holding the same logbook.
func accountData(t *testing.T, ctx context.Context, db *store.DB, userID string) map[string]any {
	t.Helper()
	profile, err := db.GetUserProfile(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	delete(profile, "user_id")
	for _, key := range []string{"licenses", "dive_sites", "buddies", "guides"} {
		for _, entry := range profile[key].([]any) {
			delete(entry.(map[string]any), "user_id")
		}
	}
	documents := map[string]string{}
	for _, license := range profile["licenses"].([]any) {
		id := license.(map[string]any)["id"].(string)
		_, _, data, err := db.GetProfileLicensePDF(ctx, userID, id)
		if err != nil {
			t.Fatal(err)
		}
		documents[id] = base64.StdEncoding.EncodeToString(data)
	}
	equipment, err := db.ListEquipment(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range equipment {
		delete(item, "user_id")
		delete(item, "updated_at")
	}
	states, err := db.ListDeviceStates(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	for index := range states {
		states[index].UserID, states[index].UpdatedAt = "", ""
	}
	dives, err := db.ListAllDives(ctx, userID, true, true)
	if err != nil {
		t.Fatal(err)
	}
	for index := range dives {
		dives[index].ID, dives[index].UserID = 0, ""
	}
	// Compare as JSON, the form both accounts are served in.
	body, _ := json.Marshal(map[string]any{"profile": profile, "documents": documents, "equipment": equipment, "device_states": states, "dives": dives})
	var data map[string]any
	_ = json.Unmarshal(body, &data)
	return data
}

func exportBackup(t *testing.T, server *Server, token string) *httptest.ResponseRecorder {
	t.Helper()
	response := apiRequest(t, server, http.MethodGet, "/api/backup/export", token, "", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("export returned %d: %s", response.Code, response.Body.String())
	}
	return response
}

func TestBackupRoundTripRestoresEquivalentAccount(t *testing.T) {
	server, db, ctx := integrationServer(t)
	source, sourceToken := integrationUser(t, ctx, db, "user_source")
	target, targetToken := integrationUser(t, ctx, db, "user_target")
	seedLogbook(t, ctx, db, source.ID, 12, 200, [][]byte{randomPDF(t, 2048), randomPDF(t, 4096)})
	// The target has data of its own, which a replace removes.
	seedLogbook(t, ctx, db, target.ID, 1, 5, nil)

	exported := exportBackup(t, server, sourceToken)
	if exported.Header().Get("X-DiveVault-Backup-Restorable") != "true" {
		t.Fatalf("a small backup is reported as not restorable: %v", exported.Header())
	}
	response := apiRequest(t, server, http.MethodPost, "/api/backup/import?mode=replace", targetToken, "application/zip", exported.Body.Bytes())
	if response.Code != http.StatusOK {
		t.Fatalf("restore returned %d: %s", response.Code, response.Body.String())
	}
	want := accountData(t, ctx, db, source.ID)
	got := accountData(t, ctx, db, target.ID)
	for key := range want {
		if !reflect.DeepEqual(want[key], got[key]) {
			a, _ := json.Marshal(want[key])
			b, _ := json.Marshal(got[key])
			t.Fatalf("restored %s differs\nexported: %.600s\nrestored: %.600s", key, a, b)
		}
	}
}

// Every backup a server reports as restorable must restore under the same
// limits, and one it reports as not restorable must be rejected whole.
func TestBackupLimitsAgreeBetweenExportAndImport(t *testing.T) {
	cases := []struct {
		name    string
		dives   int
		samples int
		pdfs    int
	}{
		// Samples compress well: small to upload, large unpacked.
		{name: "compressible history", dives: 40, samples: 400},
		// PDFs barely compress: upload and unpacked sizes are close.
		{name: "card PDFs", dives: 2, samples: 10, pdfs: 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, db, ctx := integrationServer(t)
			source, sourceToken := integrationUser(t, ctx, db, "user_limits_source")
			_, targetToken := integrationUser(t, ctx, db, "user_limits_target")
			pdfs := [][]byte{}
			for index := 0; index < tc.pdfs; index++ {
				pdfs = append(pdfs, randomPDF(t, 64*1024))
			}
			seedLogbook(t, ctx, db, source.ID, tc.dives, tc.samples, pdfs)
			body := exportBackup(t, server, sourceToken).Body.Bytes()
			sizes, err := backupArchiveSizes(body)
			if err != nil {
				t.Fatal(err)
			}

			for _, limit := range []struct {
				name             string
				importBytes      int64
				expandedBytes    int64
				restorable       bool
				rejectedWithCode int
			}{
				{"below both limits", sizes.CompressedBytes + 1, sizes.ExpandedBytes + 1, true, 0},
				{"at both limits", sizes.CompressedBytes, sizes.ExpandedBytes, true, 0},
				{"above the upload limit", sizes.CompressedBytes - 1, sizes.ExpandedBytes, false, http.StatusRequestEntityTooLarge},
				{"above the unpacked limit", sizes.CompressedBytes, sizes.ExpandedBytes - 1, false, http.StatusBadRequest},
			} {
				server.cfg.MaxBackupImportBytes = limit.importBytes
				server.cfg.MaxBackupExpandedBytes = limit.expandedBytes
				// Each export carries its own time, so its size can differ by a
				// byte: its header must match its own sizes.
				export := exportBackup(t, server, sourceToken)
				exportSizes, err := backupArchiveSizes(export.Body.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				if got, want := export.Header().Get("X-DiveVault-Backup-Restorable"), strconv.FormatBool(server.backupLimits().restorable(exportSizes)); got != want {
					t.Fatalf("%s: export says restorable=%s for its own sizes %+v", limit.name, got, exportSizes)
				}
				if got := export.Header().Get("X-DiveVault-Backup-Expanded-Bytes"); got != strconv.FormatInt(exportSizes.ExpandedBytes, 10) {
					t.Fatalf("%s: expanded size header = %s, expected %d", limit.name, got, exportSizes.ExpandedBytes)
				}
				if got := server.backupLimits().restorable(sizes); got != limit.restorable {
					t.Fatalf("%s: restorable(%+v) = %v", limit.name, sizes, got)
				}
				response := apiRequest(t, server, http.MethodPost, "/api/backup/import?mode=merge", targetToken, "application/zip", body)
				if limit.restorable && response.Code != http.StatusOK {
					t.Fatalf("%s: restorable backup was rejected with %d: %s", limit.name, response.Code, response.Body.String())
				}
				if !limit.restorable && response.Code != limit.rejectedWithCode {
					t.Fatalf("%s: restore returned %d, expected %d: %s", limit.name, response.Code, limit.rejectedWithCode, response.Body.String())
				}
			}
		})
	}
}

func TestBackupImportRejectsUnknownMode(t *testing.T) {
	server, db, ctx := integrationServer(t)
	_, token := integrationUser(t, ctx, db, "user_mode")
	response := apiRequest(t, server, http.MethodPost, "/api/backup/import?mode=overwrite", token, "application/json", []byte(`{"version":1}`))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("unknown mode returned %d", response.Code)
	}
}

func TestBackupImportPreviewReportsBothModes(t *testing.T) {
	server, db, ctx := integrationServer(t)
	source, sourceToken := integrationUser(t, ctx, db, "user_preview_source")
	target, targetToken := integrationUser(t, ctx, db, "user_preview_target")
	seedLogbook(t, ctx, db, source.ID, 3, 5, nil)
	seedLogbook(t, ctx, db, target.ID, 1, 5, nil)
	before := accountData(t, ctx, db, target.ID)

	body := exportBackup(t, server, sourceToken).Body.Bytes()
	response := apiRequest(t, server, http.MethodPost, "/api/backup/import?mode=preview", targetToken, "application/zip", body)
	if response.Code != http.StatusOK {
		t.Fatalf("preview returned %d: %s", response.Code, response.Body.String())
	}
	var payload struct {
		Summary store.RestoreSummary `json:"summary"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	// Both accounts have dive-0; the backup adds dive-1 and dive-2.
	if !payload.Summary.DryRun || payload.Summary.DivesInserted != 2 || payload.Summary.DivesExisting != 1 || payload.Summary.Replace == nil {
		t.Fatalf("preview = %+v", payload.Summary)
	}
	if !reflect.DeepEqual(before, accountData(t, ctx, db, target.ID)) {
		t.Fatalf("a preview changed the account")
	}
}

func TestDiveListSendsPreviewAndSamplesLoadOnDemand(t *testing.T) {
	server, db, ctx := integrationServer(t)
	user, token := integrationUser(t, ctx, db, "user_samples")
	other, otherToken := integrationUser(t, ctx, db, "user_samples_other")
	seedLogbook(t, ctx, db, user.ID, 1, 500, nil)
	_ = other

	response := apiRequest(t, server, http.MethodGet, "/api/dives?limit=10", token, "", nil)
	var list struct {
		Dives []map[string]any `json:"dives"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || len(list.Dives) != 1 {
		t.Fatalf("list: %v %s", err, response.Body.String())
	}
	dive := list.Dives[0]
	if _, ok := dive["samples"]; ok {
		t.Fatalf("the dive list sent full samples")
	}
	if _, ok := dive["raw_data_b64"]; ok {
		t.Fatalf("the dive list sent raw data")
	}
	preview, _ := dive["sample_preview"].([]any)
	if len(preview) == 0 || len(preview) > samplePreviewLimitForTest || dive["sample_count"] != 500.0 {
		t.Fatalf("preview has %d samples, count %v", len(preview), dive["sample_count"])
	}

	id := strconv.FormatInt(int64(dive["id"].(float64)), 10)
	response = apiRequest(t, server, http.MethodGet, "/api/dives/"+id+"/samples", token, "", nil)
	var samples struct {
		Samples []any `json:"samples"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &samples); err != nil || len(samples.Samples) != 500 {
		t.Fatalf("samples: %d %v", len(samples.Samples), err)
	}
	// Another account cannot read them.
	if response := apiRequest(t, server, http.MethodGet, "/api/dives/"+id+"/samples", otherToken, "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("another account's samples returned %d", response.Code)
	}
}

// samplePreviewLimitForTest allows the evenly spaced points plus extremes.
const samplePreviewLimitForTest = 40
