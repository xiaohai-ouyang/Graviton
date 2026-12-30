package main

import (
	"errors"

	"graviton/internal/appservice"
	"graviton/internal/telecom"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ListTelecomCarriers returns the four Chinese mobile carriers and their current support status.
func (a *App) ListTelecomCarriers() []telecom.CarrierInfo {
	if a.telecomSvc == nil {
		return []telecom.CarrierInfo{}
	}
	return a.telecomSvc.ListCarriers()
}

// ListTelecomAccounts returns all stored carrier phone accounts and their latest usage snapshots.
func (a *App) ListTelecomAccounts() ([]telecom.AccountDisplay, error) {
	if a.telecomSvc == nil {
		return []telecom.AccountDisplay{}, nil
	}
	return a.telecomSvc.ListAccounts()
}

// GetTelecomSMSCooldown returns remaining SMS verification cooldown seconds for a carrier phone.
func (a *App) GetTelecomSMSCooldown(carrier string, phone string) int {
	if a.telecomSvc == nil {
		return 0
	}
	return a.telecomSvc.GetSMSCooldownRemaining(carrier, phone)
}

// RequestTelecomSMSCode requests one login SMS verification code with 60-second cooldown protection.
func (a *App) RequestTelecomSMSCode(carrier string, phone string) (*telecom.SMSRequestResult, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	return a.telecomSvc.RequestSMSCode(carrier, phone)
}

// GetChinaMobileSMSCaptcha starts a web hall session without requesting an SMS.
func (a *App) GetChinaMobileSMSCaptcha(phone string) (*telecom.SMSCaptcha, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	return a.telecomSvc.GetChinaMobileSMSCaptcha(phone)
}

func (a *App) RequestChinaMobileSMSCode(phone, id, input string) (*telecom.SMSRequestResult, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	return a.telecomSvc.RequestChinaMobileSMSCode(phone, id, input)
}

// GetChinaTelecomSMSPuzzle returns the carrier's images for manual verification.
func (a *App) GetChinaTelecomSMSPuzzle(phone string) (*telecom.SMSPuzzle, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	return a.telecomSvc.GetChinaTelecomSMSPuzzle(phone)
}

func (a *App) VerifyChinaTelecomSMSPuzzle(phone, id string, points []telecom.SliderPoint) error {
	if a.telecomSvc == nil {
		return errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	return a.telecomSvc.VerifyChinaTelecomSMSPuzzle(phone, id, points)
}

// LoginTelecomWithSMS logs in a new phone or re-authenticates an existing account via SMS code.
func (a *App) LoginTelecomWithSMS(
	carrier string,
	name string,
	phone string,
	code string,
	existingAccountID string,
) (*telecom.AccountDisplay, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	res, err := a.telecomSvc.LoginWithSMS(carrier, name, phone, code, existingAccountID)
	return a.finishTelecomLogin(res, err)
}

// LoginTelecomWithCredential accepts a one-time login input. Only the account projection is returned.
func (a *App) LoginTelecomWithCredential(carrier, name, phone, credential, existingAccountID string) (*telecom.AccountDisplay, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	return a.finishTelecomLogin(a.telecomSvc.LoginWithCredential(carrier, name, phone, credential, existingAccountID))
}

func (a *App) finishTelecomLogin(res *telecom.AccountDisplay, err error) (*telecom.AccountDisplay, error) {
	if err == nil && a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "telecom:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// UpdateTelecomAccountName renames a stored telecom phone account.
func (a *App) UpdateTelecomAccountName(id string, name string) (*telecom.AccountDisplay, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	res, err := a.telecomSvc.UpdateAccountName(id, name)
	if err == nil && a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "telecom:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// RefreshTelecomAccount refreshes core usage, monthly bill, and allowance packages for one account.
func (a *App) RefreshTelecomAccount(id string) (*telecom.AccountDisplay, error) {
	if a.telecomSvc == nil {
		return nil, errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}

	a.mu.Lock()
	if a.telecomRefreshingIDs == nil {
		a.telecomRefreshingIDs = make(map[string]bool)
	}
	a.telecomRefreshingIDs[id] = true
	a.mu.Unlock()

	res, err := a.telecomSvc.RefreshAccount(id)

	a.mu.Lock()
	delete(a.telecomRefreshingIDs, id)
	a.mu.Unlock()

	if a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "telecom:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// RefreshAllTelecomAccounts refreshes all stored telecom accounts (or those matching carrierFilter).
func (a *App) RefreshAllTelecomAccounts(carrierFilter string) ([]telecom.BatchRefreshResult, error) {
	return a.refreshAllTelecomAccountsInternal(carrierFilter, false)
}

func (a *App) refreshAllTelecomAccountsBackground() {
	_, _ = a.refreshAllTelecomAccountsInternal("", true)
}

func (a *App) refreshAllTelecomAccountsInternal(
	carrierFilter string,
	skipExpired bool,
) ([]telecom.BatchRefreshResult, error) {
	if a.telecomSvc == nil {
		return []telecom.BatchRefreshResult{}, nil
	}

	a.mu.Lock()
	if a.telecomRefreshingAll {
		a.mu.Unlock()
		return nil, appservice.NewAppError("BUSY", "正在刷新运营商流量数据，请稍候")
	}
	a.telecomRefreshingAll = true
	a.mu.Unlock()

	res, err := a.telecomSvc.RefreshAllAccounts(carrierFilter, skipExpired, func(item telecom.BatchRefreshResult) {
		if a.ctx != nil && !a.isWidget {
			runtime.EventsEmit(a.ctx, "telecom:usage_progress", item)
		}
	})

	a.mu.Lock()
	a.telecomRefreshingAll = false
	a.mu.Unlock()

	if a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "telecom:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return res, err
}

// DeleteTelecomAccount deletes a stored telecom phone account and its Windows Credential Manager entry.
func (a *App) DeleteTelecomAccount(id string) error {
	if a.telecomSvc == nil {
		return errors.New("[NOT_INITIALIZED] 运营商流量服务未初始化")
	}
	err := a.telecomSvc.DeleteAccount(id)
	if err == nil && a.ctx != nil && !a.isWidget {
		runtime.EventsEmit(a.ctx, "telecom:updated", true)
	}
	a.onPotentialIdleForUpdate()
	return err
}
