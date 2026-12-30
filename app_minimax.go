package main

import (
	"errors"

	"graviton/internal/appservice"
	"graviton/internal/minimax"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ListMiniMaxAccounts returns all stored MiniMax accounts and their latest M Plan quota snapshots.
func (a *App) ListMiniMaxAccounts() ([]minimax.AccountDisplay, error) {
	if a.minimaxSvc == nil {
		return []minimax.AccountDisplay{}, nil
	}
	return a.minimaxSvc.ListAccounts()
}

// AddMiniMaxAccount validates a MiniMax M Plan API key, stores it in Windows Credential Manager,
// and persists the sanitized account record with its initial quota snapshot.
func (a *App) AddMiniMaxAccount(name string, apiKey string, region string) (*minimax.AccountDisplay, error) {
	if a.minimaxSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] MiniMax 服务未初始化")
	}
	res, err := a.minimaxSvc.AddAccount(name, apiKey, region)
	if err == nil && a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "minimax:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// UpdateMiniMaxAccount renames a MiniMax account and/or replaces its API key or region.
func (a *App) UpdateMiniMaxAccount(id string, name string, apiKey string, region string) (*minimax.AccountDisplay, error) {
	if a.minimaxSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] MiniMax 服务未初始化")
	}
	res, err := a.minimaxSvc.UpdateAccount(id, name, apiKey, region)
	if err == nil && a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "minimax:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// RefreshMiniMaxAccount refreshes the M Plan quota for a single MiniMax account.
func (a *App) RefreshMiniMaxAccount(id string) (*minimax.AccountDisplay, error) {
	if a.minimaxSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] MiniMax 服务未初始化")
	}

	a.mu.Lock()
	if a.minimaxRefreshingAll || a.minimaxRefreshingIDs[id] {
		a.mu.Unlock()
		return nil, appservice.NewAppError("BUSY", "正在刷新账号，请稍候")
	}
	if a.minimaxRefreshingIDs == nil {
		a.minimaxRefreshingIDs = make(map[string]bool)
	}
	a.minimaxRefreshingIDs[id] = true
	a.mu.Unlock()

	res, err := a.minimaxSvc.RefreshAccount(id)

	a.mu.Lock()
	delete(a.minimaxRefreshingIDs, id)
	a.mu.Unlock()

	if a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "minimax:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// RefreshAllMiniMaxAccounts refreshes M Plan quotas for all stored MiniMax accounts concurrently.
func (a *App) RefreshAllMiniMaxAccounts() ([]minimax.BatchRefreshResult, error) {
	return a.refreshMiniMaxAccounts(nil)
}

func (a *App) refreshMiniMaxAccounts(ids map[string]bool) ([]minimax.BatchRefreshResult, error) {
	if a.minimaxSvc == nil {
		return []minimax.BatchRefreshResult{}, nil
	}

	a.mu.Lock()
	if a.minimaxRefreshingAll || len(a.minimaxRefreshingIDs) > 0 {
		a.mu.Unlock()
		return nil, appservice.NewAppError("BUSY", "正在刷新全部 MiniMax 账号，请稍候")
	}
	a.minimaxRefreshingAll = true
	a.mu.Unlock()

	res, err := a.minimaxSvc.RefreshAccounts(ids, func(item minimax.BatchRefreshResult) {
		if ids == nil && a.ctx != nil && !a.isWidget {
			runtime.EventsEmit(a.ctx, "minimax:quota_progress", item)
		}
	})

	a.mu.Lock()
	a.minimaxRefreshingAll = false
	a.mu.Unlock()

	if a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "minimax:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// DeleteMiniMaxAccount deletes a MiniMax account record and its stored credential.
func (a *App) DeleteMiniMaxAccount(id string) error {
	if a.minimaxSvc == nil {
		return errors.New("[NOT_INITIALIZED] MiniMax 服务未初始化")
	}
	err := a.minimaxSvc.DeleteAccount(id)
	if err == nil && a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "minimax:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return err
}
