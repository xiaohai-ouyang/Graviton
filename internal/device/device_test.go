package device

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateProducesDistinctValidProfiles(t *testing.T) {
	first, err := Generate()
	require.NoError(t, err)
	second, err := Generate()
	require.NoError(t, err)

	assert.True(t, first.Complete())
	assert.True(t, second.Complete())
	assert.NotEqual(t, first, second)

	for _, p := range []Profile{first, second} {
		assert.True(t, strings.HasPrefix(p.MachineID, "auth0|user_"))
		assert.Len(t, strings.TrimPrefix(p.MachineID, "auth0|user_"), 32)

		_, err := uuid.Parse(p.MacMachineID)
		require.NoError(t, err)
		_, err = uuid.Parse(p.DevDeviceID)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(p.SqmID, "{") && strings.HasSuffix(p.SqmID, "}"))
		_, err = uuid.Parse(strings.Trim(p.SqmID, "{}"))
		require.NoError(t, err)
		assert.Equal(t, strings.ToUpper(strings.Trim(p.SqmID, "{}")), strings.Trim(p.SqmID, "{}"))
	}
}

func TestApplyToGlobalStorageDirWritesStorageAndDB(t *testing.T) {
	dir := t.TempDir()
	storagePath := filepath.Join(dir, "storage.json")
	dbPath := filepath.Join(dir, "state.vscdb")

	require.NoError(t, os.WriteFile(storagePath, []byte(`{
  "existing_key": "keep",
  "telemetry": {"other": "stay", "machineId": "old-machine"}
}`), 0600))
	createStateDB(t, dbPath, map[string]string{
		"storage.serviceMachineId":   "old-service",
		"telemetry.serviceMachineId": "old-telemetry",
		"unrelated":                  "keep",
	})

	profile, err := Generate()
	require.NoError(t, err)
	require.NoError(t, ApplyToGlobalStorageDir(dir, profile))

	var doc map[string]any
	data, err := os.ReadFile(storagePath)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &doc))
	assert.Equal(t, "keep", doc["existing_key"])
	telemetry := doc["telemetry"].(map[string]any)
	assert.Equal(t, "stay", telemetry["other"])
	assert.Equal(t, profile.MachineID, telemetry["machineId"])
	assert.Equal(t, profile.MacMachineID, telemetry["macMachineId"])
	assert.Equal(t, profile.DevDeviceID, telemetry["devDeviceId"])
	assert.Equal(t, profile.SqmID, telemetry["sqmId"])
	assert.Equal(t, profile.MachineID, doc["telemetry.machineId"])
	assert.Equal(t, profile.MacMachineID, doc["telemetry.macMachineId"])
	assert.Equal(t, profile.DevDeviceID, doc["telemetry.devDeviceId"])
	assert.Equal(t, profile.SqmID, doc["telemetry.sqmId"])
	assert.Equal(t, profile.DevDeviceID, doc["storage.serviceMachineId"])

	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer db.Close()
	var serviceID, telemetryID, unrelated string
	require.NoError(t, db.QueryRow("SELECT value FROM ItemTable WHERE key = 'storage.serviceMachineId'").Scan(&serviceID))
	require.NoError(t, db.QueryRow("SELECT value FROM ItemTable WHERE key = 'telemetry.serviceMachineId'").Scan(&telemetryID))
	require.NoError(t, db.QueryRow("SELECT value FROM ItemTable WHERE key = 'unrelated'").Scan(&unrelated))
	assert.Equal(t, profile.DevDeviceID, serviceID)
	assert.Equal(t, profile.MacMachineID, telemetryID)
	assert.Equal(t, "keep", unrelated)

	got, err := ReadProfile(storagePath)
	require.NoError(t, err)
	assert.Equal(t, profile, got)
}

func TestApplyToGlobalStorageDirCreatesStorageWithoutDB(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "User", "globalStorage")
	profile, err := Generate()
	require.NoError(t, err)
	require.NoError(t, ApplyToGlobalStorageDir(dir, profile))

	got, err := ReadProfile(filepath.Join(dir, "storage.json"))
	require.NoError(t, err)
	assert.Equal(t, profile, got)
	assert.NoFileExists(t, filepath.Join(dir, "state.vscdb"))
}

func TestReadProfileSupportsFlatKeysAndRejectsIncomplete(t *testing.T) {
	dir := t.TempDir()
	flat := filepath.Join(dir, "flat.json")
	require.NoError(t, os.WriteFile(flat, []byte(`{
  "telemetry.machineId": "m",
  "telemetry.macMachineId": "mac",
  "telemetry.devDeviceId": "dev",
  "telemetry.sqmId": "{sqm}"
}`), 0600))
	got, err := ReadProfile(flat)
	require.NoError(t, err)
	assert.Equal(t, Profile{MachineID: "m", MacMachineID: "mac", DevDeviceID: "dev", SqmID: "{sqm}"}, got)

	empty := filepath.Join(dir, "empty.json")
	require.NoError(t, os.WriteFile(empty, []byte(`{"telemetry":{"machineId":"m"}}`), 0600))
	_, err = ReadProfile(empty)
	require.Error(t, err)
}

func TestApplyRejectsIncompleteProfile(t *testing.T) {
	dir := t.TempDir()
	storagePath := filepath.Join(dir, "storage.json")
	require.NoError(t, os.WriteFile(storagePath, []byte(`{"existing_key":"keep"}`), 0600))

	err := ApplyToGlobalStorageDir(dir, Profile{MachineID: "m"})
	require.Error(t, err)
	data, readErr := os.ReadFile(storagePath)
	require.NoError(t, readErr)
	assert.Equal(t, `{"existing_key":"keep"}`, string(data))
}

func createStateDB(t *testing.T, dbPath string, entries map[string]string) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
	require.NoError(t, err)
	for key, value := range entries {
		_, err = db.Exec("INSERT INTO ItemTable (key, value) VALUES (?, ?)", key, value)
		require.NoError(t, err)
	}
}
