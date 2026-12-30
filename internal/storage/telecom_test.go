package storage

import (
	"testing"
)

func TestTelecomStateRoundTrip(t *testing.T) {
	sm, err := NewStorageManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewStorageManager: %v", err)
	}

	rem := 42.5
	total := 100.0
	used := 57.5
	zero := 0.0
	bal := 88.25
	stars := 4

	state := &TelecomAccountsFile{
		Accounts: []TelecomAccountRecord{
			{
				ID:          "acc-1",
				Carrier:     "broadnet",
				Name:        "主力广电卡",
				Phone:       "19200001234",
				PhoneMasked: "192****1234",
				CreatedAt:   "2026-12-29T08:00:00Z",
				Usage: TelecomUsageSnapshot{
					PackageName:      "广电福兔卡",
					DataRemainingGiB: &rem,
					DataTotalGiB:     &total,
					DataUsedGiB:      &used,
					VoiceRemaining:   &zero,
					BalanceCNY:       &bal,
					ActivatedOn:      "2024-06-01",
					CustomerStars:    &stars,
					Bill: &TelecomBillSummary{
						CashBalance:    &bal,
						MonthlySpend:   &used,
						MonthlyPayment: &zero,
					},
					Resources: &TelecomResourceSummary{
						RolloverRemainingGiB: &zero,
						Allowances: []TelecomAllowance{
							{
								Kind:       "data",
								Name:       "国内通用流量",
								Category:   "通用",
								Total:      &total,
								Used:       &used,
								Remaining:  &rem,
								Unit:       "GiB",
								ValidUntil: "2026-12-31",
							},
						},
					},
					Unavailable:     []string{},
					LastRefreshedAt: "2026-12-29T08:01:00Z",
				},
			},
		},
		SMSCooldowns: map[string]int64{
			"broadnet:19200001234": 1798531200,
		},
	}

	if err := sm.SaveTelecomState(state); err != nil {
		t.Fatalf("SaveTelecomState: %v", err)
	}

	loaded, report, err := sm.LoadTelecomState()
	if err != nil {
		t.Fatalf("LoadTelecomState: %v", err)
	}
	if report != "" {
		t.Fatalf("unexpected backup report: %s", report)
	}
	if len(loaded.Accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(loaded.Accounts))
	}

	acc := loaded.Accounts[0]
	if acc.ID != "acc-1" || acc.Carrier != "broadnet" || acc.Phone != "19200001234" {
		t.Fatalf("unexpected account metadata: %+v", acc)
	}
	if acc.Usage.DataRemainingGiB == nil || *acc.Usage.DataRemainingGiB != 42.5 {
		t.Fatalf("unexpected remaining data: %v", acc.Usage.DataRemainingGiB)
	}
	if acc.Usage.VoiceRemaining == nil || *acc.Usage.VoiceRemaining != 0 {
		t.Fatalf("explicit zero voice must be preserved, got %v", acc.Usage.VoiceRemaining)
	}
	if acc.Usage.VoiceTotal != nil {
		t.Fatalf("missing voice total must stay nil, got %v", *acc.Usage.VoiceTotal)
	}
	if acc.Usage.CustomerStars == nil || *acc.Usage.CustomerStars != 4 {
		t.Fatalf("unexpected customer stars: %v", acc.Usage.CustomerStars)
	}
	if acc.Usage.Resources == nil || len(acc.Usage.Resources.Allowances) != 1 {
		t.Fatalf("unexpected resources: %+v", acc.Usage.Resources)
	}
	if loaded.SMSCooldowns["broadnet:19200001234"] != 1798531200 {
		t.Fatalf("unexpected cooldown: %+v", loaded.SMSCooldowns)
	}
}
