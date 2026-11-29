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
func (s *stubQianwenCredStore) Delete(string) error                              { return nil }

type stubDeepSeekCredStore struct {
	reads atomic.Int32
}

func (s *stubDeepSeekCredStore) Read(string) (*cred.DeepSeekCredentialPayload, error) {
	s.reads.Add(1)
	return nil, errors.New("stub cred store")
}

func (s *stubDeepSeekCredStore) Write(string, *cred.DeepSeekCredentialPayload) error { return nil }
func (s *stubDeepSeekCredStore) Delete(string) error                               { return nil }

type stubMiniMaxCredStore struct {
	reads atomic.Int32
}

func (s *stubMiniMaxCredStore) Read(string) (*cred.MiniMaxCredentialPayload, error) {
	s.reads.Add(1)
	return nil, errors.New("stub cred store")
}

func (s *stubMiniMaxCredStore) Write(string, *cred.MiniMaxCredentialPayload) error { return nil }
func (s *stubMiniMaxCredStore) Delete(string) error                              { return nil }

func newTestApp(t *testing.T) *App {
	t.Helper()
	sm, err := storage.NewStorageManager(t.TempDir())
	require.NoError(t, err)
	return &App{
		service:               appservice.NewAppService(sm, nil),
		qianwenSvc:            qianwen.NewService(sm, nil, nil),
		deepseekSvc:           deepseek.NewService(sm, nil, nil),
		minimaxSvc:            minimax.NewService(sm, nil, nil),
		storageMgr:            sm,
		refreshingIDs:         make(map[string]bool),
		switchingIDs:          make(map[string]bool),
		qianwenRefreshingIDs:  make(map[string]bool),
		deepseekRefreshingIDs: make(map[string]bool),
		minimaxRefreshingIDs:  make(map[string]bool),
		stopAuto:              make(chan struct{}),
	}
}

func TestAutoRefreshLoop_SkipsAntigravityAndRefreshesOtherProviders(t *testing.T) {
	assert.Equal(t, 5*time.Minute, autoRefreshInterval)

	sm, err := storage.NewStorageManager(t.TempDir())
	require.NoError(t, err)

	require.NoError(t, sm.SaveAccounts([]storage.AccountRecord{
		{ID: "ag-1", Email: "ag@example.com"},
	}))
	require.NoError(t, sm.SaveQianwenAccounts([]storage.QianwenAccountRecord{
		{ID: "qw-1", Name: "Qianwen"},
	}))
	require.NoError(t, sm.SaveDeepSeekAccounts([]storage.DeepSeekAccountRecord{
		{ID: "ds-1", Name: "DeepSeek"},
	}))
	require.NoError(t, sm.SaveMiniMaxAccounts([]storage.MiniMaxAccountRecord{
		{ID: "mm-1", Name: "MiniMax", Region: "cn"},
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

	done := app.startAutoRefreshLoopWithInterval(10 * time.Millisecond)
	defer func() {
		close(app.stopAuto)
		<-done
	}()

	require.Eventually(t, func() bool {
		return qwCreds.reads.Load() > 0 && dsCreds.reads.Load() > 0 && mmCreds.reads.Load() > 0
	}, time.Second, 5*time.Millisecond)

	app.mu.Lock()
	lastUpdated := app.lastUpdated
	app.mu.Unlock()
	assert.Empty(t, lastUpdated, "Antigravity should not be refreshed by the background auto-refresh loop")
	assert.Zero(t, agHTTPRequests.Load(), "Antigravity should not make background HTTP requests on auto-refresh tick")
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
