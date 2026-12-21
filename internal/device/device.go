// Package device generates, persists, and injects per-account Antigravity device fingerprints.
package device

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

const machineIDCharset = "abcdefghijklmnopqrstuvwxyz0123456789"

// Profile is the Antigravity/VS Code style device fingerprint stored in storage.json telemetry fields.
type Profile struct {
	MachineID    string `toml:"machine_id" json:"machineId"`
	MacMachineID string `toml:"mac_machine_id" json:"macMachineId"`
	DevDeviceID  string `toml:"dev_device_id" json:"devDeviceId"`
	SqmID        string `toml:"sqm_id" json:"sqmId"`
}

// Complete reports whether all fingerprint fields are populated.
func (p Profile) Complete() bool {
	return p.MachineID != "" && p.MacMachineID != "" && p.DevDeviceID != "" && p.SqmID != ""
}

// Generate creates a new unique device fingerprint matching Antigravity's expected formats.
func Generate() (Profile, error) {
	suffix, err := randomMachineIDSuffix(32)
	if err != nil {
		return Profile{}, err
	}
	return Profile{
		MachineID:    "auth0|user_" + suffix,
		MacMachineID: uuid.NewString(),
		DevDeviceID:  uuid.NewString(),
		SqmID:        "{" + strings.ToUpper(uuid.NewString()) + "}",
	}, nil
}

func randomMachineIDSuffix(length int) (string, error) {
	var b strings.Builder
	b.Grow(length)
	max := big.NewInt(int64(len(machineIDCharset)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("生成设备指纹失败: %w", err)
		}
		b.WriteByte(machineIDCharset[n.Int64()])
	}
	return b.String(), nil
}

// ReadProfile reads a device profile from storage.json (nested telemetry object or flat telemetry.* keys).
func ReadProfile(storagePath string) (Profile, error) {
	data, err := os.ReadFile(storagePath)
	if err != nil {
		return Profile{}, fmt.Errorf("读取 storage.json 失败: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return Profile{}, fmt.Errorf("解析 storage.json 失败: %w", err)
	}
	get := func(key string) string {
		if telemetry, ok := doc["telemetry"].(map[string]any); ok {
			if value, ok := telemetry[key].(string); ok {
				return value
			}
		}
		if value, ok := doc["telemetry."+key].(string); ok {
			return value
		}
		return ""
	}
	profile := Profile{
		MachineID:    get("machineId"),
		MacMachineID: get("macMachineId"),
		DevDeviceID:  get("devDeviceId"),
		SqmID:        get("sqmId"),
	}
	if !profile.Complete() {
		return Profile{}, errors.New("storage.json 缺少完整的设备指纹字段")
	}
	return profile, nil
}

// ApplyToGlobalStorageDir injects the profile into <globalStorageDir>/storage.json and,
// when present, its sibling state.vscdb item table.
func ApplyToGlobalStorageDir(globalStorageDir string, profile Profile) error {
	if !profile.Complete() {
		return errors.New("设备指纹字段不完整")
	}
	storagePath := filepath.Join(globalStorageDir, "storage.json")
	if err := writeStorageJSON(storagePath, profile); err != nil {
		return err
	}
	dbPath := filepath.Join(globalStorageDir, "state.vscdb")
	if _, err := os.Stat(dbPath); err == nil {
		if err := writeStateMachineIDs(dbPath, profile); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("检查 state.vscdb 失败: %w", err)
	}
	return nil
}

func writeStorageJSON(storagePath string, profile Profile) error {
	if err := os.MkdirAll(filepath.Dir(storagePath), 0700); err != nil {
		return fmt.Errorf("创建设备配置目录失败: %w", err)
	}
	doc := map[string]any{}
	data, err := os.ReadFile(storagePath)
	if err == nil {
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &doc); err != nil {
				return fmt.Errorf("解析 storage.json 失败: %w", err)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取 storage.json 失败: %w", err)
	}
	if doc == nil {
		doc = map[string]any{}
	}

	telemetry, ok := doc["telemetry"].(map[string]any)
	if !ok {
		telemetry = map[string]any{}
	}
	telemetry["machineId"] = profile.MachineID
	telemetry["macMachineId"] = profile.MacMachineID
	telemetry["devDeviceId"] = profile.DevDeviceID
	telemetry["sqmId"] = profile.SqmID
	doc["telemetry"] = telemetry

	// Keep flat keys compatible with clients that read them directly.
	doc["telemetry.machineId"] = profile.MachineID
	doc["telemetry.macMachineId"] = profile.MacMachineID
	doc["telemetry.devDeviceId"] = profile.DevDeviceID
	doc["telemetry.sqmId"] = profile.SqmID
	doc["storage.serviceMachineId"] = profile.DevDeviceID

	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 storage.json 失败: %w", err)
	}
	if err := atomicWriteFile(storagePath, append(encoded, '\n')); err != nil {
		return fmt.Errorf("写入 storage.json 失败: %w", err)
	}
	return nil
}

func writeStateMachineIDs(dbPath string, profile Profile) error {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(2000)")
	if err != nil {
		return fmt.Errorf("打开 state.vscdb 失败: %w", err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("开启 state.vscdb 事务失败: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS ItemTable (key TEXT PRIMARY KEY, value TEXT)"); err != nil {
		return fmt.Errorf("初始化 ItemTable 失败: %w", err)
	}
	for key, value := range map[string]string{
		"storage.serviceMachineId":   profile.DevDeviceID,
		"telemetry.serviceMachineId": profile.MacMachineID,
	} {
		if _, err := tx.Exec("INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)", key, value); err != nil {
			return fmt.Errorf("写入 state.vscdb 失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交 state.vscdb 失败: %w", err)
	}
	return nil
}

func atomicWriteFile(targetPath string, data []byte) error {
	dir := filepath.Dir(targetPath)
	tmp, err := os.CreateTemp(dir, ".storage.json.*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, targetPath)
}
