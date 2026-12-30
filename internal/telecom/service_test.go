package telecom

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"
)

type memoryCredStore struct {
	mu   sync.Mutex
	data map[string]*cred.TelecomCredentialPayload
}

func newMemoryCredStore() *memoryCredStore {
	return &memoryCredStore{data: map[string]*cred.TelecomCredentialPayload{}}
}

func (m *memoryCredStore) Read(accountID string) (*cred.TelecomCredentialPayload, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.data[accountID]
	if !ok {
		return nil, cred.ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (m *memoryCredStore) Write(accountID string, payload *cred.TelecomCredentialPayload) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *payload
	m.data[accountID] = &cp
	return nil
}

func (m *memoryCredStore) Delete(accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.data[accountID]; !ok {
		return cred.ErrNotFound
	}
	delete(m.data, accountID)
	return nil
}

type fakeBroadnetAdapter struct {
	mu          sync.Mutex
	smsCalls    int
	fetchCalls  int
	expireSID   string
	nextSID     string
	remainingGB float64
}

func (f *fakeBroadnetAdapter) Info() CarrierInfo {
	return CarrierInfo{
		ID:        CarrierBroadnet,
		Name:      "中国广电",
		ShortName: "广电",
		Supported: true,
		AuthType:  "sms",
	}
}

func (f *fakeBroadnetAdapter) RequestSMS(_ context.Context, _ string) error {
	f.mu.Lock()
	f.smsCalls++
	f.mu.Unlock()
	return nil
}

func (f *fakeBroadnetAdapter) LoginSMS(_ context.Context, _ string, code string) (*cred.TelecomCredentialPayload, error) {
	if code != "123456" {
		return nil, ErrInvalidCode
	}
	f.mu.Lock()
	sid := f.nextSID
	if sid == "" {
		sid = "sid-fresh"
	}
	f.mu.Unlock()
	return &cred.TelecomCredentialPayload{Carrier: CarrierBroadnet, SessionID: sid}, nil
}

func (f *fakeBroadnetAdapter) FetchUsage(
	_ context.Context,
	_ string,
	payload *cred.TelecomCredentialPayload,
	_ bool,
	_ bool,
) (*storage.TelecomUsageSnapshot, error) {
	f.mu.Lock()
	f.fetchCalls++
	expireSID := f.expireSID
	rem := f.remainingGB
	f.mu.Unlock()

	if payload.SessionID == expireSID {
		return nil, ErrAuthExpired
	}
	total := 100.0
	used := total - rem
	return &storage.TelecomUsageSnapshot{
		PackageName:      "测试套餐",
		DataRemainingGiB: &rem,
		DataTotalGiB:     &total,
		DataUsedGiB:      &used,
		Unavailable:      []string{},
		LastRefreshedAt:  "2026-12-29T08:00:00Z",
	}, nil
}

func TestTelecomServiceLifecycleAndCooldown(t *testing.T) {
	sm, err := storage.NewStorageManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewStorageManager: %v", err)
	}
	creds := newMemoryCredStore()
	fake := &fakeBroadnetAdapter{nextSID: "sid-1", remainingGB: 64.0}
	svc := NewService(sm, creds, fake)

	currentTime := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return currentTime }

	// Only carriers with an SMS login flow should record SMS cooldowns.
	carriers := svc.ListCarriers()
	if len(carriers) != 4 {
		t.Fatalf("expected 4 carriers, got %d", len(carriers))
	}
	for i, mode := range []string{"sms", "sms_password_token", "sms_cookie", "sms_cookie"} {
		if carriers[i].ID != DefaultCarrierOrder[i] || !carriers[i].Supported || carriers[i].AuthType != mode {
			t.Fatalf("unexpected carrier: %+v", carriers[i])
		}
	}
	if _, ok := svc.adapters[CarrierTelecom].(smsAdapter); !ok {
		t.Fatal("expected China Telecom to support SMS login")
	}

	// SMS request + 60s cooldown enforcement.
	res, err := svc.RequestSMSCode(CarrierBroadnet, "19200001111")
	if err != nil {
		t.Fatalf("RequestSMSCode: %v", err)
	}
	if res.CooldownSeconds != SMSCooldownSeconds || res.PhoneMasked != "192****1111" {
		t.Fatalf("unexpected sms result: %+v", res)
	}
	if _, err := svc.RequestSMSCode(CarrierBroadnet, "19200001111"); err == nil || !strings.Contains(err.Error(), "[SMS_COOLDOWN]") {
		t.Fatalf("expected cooldown rejection, got %v", err)
	}
	if rem := svc.GetSMSCooldownRemaining(CarrierBroadnet, "19200001111"); rem != 60 {
		t.Fatalf("expected 60s remaining, got %d", rem)
	}

	// Advance past cooldown and request again for second number.
	currentTime = currentTime.Add(61 * time.Second)
	if _, err := svc.RequestSMSCode(CarrierBroadnet, "19200001111"); err != nil {
		t.Fatalf("RequestSMSCode after cooldown: %v", err)
	}

	// Login multi-phone accounts.
	acc1, err := svc.LoginWithSMS(CarrierBroadnet, "主力卡", "19200001111", "123456", "")
	if err != nil {
		t.Fatalf("LoginWithSMS acc1: %v", err)
	}
	if acc1.Name != "主力卡" || acc1.PhoneMasked != "192****1111" || acc1.Usage.DataRemainingGiB == nil || *acc1.Usage.DataRemainingGiB != 64.0 {
		t.Fatalf("unexpected acc1: %+v", acc1)
	}

	// Duplicate phone must be rejected.
	if _, err := svc.LoginWithSMS(CarrierBroadnet, "重复卡", "19200001111", "123456", ""); err == nil || !strings.Contains(err.Error(), "[DUPLICATE_PHONE]") {
		t.Fatalf("expected DUPLICATE_PHONE, got %v", err)
	}

	// Add second phone.
	fake.nextSID = "sid-2"
	fake.remainingGB = 30.0
	acc2, err := svc.LoginWithSMS(CarrierBroadnet, "", "19200002222", "123456", "")
	if err != nil {
		t.Fatalf("LoginWithSMS acc2: %v", err)
	}
	if acc2.Name != "中国广电号码 1" {
		t.Fatalf("unexpected default name for acc2: %s", acc2.Name)
	}

	// Rename acc2.
	renamed, err := svc.UpdateAccountName(acc2.ID, "副卡")
	if err != nil || renamed.Name != "副卡" {
		t.Fatalf("UpdateAccountName failed: %+v, err=%v", renamed, err)
	}

	// Expire acc1 session and verify RefreshAccount marks AuthInvalid.
	fake.expireSID = "sid-1"
	if _, err := svc.RefreshAccount(acc1.ID); err == nil || !strings.Contains(err.Error(), "[AUTH_EXPIRED]") {
		t.Fatalf("expected AUTH_EXPIRED, got %v", err)
	}

	// Background refresh with skipExpired=true must skip acc1 and only refresh acc2.
	fake.fetchCalls = 0
	fake.remainingGB = 25.0
	batch, err := svc.RefreshAllAccounts("", true, nil)
	if err != nil {
		t.Fatalf("RefreshAllAccounts(skipExpired=true): %v", err)
	}
	if len(batch) != 1 || batch[0].AccountID != acc2.ID || !batch[0].Success {
		t.Fatalf("expected only acc2 refreshed, got %+v", batch)
	}
	if fake.fetchCalls != 1 {
		t.Fatalf("expected exactly 1 upstream fetch call, got %d", fake.fetchCalls)
	}

	// Re-authenticate acc1 keeping its original ID and name.
	fake.nextSID = "sid-1-renewed"
	fake.remainingGB = 50.0
	reauthed, err := svc.LoginWithSMS(CarrierBroadnet, "", "19200001111", "123456", acc1.ID)
	if err != nil {
		t.Fatalf("reauth acc1: %v", err)
	}
	if reauthed.ID != acc1.ID || reauthed.Name != "主力卡" || reauthed.Usage.AuthInvalid {
		t.Fatalf("unexpected reauthed acc1: %+v", reauthed)
	}

	// Delete acc2 and verify credential removed.
	if err := svc.DeleteAccount(acc2.ID); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if _, err := creds.Read(acc2.ID); !errors.Is(err, cred.ErrNotFound) {
		t.Fatalf("expected deleted credential to be gone, got %v", err)
	}
}
