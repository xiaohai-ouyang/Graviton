package appservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"graviton/internal/client"
	"graviton/internal/cred"
	"graviton/internal/device"
	"graviton/internal/oauth"
	"graviton/internal/quota"
	"graviton/internal/storage"

	"github.com/google/uuid"
)

// AppError represents a structured error returned to the frontend.
type AppError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *AppError) Error() string {
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

func NewAppError(code, message string) *AppError {
	return &AppError{Code: code, Message: message}
}

// AccountDisplay is the frontend projection of an account (credentials are NEVER included).
type AccountDisplay struct {
	ID                  string               `json:"id"`
	Email               string               `json:"email"`
	Name                string               `json:"name"`
	IsCurrent           bool                 `json:"isCurrent"`
	SubscriptionTier    string               `json:"subscriptionTier"`
	RemainingPercentage int                  `json:"remainingPercentage"`
	ResetTime           string               `json:"resetTime"`
	LastRefreshedAt     string               `json:"lastRefreshedAt"`
	LastSwitchedAt      string               `json:"lastSwitchedAt"`
	CreatedAt           string               `json:"createdAt"`
	Groups              []storage.QuotaGroup `json:"groups"`
	Models              []storage.ModelQuota `json:"models"`
	IsForbidden         bool                 `json:"isForbidden"`
	ErrorMessage        string               `json:"errorMessage"`
}

// BatchRefreshResult represents the result for a single account in a batch refresh.
type BatchRefreshResult struct {
	AccountID    string         `json:"accountId"`
	Success      bool           `json:"success"`
	ErrorMessage string         `json:"errorMessage,omitempty"`
	Account      AccountDisplay `json:"account"`
}

// AppService coordinates persistence, credentials, oauth, quota, and switching.
type AppService struct {
	storageMgr *storage.StorageManager
	oauthSvc   *oauth.OAuthService
	quotaSvc   *quota.QuotaService
	switcher   *client.ClientSwitcher
	opLock     sync.Mutex
	httpClient *http.Client
	oauthMu    sync.Mutex
	oauthSess  *oauthLoginSession
}

const defaultBatchRefreshConcurrency = 8

func newDefaultHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 64
	transport.MaxIdleConnsPerHost = 16
	transport.MaxConnsPerHost = 24
	transport.IdleConnTimeout = 90 * time.Second
	return &http.Client{
		Timeout:   15 * time.Second,
		Transport: transport,
	}
}

// NewAppService creates an AppService with custom or default dependencies.
func NewAppService(sm *storage.StorageManager, httpClient *http.Client) *AppService {
	if httpClient == nil {
		httpClient = newDefaultHTTPClient()
	}
	return &AppService{
		storageMgr: sm,
		oauthSvc:   oauth.NewOAuthService(httpClient),
		quotaSvc:   quota.NewQuotaService(httpClient),
		switcher:   client.NewClientSwitcher(sm.BaseDir()),
		httpClient: httpClient,
	}
}

// TryAcquireLock attempts to acquire the operation lock or returns BUSY error.
func (s *AppService) tryLock() (*sync.Mutex, error) {
	if !s.opLock.TryLock() {
		return nil, NewAppError("BUSY", "系统正在处理其他操作，请稍候")
	}
	return &s.opLock, nil
}

// IsBusy reports without blocking whether an account operation or OAuth login is active.
func (s *AppService) IsBusy() bool {
	if !s.opLock.TryLock() {
		return true
	}
	s.opLock.Unlock()
	s.oauthMu.Lock()
	defer s.oauthMu.Unlock()
	return s.oauthSess != nil
}

// toDisplay converts an AccountRecord to AccountDisplay.
func toDisplay(r storage.AccountRecord, isCurrent bool) AccountDisplay {
	return AccountDisplay{
		ID:                  r.ID,
		Email:               r.Email,
		Name:                r.Name,
		IsCurrent:           isCurrent,
		SubscriptionTier:    r.Quota.SubscriptionTier,
		RemainingPercentage: r.Quota.RemainingPercentage,
		ResetTime:           r.Quota.ResetTime,
		LastRefreshedAt:     r.Quota.LastRefreshedAt,
		LastSwitchedAt:      r.LastSwitchedAt,
		CreatedAt:           r.CreatedAt,
		Groups:              r.Quota.Groups,
		Models:              r.Quota.Models,
		IsForbidden:         r.Quota.IsForbidden,
		ErrorMessage:        r.Quota.ErrorMessage,
	}
}

// ensureAccountDeviceProfile keeps an existing complete fingerprint, otherwise binds a fresh one.
func ensureAccountDeviceProfile(acc *storage.AccountRecord) error {
	if acc.DeviceProfile != nil && acc.DeviceProfile.Complete() {
		return nil
	}
	profile, err := device.Generate()
	if err != nil {
		return err
	}
	acc.DeviceProfile = &profile
	return nil
}

// ListAccounts loads accounts from disk and flags the currently active client account.
func (s *AppService) ListAccounts() ([]AccountDisplay, error) {
	accounts, report, err := s.storageMgr.LoadAccounts()
	if err != nil {
		return nil, NewAppError("LOAD_FAILED", fmt.Sprintf("读取账号配置失败: %v", err))
	}

	settings, _, _ := s.storageMgr.LoadSettings()
	clientPath := ""
	if settings != nil {
		clientPath = settings.ClientPath
	}

	// Try reading active client credential to determine current account
	var currentEmail string
	if credPayload, err := s.switcher.ReadCurrentClientCredential(clientPath); err == nil && credPayload != nil {
		currentEmail = strings.ToLower(strings.TrimSpace(credPayload.IDTokenEmail))
	}

	result := make([]AccountDisplay, 0, len(accounts))
	for _, acc := range accounts {
		isCurrent := (currentEmail != "" && strings.ToLower(strings.TrimSpace(acc.Email)) == currentEmail)
		disp := toDisplay(acc, isCurrent)
		if report != "" && disp.ErrorMessage == "" {
			disp.ErrorMessage = report
		}
		result = append(result, disp)
	}

	return result, nil
}

// CaptureCurrentAccount captures the client's currently logged in account.
func (s *AppService) CaptureCurrentAccount() (*AccountDisplay, error) {
	lock, err := s.tryLock()
	if err != nil {
		return nil, err
	}
	defer lock.Unlock()

	settings, _, _ := s.storageMgr.LoadSettings()
	clientPath := ""
	if settings != nil {
		clientPath = settings.ClientPath
	}

	// 1. Extract current client credentials
	credPayload, err := s.switcher.ReadCurrentClientCredential(clientPath)
	if err != nil || credPayload == nil || credPayload.Token.RefreshToken == "" {
		return nil, NewAppError("NO_CLIENT_ACCOUNT", "未检测到本机已登录的 Antigravity 账号，请在客户端登录后重试")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 2. Ensure fresh access token before calling userinfo
	refreshed, _, err := s.oauthSvc.EnsureFreshToken(ctx, credPayload, false)
	if err != nil {
		if errors.Is(err, oauth.ErrInvalidGrant) {
			return nil, NewAppError("INVALID_GRANT", "当前账号登录已失效，请在客户端重新登录后收录")
		}
		return nil, NewAppError("REFRESH_FAILED", fmt.Sprintf("刷新 Token 失败: %v", err))
	}

	return s.saveAccountFromCredential(ctx, refreshed, true)
}

// saveAccountFromCredential confirms identity via UserInfo, deduplicates by email,
// fetches initial quota, then commits the credential and account record together.
// Caller must hold s.opLock.
func (s *AppService) saveAccountFromCredential(ctx context.Context, credPayload *cred.CredentialPayload, isCurrent bool) (*AccountDisplay, error) {
	// Confirm identity via Google UserInfo
	userInfo, err := s.oauthSvc.FetchUserInfo(ctx, credPayload.Token.AccessToken)
	if err != nil {
		return nil, NewAppError("USERINFO_FAILED", fmt.Sprintf("确认账号身份失败: %v", err))
	}

	confirmedEmail := strings.TrimSpace(userInfo.Email)
	displayName := userInfo.GetDisplayName()
	credPayload.IDTokenEmail = confirmedEmail

	// Load existing accounts to deduplicate by email
	accounts, _, err := s.storageMgr.LoadAccounts()
	if err != nil {
		return nil, NewAppError("STORAGE_ERROR", fmt.Sprintf("加载本地账号失败: %v", err))
	}

	var accountID string
	var existingIndex = -1
	for idx, acc := range accounts {
		if strings.EqualFold(strings.TrimSpace(acc.Email), confirmedEmail) {
			accountID = acc.ID
			existingIndex = idx
			break
		}
	}

	if accountID == "" {
		accountID = uuid.New().String()
	}

	// Fetch quota snapshot
	var lastSnap *storage.QuotaSnapshot
	if existingIndex >= 0 {
		lastSnap = &accounts[existingIndex].Quota
	}

	quotaSnap, quotaErr := s.quotaSvc.FetchCompleteQuota(ctx, credPayload.Token.AccessToken, lastSnap)
	if quotaErr != nil {
		if errors.Is(quotaErr, quota.ErrUnauthorized) {
			// Retry once with force refresh
			if forceRefreshed, _, rErr := s.oauthSvc.EnsureFreshToken(ctx, credPayload, true); rErr == nil {
				credPayload = forceRefreshed
				quotaSnap, _ = s.quotaSvc.FetchCompleteQuota(ctx, credPayload.Token.AccessToken, lastSnap)
			}
		}
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	record := storage.AccountRecord{
		ID:        accountID,
		Email:     confirmedEmail,
		Name:      displayName,
		CreatedAt: nowStr,
		Quota:     quotaSnap,
	}

	if existingIndex >= 0 {
		record.CreatedAt = accounts[existingIndex].CreatedAt
		record.LastSwitchedAt = accounts[existingIndex].LastSwitchedAt
		if accounts[existingIndex].DeviceProfile != nil && accounts[existingIndex].DeviceProfile.Complete() {
			record.DeviceProfile = accounts[existingIndex].DeviceProfile
		}
	}
	if err := ensureAccountDeviceProfile(&record); err != nil {
		return nil, NewAppError("DEVICE_PROFILE_FAILED", fmt.Sprintf("生成账号设备指纹失败: %v", err))
	}
	if existingIndex >= 0 {
		accounts[existingIndex] = record
	} else {
		accounts = append(accounts, record)
	}

	if err := cred.SaveAccountWithCredential(accountID, credPayload, func() error {
		return s.saveAccounts(accounts)
	}); err != nil {
		var appErr *AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		return nil, NewAppError("CRED_ERROR", err.Error())
	}

	disp := toDisplay(record, isCurrent)
	return &disp, nil
}

func (s *AppService) saveAccounts(accounts []storage.AccountRecord) error {
	if err := s.storageMgr.SaveAccounts(accounts); err != nil {
		return NewAppError("SAVE_FAILED", fmt.Sprintf("保存账号数据失败: %v", err))
	}
	return nil
}

func saveRefreshedCredential(id string, p *cred.CredentialPayload) error {
	if err := cred.WriteAccountCredential(id, p); err != nil {
		return NewAppError("CRED_ERROR", fmt.Sprintf("保存刷新后的账号凭据失败: %v", err))
	}
	return nil
}

// RefreshAccountQuota updates the quota for a single account.
func (s *AppService) RefreshAccountQuota(id string) (*AccountDisplay, error) {
	lock, err := s.tryLock()
	if err != nil {
		return nil, err
	}
	defer lock.Unlock()

	accounts, _, err := s.storageMgr.LoadAccounts()
	if err != nil {
		return nil, NewAppError("STORAGE_ERROR", fmt.Sprintf("加载本地账号失败: %v", err))
	}

	var targetIndex = -1
	for idx, acc := range accounts {
		if acc.ID == id {
			targetIndex = idx
			break
		}
	}
	if targetIndex < 0 {
		return nil, NewAppError("NOT_FOUND", "未找到指定账号")
	}

	// Read credential
	credPayload, err := cred.ReadAccountCredential(id)
	if err != nil {
		return nil, NewAppError("CRED_NOT_FOUND", "账号凭据丢失，请重新收录该账号")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	// Ensure token is fresh
	refreshed, tokenUpdated, err := s.oauthSvc.EnsureFreshToken(ctx, credPayload, false)
	if err != nil {
		if errors.Is(err, oauth.ErrInvalidGrant) {
			accounts[targetIndex].Quota.ErrorMessage = "登录已失效 (invalid_grant)，请在客户端重新登录后重新收录"
			if err := s.saveAccounts(accounts); err != nil {
				return nil, err
			}
			disp := toDisplay(accounts[targetIndex], false)
			return &disp, nil
		}
		return nil, NewAppError("REFRESH_FAILED", fmt.Sprintf("刷新 Token 失败: %v", err))
	}
	if tokenUpdated {
		credPayload = refreshed
		if err := saveRefreshedCredential(id, credPayload); err != nil {
			return nil, err
		}
	}

	// Fetch quota
	lastSnap := &accounts[targetIndex].Quota
	quotaSnap, quotaErr := s.quotaSvc.FetchCompleteQuota(ctx, credPayload.Token.AccessToken, lastSnap)
	if quotaErr != nil && errors.Is(quotaErr, quota.ErrUnauthorized) {
		// Force refresh once
		if forceRefreshed, _, rErr := s.oauthSvc.EnsureFreshToken(ctx, credPayload, true); rErr == nil {
			credPayload = forceRefreshed
			if err := saveRefreshedCredential(id, credPayload); err != nil {
				return nil, err
			}
			quotaSnap, _ = s.quotaSvc.FetchCompleteQuota(ctx, credPayload.Token.AccessToken, lastSnap)
		}
	}

	accounts[targetIndex].Quota = quotaSnap
	if err := s.saveAccounts(accounts); err != nil {
		return nil, err
	}

	disp := toDisplay(accounts[targetIndex], false)
	return &disp, nil
}

// RefreshAllQuotas updates quotas for all accounts concurrently.
func (s *AppService) RefreshAllQuotas() ([]BatchRefreshResult, error) {
	return s.RefreshAllQuotasWithProgress(nil)
}

// RefreshAllQuotasWithProgress updates quotas for all accounts with up to 8 concurrent workers,
// invoking onProgress as soon as each account finishes.
func (s *AppService) RefreshAllQuotasWithProgress(onProgress func(BatchRefreshResult)) ([]BatchRefreshResult, error) {
	lock, err := s.tryLock()
	if err != nil {
		return nil, err
	}
	defer lock.Unlock()

	accounts, _, err := s.storageMgr.LoadAccounts()
	if err != nil {
		return nil, NewAppError("STORAGE_ERROR", fmt.Sprintf("加载本地账号失败: %v", err))
	}

	if len(accounts) == 0 {
		return []BatchRefreshResult{}, nil
	}

	var currentEmail string
	settings, _, _ := s.storageMgr.LoadSettings()
	clientPath := ""
	if settings != nil {
		clientPath = settings.ClientPath
	}
	if credPayload, err := s.switcher.ReadCurrentClientCredential(clientPath); err == nil && credPayload != nil {
		currentEmail = strings.ToLower(strings.TrimSpace(credPayload.IDTokenEmail))
	}

	results := make([]BatchRefreshResult, len(accounts))
	sem := make(chan struct{}, defaultBatchRefreshConcurrency)
	var wg sync.WaitGroup

	for i, acc := range accounts {
		wg.Add(1)
		go func(idx int, a storage.AccountRecord) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			isCurrent := currentEmail != "" && strings.ToLower(strings.TrimSpace(a.Email)) == currentEmail
			res := BatchRefreshResult{
				AccountID: a.ID,
			}
			emit := func(r BatchRefreshResult) {
				results[idx] = r
				if onProgress != nil {
					onProgress(r)
				}
			}

			credPayload, err := cred.ReadAccountCredential(a.ID)
			if err != nil {
				res.Success = false
				res.ErrorMessage = "账号凭据丢失"
				res.Account = toDisplay(a, isCurrent)
				emit(res)
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()

			refreshed, tokenUpdated, err := s.oauthSvc.EnsureFreshToken(ctx, credPayload, false)
			if err != nil {
				res.Success = false
				if errors.Is(err, oauth.ErrInvalidGrant) {
					res.ErrorMessage = "登录已失效 (invalid_grant)，请在客户端重新登录后重新收录"
				} else {
					res.ErrorMessage = fmt.Sprintf("Token 刷新失败: %v", err)
				}
				a.Quota.ErrorMessage = res.ErrorMessage
				res.Account = toDisplay(a, isCurrent)
				emit(res)
				return
			}
			saveToken := func(p *cred.CredentialPayload) bool {
				if err := saveRefreshedCredential(a.ID, p); err != nil {
					res.ErrorMessage = err.Error()
					res.Account = toDisplay(a, isCurrent)
					emit(res)
					return false
				}
				return true
			}
			if tokenUpdated {
				credPayload = refreshed
				if !saveToken(credPayload) {
					return
				}
			}

			lastSnap := &a.Quota
			quotaSnap, quotaErr := s.quotaSvc.FetchCompleteQuota(ctx, credPayload.Token.AccessToken, lastSnap)
			if quotaErr != nil && errors.Is(quotaErr, quota.ErrUnauthorized) {
				if forceRefreshed, _, rErr := s.oauthSvc.EnsureFreshToken(ctx, credPayload, true); rErr == nil {
					credPayload = forceRefreshed
					if !saveToken(credPayload) {
						return
					}
					quotaSnap, quotaErr = s.quotaSvc.FetchCompleteQuota(ctx, credPayload.Token.AccessToken, lastSnap)
				}
			}

			a.Quota = quotaSnap
			res.Success = (quotaErr == nil)
			if quotaErr != nil {
				res.ErrorMessage = fmt.Sprintf("%v", quotaErr)
			}
			res.Account = toDisplay(a, isCurrent)
			emit(res)
		}(i, acc)
	}

	wg.Wait()

	// Merge updated accounts by ID and save to disk ONCE
	accountMap := make(map[string]AccountDisplay)
	for _, res := range results {
		accountMap[res.AccountID] = res.Account
	}

	for i := range accounts {
		if updated, ok := accountMap[accounts[i].ID]; ok {
			accounts[i].Quota.SubscriptionTier = updated.SubscriptionTier
			accounts[i].Quota.RemainingPercentage = updated.RemainingPercentage
			accounts[i].Quota.ResetTime = updated.ResetTime
			accounts[i].Quota.LastRefreshedAt = updated.LastRefreshedAt
			accounts[i].Quota.Groups = updated.Groups
			accounts[i].Quota.Models = updated.Models
			accounts[i].Quota.IsForbidden = updated.IsForbidden
			accounts[i].Quota.ErrorMessage = updated.ErrorMessage
		}
	}

	if err := s.saveAccounts(accounts); err != nil {
		return nil, err
	}
	return results, nil
}

// SwitchAccount switches Antigravity active account to the specified account.
func (s *AppService) SwitchAccount(id string) (*client.SwitchResult, error) {
	lock, err := s.tryLock()
	if err != nil {
		return nil, err
	}
	defer lock.Unlock()

	accounts, _, err := s.storageMgr.LoadAccounts()
	if err != nil {
		return nil, NewAppError("STORAGE_ERROR", fmt.Sprintf("加载本地账号失败: %v", err))
	}

	var targetIndex = -1
	for idx, acc := range accounts {
		if acc.ID == id {
			targetIndex = idx
			break
		}
	}
	if targetIndex < 0 {
		return nil, NewAppError("NOT_FOUND", "未找到指定账号")
	}

	// Read independent credential
	credPayload, err := cred.ReadAccountCredential(id)
	if err != nil {
		return nil, NewAppError("CRED_NOT_FOUND", "账号独立凭据丢失，请重新收录该账号")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Ensure token is fresh before switching
	refreshed, tokenUpdated, err := s.oauthSvc.EnsureFreshToken(ctx, credPayload, false)
	if err != nil {
		if errors.Is(err, oauth.ErrInvalidGrant) {
			return nil, NewAppError("INVALID_GRANT", "账号登录已失效，请重新登录后收录")
		}
		// Continue with current token if refresh fails
	} else if tokenUpdated {
		credPayload = refreshed
		if err := saveRefreshedCredential(id, credPayload); err != nil {
			return nil, err
		}
	}

	// Ensure the account has a persistent device fingerprint before switching (migrates older records).
	needsProfileSave := accounts[targetIndex].DeviceProfile == nil || !accounts[targetIndex].DeviceProfile.Complete()
	if err := ensureAccountDeviceProfile(&accounts[targetIndex]); err != nil {
		return nil, NewAppError("DEVICE_PROFILE_FAILED", fmt.Sprintf("生成账号设备指纹失败: %v", err))
	}
	if needsProfileSave {
		if err := s.storageMgr.SaveAccounts(accounts); err != nil {
			return nil, NewAppError("SAVE_FAILED", fmt.Sprintf("保存账号设备指纹失败: %v", err))
		}
	}

	settings, _, _ := s.storageMgr.LoadSettings()
	clientPath := ""
	if settings != nil {
		clientPath = settings.ClientPath
	}

	// Perform switch
	switchResult, err := s.switcher.SwitchAccount(credPayload, clientPath, accounts[targetIndex].ID, *accounts[targetIndex].DeviceProfile)
	if err != nil {
		return nil, NewAppError("SWITCH_FAILED", fmt.Sprintf("切换账号失败: %v", err))
	}

	// Update last switched timestamp
	nowStr := time.Now().UTC().Format(time.RFC3339)
	accounts[targetIndex].LastSwitchedAt = nowStr
	if err := s.storageMgr.SaveAccounts(accounts); err != nil {
		return nil, NewAppError("SWITCH_HISTORY_FAILED", fmt.Sprintf("账号已切换，但未能保存切换时间: %v", err))
	}

	return switchResult, nil
}

// DeleteAccount removes an account from CodeTool storage and its independent credential.
func (s *AppService) DeleteAccount(id string) error {
	lock, err := s.tryLock()
	if err != nil {
		return err
	}
	defer lock.Unlock()

	accounts, _, err := s.storageMgr.LoadAccounts()
	if err != nil {
		return NewAppError("STORAGE_ERROR", fmt.Sprintf("加载本地账号失败: %v", err))
	}

	var remaining []storage.AccountRecord
	var found bool
	for _, acc := range accounts {
		if acc.ID == id {
			found = true
			continue
		}
		remaining = append(remaining, acc)
	}

	if !found {
		return NewAppError("NOT_FOUND", "未找到指定账号")
	}

	// 1. First commit the updated list to TOML
	if err := s.storageMgr.SaveAccounts(remaining); err != nil {
		return NewAppError("SAVE_FAILED", fmt.Sprintf("更新账号列表失败: %v", err))
	}

	// 2. Then delete the independent credential
	if err := cred.DeleteAccountCredential(id); err != nil {
		return NewAppError("CRED_DELETE_WARNING", fmt.Sprintf("账号记录已删除，但清理系统凭据时提示: %v", err))
	}

	return nil
}

// SaveClientPath saves the user-selected Antigravity executable path into settings.toml.
func (s *AppService) SaveClientPath(path string) error {
	settings, _, err := s.storageMgr.LoadSettings()
	if err != nil {
		settings = &storage.SettingsFile{FormatVersion: storage.CurrentFormatVersion}
	}
	settings.ClientPath = path
	return s.storageMgr.SaveSettings(settings)
}

// GetClientPath returns the configured client path from settings.toml.
func (s *AppService) GetClientPath() string {
	settings, _, _ := s.storageMgr.LoadSettings()
	if settings != nil {
		return settings.ClientPath
	}
	return ""
}
