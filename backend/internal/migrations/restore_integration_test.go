package migrations

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/jlemmings/divevault/backend/internal/store"
)

var testPDF = []byte("%PDF-1.4 card")

// accountSnapshot is every record a restore can touch, for comparing an
// account before and after.
type accountSnapshot struct {
	Profile      map[string]any
	Equipment    []map[string]any
	DeviceStates []store.DeviceState
	Dives        []store.Dive
	Documents    map[string]string
}

func snapshotAccount(t *testing.T, ctx context.Context, db *store.DB, userID string) string {
	t.Helper()
	profile, err := db.GetUserProfile(ctx, userID)
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	equipment, err := db.ListEquipment(ctx, userID)
	if err != nil {
		t.Fatalf("equipment: %v", err)
	}
	for _, item := range equipment {
		delete(item, "updated_at")
	}
	states, err := db.ListDeviceStates(ctx, userID)
	if err != nil {
		t.Fatalf("device states: %v", err)
	}
	dives, err := db.ListAllDives(ctx, userID, true, true)
	if err != nil {
		t.Fatalf("dives: %v", err)
	}
	documents := map[string]string{}
	for _, license := range profile["licenses"].([]any) {
		id := license.(map[string]any)["id"].(string)
		filename, _, data, err := db.GetProfileLicensePDF(ctx, userID, id)
		if err != nil {
			t.Fatalf("license document: %v", err)
		}
		if data != nil {
			documents[id] = filename + ":" + string(data)
		}
	}
	body, err := json.Marshal(accountSnapshot{Profile: profile, Equipment: equipment, DeviceStates: states, Dives: dives, Documents: documents})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	return string(body)
}

func diveRecord(uid string, site string) map[string]any {
	return map[string]any{
		"vendor": "Shearwater", "product": "Perdix", "dive_uid": uid, "raw_sha256": "sha-" + uid, "raw_data_b64": "AA==",
		"started_at": "2026-03-15T10:00:00", "duration_seconds": 2400.0, "max_depth_m": 21.5,
		"samples": []any{map[string]any{"time_seconds": 0.0, "depth_m": 0.0}, map[string]any{"time_seconds": 60.0, "depth_m": 10.0}},
		"fields":  map[string]any{"logbook": map[string]any{"status": "complete", "site": site}},
	}
}

// seedAccount gives userID a profile, gear, a sync position, a dive and a card PDF.
func seedAccount(t *testing.T, ctx context.Context, db *store.DB, userID string) {
	t.Helper()
	if _, err := db.SaveUserProfile(ctx, userID, map[string]any{
		"name":     "Original Diver",
		"licenses": []any{map[string]any{"id": "lic-old", "company": "PADI", "certification_name": "Open Water"}},
		"buddies":  []any{map[string]any{"id": "buddy-kai", "name": "Kai"}},
	}); err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	if _, err := db.SaveEquipment(ctx, userID, []any{map[string]any{"id": "reg-old", "name": "Old regulator", "serial": "SN-OLD"}}); err != nil {
		t.Fatalf("seed equipment: %v", err)
	}
	fingerprint := "aa"
	if err := db.SaveDeviceState(ctx, userID, "Shearwater", "Perdix", &fingerprint); err != nil {
		t.Fatalf("seed device state: %v", err)
	}
	if _, err := db.InsertDiveRecord(ctx, userID, diveRecord("dive-old", "Old reef")); err != nil {
		t.Fatalf("seed dive: %v", err)
	}
	if _, err := db.SaveProfileLicensePDF(ctx, userID, "lic-old", "old.pdf", "application/pdf", testPDF); err != nil {
		t.Fatalf("seed license document: %v", err)
	}
}

func fullBackup() store.Backup {
	fingerprint := "bb"
	return store.Backup{
		Profile: map[string]any{
			"name":     "Backup Diver",
			"licenses": []any{map[string]any{"id": "lic-new", "company": "SSI", "certification_name": "Advanced"}},
			"buddies":  []any{map[string]any{"id": "buddy-mia", "name": "Mia"}},
		},
		Equipment:        []map[string]any{{"id": "bcd-new", "name": "New BCD", "serial": "SN-NEW"}},
		DeviceStates:     []store.BackupDeviceState{{Vendor: "Suunto", Product: "D5", FingerprintHex: &fingerprint}},
		Dives:            []map[string]any{diveRecord("dive-new", "New reef")},
		LicenseDocuments: []store.BackupLicenseDocument{{LicenseID: "lic-new", Filename: "new.pdf", ContentType: "application/pdf", Data: testPDF}},
	}
}

func TestRestoreRollsBackWhenTheLastLicenseDocumentFails(t *testing.T) {
	for _, mode := range []store.RestoreMode{store.RestoreMerge, store.RestoreReplace} {
		t.Run(string(mode), func(t *testing.T) {
			db, ctx := migratedTestDB(t)
			user := createTestUser(t, ctx, db, "user_restore_fail", "restore-fail@example.test")
			seedAccount(t, ctx, db, user.ID)
			before := snapshotAccount(t, ctx, db, user.ID)

			backup := fullBackup()
			// The final write refers to a card the backup's profile does not have.
			backup.LicenseDocuments = append(backup.LicenseDocuments, store.BackupLicenseDocument{LicenseID: "lic-missing", Filename: "x.pdf", ContentType: "application/pdf", Data: testPDF})
			_, err := db.RestoreBackup(ctx, user.ID, backup, mode)
			if !store.IsValidationError(err) {
				t.Fatalf("restore error = %v, expected a validation error", err)
			}
			if after := snapshotAccount(t, ctx, db, user.ID); after != before {
				t.Fatalf("a failed restore changed the account\nbefore: %s\nafter:  %s", before, after)
			}
		})
	}
}

func TestRestoreRollsBackWhenEquipmentReplacementFails(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_restore_gear", "restore-gear@example.test")
	seedAccount(t, ctx, db, user.ID)
	before := snapshotAccount(t, ctx, db, user.ID)

	backup := fullBackup()
	// The second item does not fit its column, so its insert fails after the
	// old gear was deleted and the first new item was written.
	backup.Equipment = []map[string]any{{"id": "first", "name": "First"}, {"id": "second", "name": "Second", "year_bought": 1e12}}
	if _, err := db.RestoreBackup(ctx, user.ID, backup, store.RestoreReplace); err == nil {
		t.Fatalf("expected the out-of-range year to fail the restore")
	}
	if after := snapshotAccount(t, ctx, db, user.ID); after != before {
		t.Fatalf("a failed equipment replacement changed the account\nbefore: %s\nafter:  %s", before, after)
	}
}

func TestRestoreMergeAddsMissingDataAndKeepsExisting(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_restore_merge", "restore-merge@example.test")
	seedAccount(t, ctx, db, user.ID)

	backup := fullBackup()
	// The backup also has the account's own dive, with other data.
	changed := diveRecord("dive-old", "Renamed in backup")
	changed["raw_sha256"] = "different"
	backup.Dives = append(backup.Dives, changed)
	summary, err := db.RestoreBackup(ctx, user.ID, backup, store.RestoreMerge)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if summary.DivesInserted != 1 || summary.DivesExisting != 1 || summary.DivesConflicting != 1 || summary.DivesRemoved != 0 {
		t.Fatalf("dive counts = %+v", summary)
	}
	if summary.EquipmentImported != 1 || summary.EquipmentRemoved != 0 || summary.LicenseDocumentsImported != 1 || summary.DeviceStatesImported != 1 {
		t.Fatalf("counts = %+v", summary)
	}

	profile, _ := db.GetUserProfile(ctx, user.ID)
	if profile["name"] != "Original Diver" {
		t.Fatalf("merge replaced the name: %v", profile["name"])
	}
	if ids := entryIDs(profile["licenses"]); !reflect.DeepEqual(ids, []string{"lic-new", "lic-old"}) {
		t.Fatalf("licenses = %v", ids)
	}
	if ids := entryIDs(profile["buddies"]); !reflect.DeepEqual(ids, []string{"buddy-kai", "buddy-mia"}) {
		t.Fatalf("buddies = %v", ids)
	}
	equipment, _ := db.ListEquipment(ctx, user.ID)
	if len(equipment) != 2 {
		t.Fatalf("equipment = %v", equipment)
	}
	dives, _ := db.ListAllDives(ctx, user.ID, false, false)
	if len(dives) != 2 {
		t.Fatalf("dives = %d", len(dives))
	}
	for _, dive := range dives {
		if dive.DiveUID == "dive-old" && dive.Fields["logbook"].(map[string]any)["site"] != "Old reef" {
			t.Fatalf("merge changed an existing dive: %v", dive.Fields)
		}
	}
	states, _ := db.ListDeviceStates(ctx, user.ID)
	if len(states) != 2 {
		t.Fatalf("device states = %v", states)
	}
	if _, _, data, _ := db.GetProfileLicensePDF(ctx, user.ID, "lic-old"); data == nil {
		t.Fatalf("merge removed the existing card PDF")
	}

	// Restoring the same backup again adds nothing.
	again, err := db.RestoreBackup(ctx, user.ID, backup, store.RestoreMerge)
	if err != nil {
		t.Fatalf("second merge: %v", err)
	}
	if again.DivesInserted != 0 || again.EquipmentImported != 0 || again.ProfileEntriesImported != 0 || again.LicenseDocumentsImported != 0 || again.DeviceStatesImported != 0 {
		t.Fatalf("a repeated merge added data: %+v", again)
	}
}

func TestRestoreReplaceMatchesTheBackup(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_restore_replace", "restore-replace@example.test")
	seedAccount(t, ctx, db, user.ID)

	summary, err := db.RestoreBackup(ctx, user.ID, fullBackup(), store.RestoreReplace)
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if summary.DivesInserted != 1 || summary.DivesRemoved != 1 || summary.EquipmentRemoved != 1 || summary.EquipmentImported != 1 {
		t.Fatalf("counts = %+v", summary)
	}
	profile, _ := db.GetUserProfile(ctx, user.ID)
	if profile["name"] != "Backup Diver" || !reflect.DeepEqual(entryIDs(profile["licenses"]), []string{"lic-new"}) || !reflect.DeepEqual(entryIDs(profile["buddies"]), []string{"buddy-mia"}) {
		t.Fatalf("profile = %v", profile)
	}
	dives, _ := db.ListAllDives(ctx, user.ID, false, false)
	if len(dives) != 1 || dives[0].DiveUID != "dive-new" {
		t.Fatalf("dives = %+v", dives)
	}
	equipment, _ := db.ListEquipment(ctx, user.ID)
	if len(equipment) != 1 || equipment[0]["equipment_id"] != "bcd-new" {
		t.Fatalf("equipment = %v", equipment)
	}
	states, _ := db.ListDeviceStates(ctx, user.ID)
	if len(states) != 1 || states[0].Vendor != "Suunto" {
		t.Fatalf("device states = %v", states)
	}
	if _, _, data, _ := db.GetProfileLicensePDF(ctx, user.ID, "lic-old"); data != nil {
		t.Fatalf("replace kept a card PDF the backup does not have")
	}
	if _, _, data, _ := db.GetProfileLicensePDF(ctx, user.ID, "lic-new"); data == nil {
		t.Fatalf("replace did not restore the backup's card PDF")
	}
}

func TestRestorePreviewWritesNothing(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_restore_preview", "restore-preview@example.test")
	seedAccount(t, ctx, db, user.ID)
	before := snapshotAccount(t, ctx, db, user.ID)

	summary, err := db.RestoreBackup(ctx, user.ID, fullBackup(), store.RestorePreview)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if after := snapshotAccount(t, ctx, db, user.ID); after != before {
		t.Fatalf("a preview changed the account")
	}
	if !summary.DryRun || summary.Mode != store.RestorePreview || summary.DivesInserted != 1 || summary.Replace == nil {
		t.Fatalf("preview = %+v", summary)
	}
	if summary.Replace.DivesRemoved != 1 || summary.Replace.EquipmentRemoved != 1 {
		t.Fatalf("replace preview = %+v", summary.Replace)
	}
	// What the preview promised is what the merge does.
	merged, err := db.RestoreBackup(ctx, user.ID, fullBackup(), store.RestoreMerge)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	merged.Mode, merged.DryRun, summary.Mode, summary.DryRun, summary.Replace = "", false, "", false, nil
	if !reflect.DeepEqual(merged, summary) {
		t.Fatalf("merge did %+v, preview said %+v", merged, summary)
	}
}

func TestRestoreMergeIntoEmptyAccountTakesWholeProfile(t *testing.T) {
	db, ctx := migratedTestDB(t)
	user := createTestUser(t, ctx, db, "user_restore_empty", "restore-empty@example.test")
	backup := fullBackup()
	backup.Profile["required_logbook_fields"] = []any{"site", "buddy"}
	if _, err := db.RestoreBackup(ctx, user.ID, backup, store.RestoreMerge); err != nil {
		t.Fatalf("merge: %v", err)
	}
	profile, _ := db.GetUserProfile(ctx, user.ID)
	if profile["name"] != "Backup Diver" || !reflect.DeepEqual(profile["required_logbook_fields"], []any{"site", "buddy"}) {
		t.Fatalf("profile = %v", profile)
	}
}

func entryIDs(value any) []string {
	ids := []string{}
	for _, entry := range value.([]any) {
		ids = append(ids, entry.(map[string]any)["id"].(string))
	}
	return ids
}
