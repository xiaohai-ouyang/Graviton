package storage

import (
	"fmt"
	"os"
	"path/filepath"

	toml "github.com/pelletier/go-toml/v2"
)

const MiniMaxAccountsFileName = "minimax_accounts.toml"

// MiniMaxQuotaWindow represents one MiniMax M Plan quota window (5-hour interval or weekly).
// HasCounts is false when the server counts could not be interpreted unambiguously, in which
// case the UI shows an em dash instead of guessing a remaining amount.
type MiniMaxQuotaWindow struct {
	TotalCount       int     `toml:"total_count" json:"totalCount"`
	UsedCount        int     `toml:"used_count" json:"usedCount"`
	RemainingCount   int     `toml:"remaining_count" json:"remainingCount"`
	RemainingPercent float64 `toml:"remaining_percent" json:"remainingPercent"`
	HasCounts        bool    `toml:"has_counts" json:"hasCounts"`
	Status           int     `toml:"status,omitempty" json:"status,omitempty"`
	ResetAt          string  `toml:"reset_at,omitempty" json:"resetAt,omitempty"`
}

// MiniMaxQuotaSnapshot stores the persisted M Plan quota snapshot for a MiniMax account.
// Only the primary model's two windows are kept (see minimax.Client.FetchQuota).
type MiniMaxQuotaSnapshot struct {
	ModelName           string             `toml:"model_name,omitempty" json:"modelName,omitempty"`
	Interval            MiniMaxQuotaWindow `toml:"interval" json:"interval"`
	Weekly              MiniMaxQuotaWindow `toml:"weekly" json:"weekly"`
	WeeklyBoostPermille int                `toml:"weekly_boost_permille,omitempty" json:"weeklyBoostPermille,omitempty"`
	NotInPlan           bool               `toml:"not_in_plan" json:"notInPlan"`
	AuthInvalid         bool               `toml:"auth_invalid" json:"authInvalid"`
	NotSubscribed       bool               `toml:"not_subscribed" json:"notSubscribed"`
	LastRefreshedAt     string             `toml:"last_refreshed_at" json:"lastRefreshedAt"`
	ErrorMessage        string             `toml:"error_message,omitempty" json:"errorMessage,omitempty"`
}

// MiniMaxAccountRecord represents a sanitized MiniMax account entry persisted in TOML.
// The raw API key is never stored here; it lives exclusively in Windows Credential Manager.
type MiniMaxAccountRecord struct {
	ID             string               `toml:"id" json:"id"`
	Name           string               `toml:"name" json:"name"`
	KeyPreview     string               `toml:"key_preview" json:"keyPreview"`
	KeyFingerprint string               `toml:"key_fingerprint,omitempty" json:"-"`
	Region         string               `toml:"region" json:"region"`
	CreatedAt      string               `toml:"created_at" json:"createdAt"`
	Quota          MiniMaxQuotaSnapshot `toml:"quota" json:"quota"`
}

// MiniMaxAccountsFile represents the TOML schema of minimax_accounts.toml.
type MiniMaxAccountsFile struct {
	FormatVersion int                    `toml:"format_version"`
	Accounts      []MiniMaxAccountRecord `toml:"accounts"`
}

func (sm *StorageManager) miniMaxAccountsPath() string {
	return filepath.Join(sm.baseDir, MiniMaxAccountsFileName)
}

// LoadMiniMaxAccounts loads minimax_accounts.toml, backing up corrupt or newer-version files.
func (sm *StorageManager) LoadMiniMaxAccounts() ([]MiniMaxAccountRecord, string, error) {
	p := sm.miniMaxAccountsPath()
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return []MiniMaxAccountRecord{}, "", nil
		}
		return nil, "", fmt.Errorf("failed to read minimax accounts file: %w", err)
	}

	var af MiniMaxAccountsFile
	if err := toml.Unmarshal(data, &af); err != nil {
		backupPath := sm.backupCorruptFile(p)
		report := fmt.Sprintf("minimax_accounts.toml is corrupted (%v); backed up to %s", err, filepath.Base(backupPath))
		return []MiniMaxAccountRecord{}, report, nil
	}

	if af.FormatVersion > CurrentFormatVersion {
		backupPath := sm.backupCorruptFile(p)
		report := fmt.Sprintf("minimax_accounts.toml format version %d > current supported %d; backed up to %s", af.FormatVersion, CurrentFormatVersion, filepath.Base(backupPath))
		return []MiniMaxAccountRecord{}, report, nil
	}

	if af.Accounts == nil {
		af.Accounts = []MiniMaxAccountRecord{}
	}
	return af.Accounts, "", nil
}

// SaveMiniMaxAccounts atomically saves MiniMax account records to minimax_accounts.toml.
func (sm *StorageManager) SaveMiniMaxAccounts(accounts []MiniMaxAccountRecord) error {
	af := MiniMaxAccountsFile{
		FormatVersion: CurrentFormatVersion,
		Accounts:      accounts,
	}
	if af.Accounts == nil {
		af.Accounts = []MiniMaxAccountRecord{}
	}

	data, err := toml.Marshal(af)
	if err != nil {
		return fmt.Errorf("failed to marshal minimax accounts to TOML: %w", err)
	}

	return sm.atomicWrite(sm.miniMaxAccountsPath(), data)
}
