package storage

import (
	"fmt"
	"os"
	"path/filepath"

	toml "github.com/pelletier/go-toml/v2"
)

const TelecomAccountsFileName = "telecom_accounts.toml"

// TelecomBillSummary holds optional monthly billing summary amounts in CNY.
type TelecomBillSummary struct {
	CashBalance    *float64 `toml:"cash_balance,omitempty" json:"cashBalance,omitempty"`
	MonthlySpend   *float64 `toml:"monthly_spend,omitempty" json:"monthlySpend,omitempty"`
	MonthlyPayment *float64 `toml:"monthly_payment,omitempty" json:"monthlyPayment,omitempty"`
}

// TelecomAllowance represents one server-labelled allowance package (data, voice, or SMS).
// Packages may overlap on carrier backends and are preserved individually without merging.
type TelecomAllowance struct {
	Kind       string   `toml:"kind" json:"kind"`
	Name       string   `toml:"name" json:"name"`
	Category   string   `toml:"category" json:"category"`
	Total      *float64 `toml:"total,omitempty" json:"total,omitempty"`
	Used       *float64 `toml:"used,omitempty" json:"used,omitempty"`
	Remaining  *float64 `toml:"remaining,omitempty" json:"remaining,omitempty"`
	Unit       string   `toml:"unit" json:"unit"`
	ValidUntil string   `toml:"valid_until,omitempty" json:"validUntil,omitempty"`
}

// TelecomResourceSummary holds itemized allowance packages and rollover data balance.
type TelecomResourceSummary struct {
	Allowances           []TelecomAllowance `toml:"allowances" json:"allowances"`
	RolloverRemainingGiB *float64           `toml:"rollover_remaining_gib,omitempty" json:"rolloverRemainingGiB,omitempty"`
}

// TelecomUsageSnapshot stores the latest usage snapshot for a telecom phone account.
type TelecomUsageSnapshot struct {
	PackageName      string                  `toml:"package_name,omitempty" json:"packageName,omitempty"`
	DataRemainingGiB *float64                `toml:"data_remaining_gib,omitempty" json:"dataRemainingGiB,omitempty"`
	DataTotalGiB     *float64                `toml:"data_total_gib,omitempty" json:"dataTotalGiB,omitempty"`
	DataUsedGiB      *float64                `toml:"data_used_gib,omitempty" json:"dataUsedGiB,omitempty"`
	VoiceRemaining   *float64                `toml:"voice_remaining,omitempty" json:"voiceRemaining,omitempty"`
	VoiceTotal       *float64                `toml:"voice_total,omitempty" json:"voiceTotal,omitempty"`
	VoiceUsed        *float64                `toml:"voice_used,omitempty" json:"voiceUsed,omitempty"`
	BalanceCNY       *float64                `toml:"balance_cny,omitempty" json:"balanceCNY,omitempty"`
	ActivatedOn      string                  `toml:"activated_on,omitempty" json:"activatedOn,omitempty"`
	CustomerStars    *int                    `toml:"customer_stars,omitempty" json:"customerStars,omitempty"`
	Bill             *TelecomBillSummary     `toml:"bill,omitempty" json:"bill,omitempty"`
	Resources        *TelecomResourceSummary `toml:"resources,omitempty" json:"resources,omitempty"`
	Unavailable      []string                `toml:"unavailable,omitempty" json:"unavailable,omitempty"`
	AuthInvalid      bool                    `toml:"auth_invalid" json:"authInvalid"`
	LastRefreshedAt  string                  `toml:"last_refreshed_at,omitempty" json:"lastRefreshedAt,omitempty"`
	ErrorMessage     string                  `toml:"error_message,omitempty" json:"errorMessage,omitempty"`
}

// TelecomAccountRecord represents a sanitized carrier phone record persisted in TOML.
// Session secrets live exclusively in Windows Credential Manager.
type TelecomAccountRecord struct {
	ID          string               `toml:"id" json:"id"`
	Carrier     string               `toml:"carrier" json:"carrier"`
	Name        string               `toml:"name" json:"name"`
	Phone       string               `toml:"phone" json:"phone"`
	PhoneMasked string               `toml:"phone_masked" json:"phoneMasked"`
	CreatedAt   string               `toml:"created_at" json:"createdAt"`
	Usage       TelecomUsageSnapshot `toml:"usage" json:"usage"`
}

// TelecomAccountsFile represents the TOML schema of telecom_accounts.toml.
type TelecomAccountsFile struct {
	FormatVersion int                    `toml:"format_version"`
	Accounts      []TelecomAccountRecord `toml:"accounts"`
	SMSCooldowns  map[string]int64       `toml:"sms_cooldowns,omitempty"`
}

func (sm *StorageManager) telecomAccountsPath() string {
	return filepath.Join(sm.baseDir, TelecomAccountsFileName)
}

// LoadTelecomState loads telecom_accounts.toml, backing up corrupt or newer-version files.
func (sm *StorageManager) LoadTelecomState() (*TelecomAccountsFile, string, error) {
	p := sm.telecomAccountsPath()
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return &TelecomAccountsFile{
				FormatVersion: CurrentFormatVersion,
				Accounts:      []TelecomAccountRecord{},
				SMSCooldowns:  map[string]int64{},
			}, "", nil
		}
		return nil, "", fmt.Errorf("failed to read telecom accounts file: %w", err)
	}

	var tf TelecomAccountsFile
	if err := toml.Unmarshal(data, &tf); err != nil {
		backupPath := sm.backupCorruptFile(p)
		report := fmt.Sprintf("telecom_accounts.toml is corrupted (%v); backed up to %s", err, filepath.Base(backupPath))
		return &TelecomAccountsFile{
			FormatVersion: CurrentFormatVersion,
			Accounts:      []TelecomAccountRecord{},
			SMSCooldowns:  map[string]int64{},
		}, report, nil
	}

	if tf.FormatVersion > CurrentFormatVersion {
		backupPath := sm.backupCorruptFile(p)
		report := fmt.Sprintf("telecom_accounts.toml format version %d > current supported %d; backed up to %s", tf.FormatVersion, CurrentFormatVersion, filepath.Base(backupPath))
		return &TelecomAccountsFile{
			FormatVersion: CurrentFormatVersion,
			Accounts:      []TelecomAccountRecord{},
			SMSCooldowns:  map[string]int64{},
		}, report, nil
	}

	if tf.Accounts == nil {
		tf.Accounts = []TelecomAccountRecord{}
	}
	if tf.SMSCooldowns == nil {
		tf.SMSCooldowns = map[string]int64{}
	}
	for i := range tf.Accounts {
		if tf.Accounts[i].Usage.Unavailable == nil {
			tf.Accounts[i].Usage.Unavailable = []string{}
		}
		if tf.Accounts[i].Usage.Resources != nil && tf.Accounts[i].Usage.Resources.Allowances == nil {
			tf.Accounts[i].Usage.Resources.Allowances = []TelecomAllowance{}
		}
	}
	return &tf, "", nil
}

// SaveTelecomState atomically saves telecom account records and SMS cooldowns to telecom_accounts.toml.
func (sm *StorageManager) SaveTelecomState(tf *TelecomAccountsFile) error {
	out := TelecomAccountsFile{
		FormatVersion: CurrentFormatVersion,
		Accounts:      []TelecomAccountRecord{},
		SMSCooldowns:  map[string]int64{},
	}
	if tf != nil {
		if tf.Accounts != nil {
			out.Accounts = tf.Accounts
		}
		if tf.SMSCooldowns != nil {
			out.SMSCooldowns = tf.SMSCooldowns
		}
	}

	data, err := toml.Marshal(out)
	if err != nil {
		return fmt.Errorf("failed to marshal telecom accounts to TOML: %w", err)
	}

	return sm.atomicWrite(sm.telecomAccountsPath(), data)
}
