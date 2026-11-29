package minimax

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memCredStore struct {
	mu    sync.Mutex
	items map[string]cred.MiniMaxCredentialPayload
}

func newMemCredStore() *memCredStore {
	return &memCredStore{items: make(map[string]cred.MiniMaxCredentialPayload)}
}

func (m *memCredStore) Read(accountID string) (*cred.MiniMaxCredentialPayload, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.items[accountID]
	if !ok {
		return nil, cred.ErrNotFound
	}
	cp := v
	return &cp, nil
}

func (m *memCredStore) Write(accountID string, payload *cred.MiniMaxCredentialPayload) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[accountID] = *payload
	return nil
}

func (m *memCredStore) Delete(accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.items[accountID]; !ok {
		return cred.ErrNotFound
	}
	delete(m.items, accountID)
	return nil
}

const quotaBodyOK = `{"base_resp":{"status_code":0,"status_msg":"success"},"model_remains":[
	{"model_name":"MiniMax-M*","end_time":1776373200000,
	 "current_interval_total_count":1500,"current_interval_usage_count":228,"current_interval_status":1,
	 "current_weekly_total_count":700,"current_weekly_usage_count":100,"current_weekly_status":1,
	 "weekly_end_time":1776614400000,"weekly_boost_permille":1500}
]}`

// quotaServer accepts a fixed set of M Plan keys and counts how often each is queried.
type quotaServer struct {
	mu    sync.Mutex
	valid map[string]bool
	calls map[string]int
}

func newQuotaServer(t *testing.T, keys ...string) (*quotaServer, *httptest.Server) {
	t.Helper()
	qs := &quotaServer{valid: make(map[string]bool), calls: make(map[string]int)}
	for _, k := range keys {
		qs.valid[k] = true
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := ""
		if auth := r.Header.Get("Authorization"); len(auth) > 7 {
			key = auth[7:]
		}
		qs.mu.Lock()
		qs.calls[key]++
		ok := qs.valid[key]
		qs.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"base_resp":{"status_code":1004,"status_msg":"login fail"}}`))
			return
		}
		_, _ = w.Write([]byte(quotaBodyOK))
	}))
	t.Cleanup(srv.Close)
	return qs, srv
}

func (qs *quotaServer) callCount(key string) int {
	qs.mu.Lock()
	defer qs.mu.Unlock()
	return qs.calls[key]
}

func (qs *quotaServer) revoke(key string) {
	qs.mu.Lock()
	defer qs.mu.Unlock()
	delete(qs.valid, key)
}

func (qs *quotaServer) allow(key string) {
	qs.mu.Lock()
	defer qs.mu.Unlock()
	qs.valid[key] = true
}

func newTestService(t *testing.T, srv *httptest.Server) (*Service, *memCredStore, string) {
	t.Helper()
	dir := t.TempDir()
	sm, err := storage.NewStorageManager(dir)
	require.NoError(t, err)

	client := NewClient(srv.Client())
	client.baseURL = srv.URL
	client.now = func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC) }

	creds := newMemCredStore()
	return NewService(sm, client, creds), creds, dir
}

func TestService_AddUpdateRefreshDeleteLifecycle(t *testing.T) {
	const (
		mPlanKey = "sk" + "-cp-" + "abcdef" + "123456"
		newKey   = "sk" + "-cp-" + "bbbb" + "5678"
		paygKey  = "sk" + "-api-" + "payg" + "0001"
	)
	qs, srv := newQuotaServer(t, mPlanKey)
	svc, creds, dir := newTestService(t, srv)

	// 1. Invalid region is rejected before any network call.
	_, err := svc.AddAccount("坏区域", mPlanKey, "mars")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[INVALID_INPUT]")
	assert.Zero(t, qs.callCount(mPlanKey))

	// 2. Add a valid M Plan key (also strips an accidental "Bearer " prefix).
	acc1, err := svc.AddAccount("", "Bearer "+mPlanKey, "global")
	require.NoError(t, err)
	assert.Equal(t, "MiniMax 账号 1", acc1.Name)
	assert.Equal(t, "sk-cp-a...3456", acc1.KeyPreview)
	assert.Equal(t, RegionGlobal, acc1.Region)
	assert.Equal(t, "MiniMax-M*", acc1.Quota.ModelName)
	assert.Equal(t, 1500, acc1.Quota.Interval.TotalCount)
	assert.Equal(t, 228, acc1.Quota.Interval.RemainingCount)
	assert.Equal(t, 700, acc1.Quota.Weekly.TotalCount)
	assert.Equal(t, 1500, acc1.Quota.WeeklyBoostPermille)
	assert.False(t, acc1.Quota.NotSubscribed)

	// The raw API key must never reach TOML.
	tomlBytes, err := os.ReadFile(filepath.Join(dir, storage.MiniMaxAccountsFileName))
	require.NoError(t, err)
	assert.NotContains(t, string(tomlBytes), mPlanKey)
	assert.Contains(t, string(tomlBytes), "sk-cp-a...3456")

	// 3. Duplicate key rejected.
	_, err = svc.AddAccount("重复", mPlanKey, "global")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[DUPLICATE_KEY]")

	// 4. Pay-as-you-go key is stored without any quota request.
	acc2, err := svc.AddAccount("按量付费", paygKey, "china")
	require.NoError(t, err)
	assert.True(t, acc2.Quota.NotSubscribed)
	assert.Equal(t, 0, qs.callCount(paygKey))
	assert.Equal(t, "sk-api-...0001", acc2.KeyPreview)

	// 5. Rename only: region is preserved, no fetch happens.
	renamed, err := svc.UpdateAccount(acc1.ID, "主力订阅", "", "")
	require.NoError(t, err)
	assert.Equal(t, "主力订阅", renamed.Name)
	assert.Equal(t, RegionGlobal, renamed.Region)
	assert.Equal(t, 1, qs.callCount(mPlanKey))

	// 6. Region switch without a key change.
	moved, err := svc.UpdateAccount(acc1.ID, "", "", "china")
	require.NoError(t, err)
	assert.Equal(t, RegionChina, moved.Region)
	assert.Equal(t, 1, qs.callCount(mPlanKey))

	// 7. Revoked key marks the account as auth invalid while keeping the last snapshot.
	qs.revoke(mPlanKey)
	_, err = svc.RefreshAccount(acc1.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[AUTH_INVALID]")

	list, err := svc.ListAccounts()
	require.NoError(t, err)
	require.Len(t, list, 2)
	var refreshed AccountDisplay
	for _, a := range list {
		if a.ID == acc1.ID {
			refreshed = a
		}
	}
	assert.True(t, refreshed.Quota.AuthInvalid)
	require.NotEmpty(t, refreshed.Quota.ErrorMessage)
	assert.Equal(t, 1500, refreshed.Quota.Interval.TotalCount)

	// 8. Replacing the key validates it and clears the failure state.
	qs.allow(newKey)
	replaced, err := svc.UpdateAccount(acc1.ID, "", newKey, "")
	require.NoError(t, err)
	assert.Equal(t, "sk-cp-b...5678", replaced.KeyPreview)
	assert.False(t, replaced.Quota.AuthInvalid)
	assert.Empty(t, replaced.Quota.ErrorMessage)
	assert.Equal(t, 1, qs.callCount(newKey))

	// 9. Refreshing a pay-as-you-go account never hits the network.
	_, err = svc.RefreshAccount(acc2.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, qs.callCount(paygKey))

	// 10. Batch refresh reports both accounts and skips the pay-as-you-go one.
	var progress int
	results, err := svc.RefreshAllAccounts(func(item BatchRefreshResult) {
		progress++
	})
	require.NoError(t, err)
	assert.Equal(t, 2, progress)
	require.Len(t, results, 2)
	for _, r := range results {
		assert.True(t, r.Success, "unexpected failure for %s: %s", r.Label, r.Error)
	}
	assert.Equal(t, 0, qs.callCount(paygKey))

	// 11. Delete removes record and credential.
	require.NoError(t, svc.DeleteAccount(acc1.ID))
	list, err = svc.ListAccounts()
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, acc2.ID, list[0].ID)
	_, credErr := creds.Read(acc1.ID)
	assert.ErrorIs(t, credErr, cred.ErrNotFound)
}

func TestService_AddAccountRejectsMissingPrimaryModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"base_resp":{"status_code":0},"model_remains":[{"model_name":"speech-hd","current_interval_total_count":10}]}`))
	}))
	t.Cleanup(srv.Close)

	svc, _, _ := newTestService(t, srv)
	_, err := svc.AddAccount("", "sk-cp-nomodel", "global")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[MINIMAX_QUOTA_ERROR]")
	assert.Contains(t, err.Error(), "speech-hd")
}

func TestService_AddAccountRejectsEmptyKey(t *testing.T) {
	_, srv := newQuotaServer(t)
	svc, _, _ := newTestService(t, srv)

	_, err := svc.AddAccount("空", "   ", "global")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[INVALID_INPUT]")
}

func TestService_UpdateAccountRequiresSomething(t *testing.T) {
	_, srv := newQuotaServer(t)
	svc, _, _ := newTestService(t, srv)

	_, err := svc.UpdateAccount("missing", "", "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[INVALID_INPUT]")

	_, err = svc.UpdateAccount("missing", "name", "", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[NOT_FOUND]")
}

func TestMaskAPIKey(t *testing.T) {
	assert.Equal(t, "sk-cp-a...3456", MaskAPIKey("sk-cp-abcdef123456"))
	assert.Equal(t, "sk-api-...0001", MaskAPIKey("sk-api-payg0001"))
	assert.Equal(t, "abcd...ijkl", MaskAPIKey("abcdefghijkl"))
	assert.Equal(t, "ab...ef", MaskAPIKey("abcdef"))
	assert.Equal(t, "****", MaskAPIKey("1234"))
	assert.Equal(t, "", MaskAPIKey("   "))
}
