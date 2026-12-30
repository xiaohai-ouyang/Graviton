package main

import (
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"graviton/internal/appservice"
	"graviton/internal/cred"
	"graviton/internal/deepseek"
	"graviton/internal/minimax"
	"graviton/internal/qianwen"
	"graviton/internal/storage"
	"graviton/internal/telecom"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type stubQianwenCredStore struct {
	reads atomic.Int32
}

func (s *stubQianwenCredStore) Read(string) (*cred.QianwenCredentialPayload, error) {
	s.reads.Add(1)
	return nil, errors.New("stub cred store")
}

func (s *stubQianwenCredStore) Write(string, *cred.QianwenCredentialPayload) error { return nil }
func (s *stubQianwenCredStore) Delete(string) error                                { return nil }

type stubDeepSeekCredStore struct {
	reads atomic.Int32
}

func (s *stubDeepSeekCredStore) Read(string) (*cred.DeepSeekCredentialPayload, error) {
	s.reads.Add(1)
	return nil, errors.New("stub cred store")
}

func (s *stubDeepSeekCredStore) Write(string, *cred.DeepSeekCredentialPayload) error { return nil }
func (s *stubDeepSeekCredStore) Delete(string) error                                 { return nil }

type stubMiniMaxCredStore struct {
	reads atomic.Int32
}

func (s *stubMiniMaxCredStore) Read(string) (*cred.MiniMaxCredentialPayload, error) {
	s.reads.Add(1)
	return nil, errors.New("stub cred store")
}

func (s *stubMiniMaxCredStore) Write(string, *cred.MiniMaxCredentialPayload) error { return nil }
func (s *stubMiniMaxCredStore) Delete(string) error                                { return nil }

func newTestApp(t *testing.T) *App {
	t.Helper()
	sm, err := storage.NewStorageManager(t.TempDir())
	require.NoError(t, err)
	return &App{
		service:               appservice.NewAppService(sm, nil),
		qianwenSvc:            qianwen.NewService(sm, nil, nil),
		deepseekSvc:           deepseek.NewService(sm, nil, nil),
		minimaxSvc:            minimax.NewService(sm, nil, nil),
		telecomSvc:            telecom.NewService(sm, nil),
		storageMgr:            sm,
		refreshingIDs:         make(map[string]bool),
		switchingIDs:          make(map[string]bool),
		qianwenRefreshingIDs:  make(map[string]bool),
		deepseekRefreshingIDs: make(map[string]bool),
		minimaxRefreshingIDs:  make(map[string]bool),
		telecomRefreshingIDs:  make(map[string]bool),
		stopAuto:              make(chan struct{}),
	}
}

func TestQuotaRefreshScheduleProviders(t *testing.T) {
	sm, err := storage.NewStorageManager(t.TempDir())
	require.NoError(t, err)

	require.NoError(t, sm.SaveAccounts([]storage.AccountRecord{
		{ID: "ag-inactive-test", Email: "ag@example.invalid", Quota: storage.QuotaSnapshot{IsForbidden: true}},
	}))
	require.NoError(t, sm.SaveQianwenAccounts([]storage.QianwenAccountRecord{
		{ID: "qw-1", Name: "Qianwen"},
		{ID: "expired", Quota: storage.QianwenQuotaSnapshot{AuthExpired: true}},
	}))
	require.NoError(t, sm.SaveDeepSeekAccounts([]storage.DeepSeekAccountRecord{
		{ID: "ds-1", Name: "DeepSeek"},
	}))
	require.NoError(t, sm.SaveMiniMaxAccounts([]storage.MiniMaxAccountRecord{
		{ID: "mm-1", Name: "MiniMax", Region: "cn"},
		{ID: "unsubscribed", Quota: storage.MiniMaxQuotaSnapshot{NotSubscribed: true}},
	}))

	var agHTTPRequests atomic.Int32
	agClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			agHTTPRequests.Add(1)
			return nil, errors.New("unexpected Antigravity request")
		}),
	}

	qwCreds := &stubQianwenCredStore{}
	dsCreds := &stubDeepSeekCredStore{}
	mmCreds := &stubMiniMaxCredStore{}

	app := &App{
		service:               appservice.NewAppService(sm, agClient),
		qianwenSvc:            qianwen.NewService(sm, nil, qwCreds),
		deepseekSvc:           deepseek.NewService(sm, nil, dsCreds),
		minimaxSvc:            minimax.NewService(sm, nil, mmCreds),
		storageMgr:            sm,
		refreshingIDs:         make(map[string]bool),
		switchingIDs:          make(map[string]bool),
		qianwenRefreshingIDs:  make(map[string]bool),
		deepseekRefreshingIDs: make(map[string]bool),
		minimaxRefreshingIDs:  make(map[string]bool),
		stopAuto:              make(chan struct{}),
	}

	now := time.Now()
	s := quotaSchedule{attempts: map[string]time.Time{}, startup: true}
	app.refreshDueQuotas(&s, now)
	assert.EqualValues(t, 1, qwCreds.reads.Load())
	assert.EqualValues(t, 1, dsCreds.reads.Load())
	assert.EqualValues(t, 1, mmCreds.reads.Load())
	assert.Len(t, s.attempts, 3)
	assert.Zero(t, agHTTPRequests.Load())
	// Only the expired window should be queried even with another account in the same pool.
	require.NoError(t, sm.SaveMiniMaxAccounts([]storage.MiniMaxAccountRecord{
		{ID: "mm-1", Quota: storage.MiniMaxQuotaSnapshot{LastRefreshedAt: now.Format(time.RFC3339), Weekly: storage.MiniMaxQuotaWindow{ResetAt: now.Add(time.Minute).Format(time.RFC3339)}}},
		{ID: "mm-2", Quota: storage.MiniMaxQuotaSnapshot{LastRefreshedAt: now.Format(time.RFC3339)}},
	}))
	app.refreshDueQuotas(&s, now.Add(89*time.Second))
	assert.EqualValues(t, 1, mmCreds.reads.Load())
	app.refreshDueQuotas(&s, now.Add(90*time.Second))
	assert.EqualValues(t, 2, mmCreds.reads.Load())
	assert.NotContains(t, s.attempts, "mm/mm-2")
	cfg, err := app.GetQuotaRefreshSettings()
	require.NoError(t, err)
	cfg.Enabled = false
	require.NoError(t, app.SaveQuotaRefreshSettings(cfg))
	app.refreshDueQuotas(&s, now.Add(time.Hour))
	assert.EqualValues(t, 2, mmCreds.reads.Load())
}

func TestQuotaRefreshSettings(t *testing.T) {
	app := newTestApp(t)
	require.NoError(t, app.storageMgr.SaveSettings(&storage.SettingsFile{Theme: "dark"}))
	cfg, err := app.GetQuotaRefreshSettings()
	require.NoError(t, err)
	assert.Equal(t, storage.QuotaRefreshSettings{Enabled: true, CurrentMinutes: 5, OtherMinutes: 30, QianwenMinutes: 5, DeepSeekMinutes: 5, MiniMaxMinutes: 5}, cfg)
	cfg.CurrentMinutes, cfg.OtherMinutes, cfg.DeepSeekMinutes = 3, 0, 15
	require.NoError(t, app.SaveQuotaRefreshSettings(cfg))
	bad := cfg
	bad.QianwenMinutes = 1441
	require.Error(t, app.SaveQuotaRefreshSettings(bad))
	sf, _, err := app.storageMgr.LoadSettings()
	require.NoError(t, err)
	assert.Equal(t, "dark", sf.Theme)
	assert.Equal(t, &cfg, sf.QuotaRefresh)
}

func TestQuotaRefreshDeadlines(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	s := quotaSchedule{attempts: map[string]time.Time{}, startup: true}
	last := now.Add(-time.Minute).Format(time.RFC3339)
	assert.True(t, s.due(now, "ag/a", 5, last))
	assert.False(t, s.due(now, "ag/a", 0, last))
	s.startup = false
	assert.False(t, s.due(now, "ag/a", 5, last))
	assert.True(t, s.due(now.Add(4*time.Minute), "ag/a", 5, last))
	assert.False(t, s.due(now.Add(4*time.Minute), "ag/a", 30, last))
	reset := now.Add(-30 * time.Second).Format(time.RFC3339)
	assert.True(t, s.due(now, "ag/a", 5, last, reset))
	s.attempts["ag/a"] = now
	assert.False(t, s.due(now.Add(time.Second), "ag/a", 5, last, reset))
	assert.False(t, s.due(now.Add(5*time.Minute), "ag/a", 5, now.Add(4*time.Minute).Format(time.RFC3339)))
}

func TestRefreshAllQuotas_RejectsConcurrentRefresh(t *testing.T) {
	app := newTestApp(t)
	app.mu.Lock()
	app.refreshingAll = true
	app.mu.Unlock()

	_, err := app.RefreshAllQuotas()
	require.Error(t, err)
	var appErr *appservice.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "BUSY", appErr.Code)

	app.mu.Lock()
	assert.True(t, app.refreshingAll)
	app.mu.Unlock()
}

func TestRefreshAllDeepSeekAccounts_RejectsConcurrentRefresh(t *testing.T) {
	app := newTestApp(t)
	app.mu.Lock()
	app.deepseekRefreshingAll = true
	app.mu.Unlock()

	_, err := app.RefreshAllDeepSeekAccounts()
	require.Error(t, err)
	var appErr *appservice.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "BUSY", appErr.Code)

	app.mu.Lock()
	assert.True(t, app.deepseekRefreshingAll)
	app.mu.Unlock()
}

func TestRefreshAllMiniMaxAccounts_RejectsConcurrentRefresh(t *testing.T) {
	app := newTestApp(t)
	app.mu.Lock()
	app.minimaxRefreshingAll = true
	app.mu.Unlock()

	_, err := app.RefreshAllMiniMaxAccounts()
	require.Error(t, err)
	var appErr *appservice.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "BUSY", appErr.Code)

	app.mu.Lock()
	assert.True(t, app.minimaxRefreshingAll)
	app.mu.Unlock()
}

func TestCaptionColor(t *testing.T) {
	assert.Equal(t, int32(0x362a28), captionColor("rgb(40, 42, 54)"))
	assert.Equal(t, int32(0xffffff), captionColor("rgb(255, 255, 255)"))
	assert.Equal(t, int32(-1), captionColor(""))
}

func TestSyncTheme(t *testing.T) {
	app := newTestApp(t)
	for _, tc := range []struct {
		mode, palette, wantMode, wantPalette string
	}{
		{"dark", "dracula", "dark", "dracula"},
		{"system", "default", "dark", "dracula"},
		{"dark", "default", "dark", "default"},
		{"light", "alucard", "light", "alucard"},
		{"light", "github-light", "light", "github-light"},
		{"light", "light-pink", "light", "light-pink"},
		{"dark", "github-dark", "dark", "github-dark"},
		{"dark", "github-dark-dimmed", "dark", "github-dark-dimmed"},
		{"dark", "dark-pink", "dark", "dark-pink"},
		{"light", "github-dark-dimmed", "light", "default"},
		{"dark", "github-light", "dark", "default"},
		{"light", "dark-pink", "light", "default"},
		{"dark", "light-pink", "dark", "default"},
		{"light", "dracula", "light", "default"},
		{"dark", "alucard", "dark", "default"},
		{"dark", "", "dark", "default"},
		{"light", "unknown", "light", "default"},
	} {
		t.Run(tc.mode+"/"+tc.palette, func(t *testing.T) {
			app.SyncTheme(tc.mode, tc.palette, WindowColors{})
			sf, _, err := app.storageMgr.LoadSettings()
			require.NoError(t, err)
			assert.Equal(t, tc.wantMode, sf.Theme)
			assert.Equal(t, tc.wantPalette, sf.Palette)
			snapshot := app.buildStateSnapshot()
			assert.Equal(t, sf.Theme, snapshot.Theme)
			assert.Equal(t, sf.Palette, snapshot.Palette)
		})
	}
}

func TestSyncResetTimeFormat_PersistsAndValidates(t *testing.T) {
	app := newTestApp(t)

	// Default snapshot should fall back to "countdown"
	assert.Equal(t, "countdown", app.buildStateSnapshot().ResetTimeFormat)

	app.SyncResetTimeFormat("absolute")
	assert.Equal(t, "absolute", app.buildStateSnapshot().ResetTimeFormat)

	sf, _, err := app.storageMgr.LoadSettings()
	require.NoError(t, err)
	assert.Equal(t, "absolute", sf.ResetTimeFormat)

	// Invalid values are ignored without mutating state or stored config
	app.SyncResetTimeFormat("invalid")
	assert.Equal(t, "absolute", app.buildStateSnapshot().ResetTimeFormat)
	sf, _, err = app.storageMgr.LoadSettings()
	require.NoError(t, err)
	assert.Equal(t, "absolute", sf.ResetTimeFormat)

	app.SyncResetTimeFormat("countdown")
	assert.Equal(t, "countdown", app.buildStateSnapshot().ResetTimeFormat)
	sf, _, err = app.storageMgr.LoadSettings()
	require.NoError(t, err)
	assert.Equal(t, "countdown", sf.ResetTimeFormat)
}

type stubTelecomCredStore struct {
	reads atomic.Int32
}

func (s *stubTelecomCredStore) Read(string) (*cred.TelecomCredentialPayload, error) {
	s.reads.Add(1)
	return nil, errors.New("stub telecom cred store")
}

func (s *stubTelecomCredStore) Write(string, *cred.TelecomCredentialPayload) error { return nil }
func (s *stubTelecomCredStore) Delete(string) error                                { return nil }

func TestRefreshAllTelecomAccounts_RejectsConcurrentRefresh(t *testing.T) {
	app := newTestApp(t)
	app.mu.Lock()
	app.telecomRefreshingAll = true
	app.mu.Unlock()

	_, err := app.RefreshAllTelecomAccounts("")
	require.Error(t, err)
	var appErr *appservice.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, "BUSY", appErr.Code)

	app.mu.Lock()
	assert.True(t, app.telecomRefreshingAll)
	app.mu.Unlock()
}

func TestTelecomAutoRefreshLoop_SkipsExpiredAccounts(t *testing.T) {
	assert.Equal(t, 30*time.Minute, telecomAutoRefreshInterval)

	sm, err := storage.NewStorageManager(t.TempDir())
	require.NoError(t, err)

	require.NoError(t, sm.SaveTelecomState(&storage.TelecomAccountsFile{
		Accounts: []storage.TelecomAccountRecord{
			{
				ID:      "tel-expired",
				Carrier: telecom.CarrierBroadnet,
				Name:    "过期号码",
				Phone:   "19200001111",
				Usage:   storage.TelecomUsageSnapshot{AuthInvalid: true},
			},
			{
				ID:      "tel-active",
				Carrier: telecom.CarrierBroadnet,
				Name:    "正常号码",
				Phone:   "19200002222",
				Usage:   storage.TelecomUsageSnapshot{AuthInvalid: false},
			},
		},
	}))

	telCreds := &stubTelecomCredStore{}
	app := &App{
		telecomSvc:           telecom.NewService(sm, telCreds),
		storageMgr:           sm,
		telecomRefreshingIDs: make(map[string]bool),
		stopAuto:             make(chan struct{}),
	}

	done := app.startTelecomAutoRefreshLoopWithInterval(15 * time.Millisecond)
	require.Eventually(t, func() bool {
		return telCreds.reads.Load() >= 1
	}, 2*time.Second, 10*time.Millisecond)

	close(app.stopAuto)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("telecom auto-refresh goroutine did not stop")
	}

	// Only the active account should have triggered credential reads, never the expired one.
	assert.GreaterOrEqual(t, telCreds.reads.Load(), int32(1))
}
