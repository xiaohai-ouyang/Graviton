package telecom

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"

	"github.com/google/uuid"
)

const defaultTelecomRefreshConcurrency = 2

// CredStore abstracts telecom credential persistence so unit tests never touch Windows Credential Manager.
type CredStore interface {
	Read(accountID string) (*cred.TelecomCredentialPayload, error)
	Write(accountID string, payload *cred.TelecomCredentialPayload) error
	Delete(accountID string) error
}

type windowsTelecomCredStore struct{}

func (windowsTelecomCredStore) Read(accountID string) (*cred.TelecomCredentialPayload, error) {
	return cred.ReadTelecomCredential(accountID)
}

func (windowsTelecomCredStore) Write(accountID string, payload *cred.TelecomCredentialPayload) error {
	return cred.WriteTelecomCredential(accountID, payload)
}

func (windowsTelecomCredStore) Delete(accountID string) error {
	return cred.DeleteTelecomCredential(accountID)
}

// Service manages multi-carrier telecom accounts, SMS authentication, credentials, and usage refreshes.
type Service struct {
	storageMgr *storage.StorageManager
	creds      CredStore
	adapters   map[string]CarrierAdapter
	order      []string
	now        func() time.Time

	opLock sync.Mutex
}

// NewService registers the four carriers. Tests may override individual adapters.
func NewService(sm *storage.StorageManager, credStore CredStore, extraAdapters ...CarrierAdapter) *Service {
	if credStore == nil {
		credStore = windowsTelecomCredStore{}
	}
	adapters := make(map[string]CarrierAdapter, 4)
	for _, adapter := range defaultAdapters() {
		adapters[adapter.Info().ID] = adapter
	}
	for _, custom := range extraAdapters {
		if custom != nil {
			adapters[custom.Info().ID] = custom
		}
	}
	return &Service{
		storageMgr: sm,
		creds:      credStore,
		adapters:   adapters,
		order:      DefaultCarrierOrder,
		now:        time.Now,
	}
}

// IsBusy reports whether a state-mutating telecom operation is currently in progress.
func (s *Service) IsBusy() bool {
	if s.opLock.TryLock() {
		s.opLock.Unlock()
		return false
	}
	return true
}

// ListCarriers returns all configured carriers in canonical display order.
func (s *Service) ListCarriers() []CarrierInfo {
	out := make([]CarrierInfo, 0, len(s.order))
	seen := make(map[string]bool, len(s.order))
	for _, id := range s.order {
		if a, ok := s.adapters[id]; ok {
			out = append(out, a.Info())
			seen[id] = true
		}
	}
	for id, a := range s.adapters {
		if !seen[id] {
			out = append(out, a.Info())
		}
	}
	return out
}

// ListAccounts returns all stored telecom accounts in sanitized display form.
func (s *Service) ListAccounts() ([]AccountDisplay, error) {
	if s.storageMgr == nil {
		return []AccountDisplay{}, nil
	}
	state, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 加载运营商号码列表失败: %w", err)
	}
	out := make([]AccountDisplay, 0, len(state.Accounts))
	for _, rec := range state.Accounts {
		out = append(out, toAccountDisplay(rec))
	}
	return out, nil
}

// GetSMSCooldownRemaining returns remaining cooldown seconds for a carrier+phone pair.
func (s *Service) GetSMSCooldownRemaining(carrier string, rawPhone string) int {
	if s.storageMgr == nil {
		return 0
	}
	carrier = normalizeCarrier(carrier)
	phone := sanitizePhone(rawPhone)
	if carrier == "" || !phoneRegex.MatchString(phone) {
		return 0
	}
	state, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return 0
	}
	return cooldownRemaining(state.SMSCooldowns[smsCooldownKey(carrier, phone)], s.now().Unix())
}

// RequestSMSCode validates the phone number, enforces the 60s cooldown, and requests one SMS verification code.
func (s *Service) RequestSMSCode(carrier string, rawPhone string) (*SMSRequestResult, error) {
	return s.requestSMSCode(carrier, rawPhone, "", "")
}

func (s *Service) GetChinaMobileSMSCaptcha(rawPhone string) (*SMSCaptcha, error) {
	phone := sanitizePhone(rawPhone)
	if !phoneRegex.MatchString(phone) {
		return nil, errors.New("[INVALID_PHONE] 请输入有效的 11 位中国大陆手机号")
	}
	a, ok := s.adapters[CarrierMobile].(*smsCookieAdapter)
	if !ok {
		return nil, errors.New("[UNSUPPORTED_AUTH] 当前移动登录方式不支持图形验证")
	}
	if wait := s.GetSMSCooldownRemaining(CarrierMobile, phone); wait > 0 {
		return nil, fmt.Errorf("[SMS_COOLDOWN] 请 %d 秒后再申请验证码", wait)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	captcha, err := a.mobileCaptcha(ctx, phone)
	if err != nil {
		return nil, translateCarrierError(err, a.Info().Name, "获取图形验证码")
	}
	return captcha, nil
}

func (s *Service) RequestChinaMobileSMSCode(phone, id, input string) (*SMSRequestResult, error) {
	return s.requestSMSCode(CarrierMobile, phone, id, strings.TrimSpace(input))
}

func (s *Service) requestSMSCode(carrier, rawPhone, captchaID, input string) (*SMSRequestResult, error) {
	if s.storageMgr == nil {
		return nil, errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}
	adapter, err := s.requireSupportedAdapter(carrier)
	if err != nil {
		return nil, err
	}

	sms, ok := adapter.(smsAdapter)
	if !ok {
		return nil, errors.New("[UNSUPPORTED_AUTH] 该运营商不支持短信登录，请使用设置中提供的验证方式")
	}
	phone := sanitizePhone(rawPhone)
	if !phoneRegex.MatchString(phone) {
		return nil, errors.New("[INVALID_PHONE] 请输入有效的 11 位中国大陆手机号")
	}

	key := smsCooldownKey(adapter.Info().ID, phone)

	s.opLock.Lock()
	state, _, loadErr := s.storageMgr.LoadTelecomState()
	if loadErr != nil {
		s.opLock.Unlock()
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取本地短信冷却记录失败: %w", loadErr)
	}
	nowUnix := s.now().Unix()
	if wait := cooldownRemaining(state.SMSCooldowns[key], nowUnix); wait > 0 {
		s.opLock.Unlock()
		return nil, fmt.Errorf("[SMS_COOLDOWN] 请 %d 秒后再申请验证码", wait)
	}
	// Persist cooldown before invoking the carrier endpoint so rapid retries cannot spam SMS.
	state.SMSCooldowns[key] = nowUnix
	pruneExpiredCooldowns(state.SMSCooldowns, nowUnix)
	if saveErr := s.storageMgr.SaveTelecomState(state); saveErr != nil {
		s.opLock.Unlock()
		return nil, fmt.Errorf("[STORAGE_ERROR] 保存短信冷却记录失败: %w", saveErr)
	}
	s.opLock.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	var reqErr error
	if mobile, ok := sms.(*smsCookieAdapter); ok && adapter.Info().ID == CarrierMobile {
		reqErr = mobile.requestMobileSMS(ctx, phone, captchaID, input)
	} else {
		reqErr = sms.RequestSMS(ctx, phone)
	}
	cancel()
	if errors.Is(reqErr, errSMSPuzzle) || errors.Is(reqErr, errSMSNotSent) {
		// Roll back only this reservation if an SMS was definitely not sent.
		// Keep the cooldown for rate limiting and ambiguous delivery failures.
		s.opLock.Lock()
		latest, _, err := s.storageMgr.LoadTelecomState()
		if err == nil && latest.SMSCooldowns[key] == nowUnix {
			delete(latest.SMSCooldowns, key)
			err = s.storageMgr.SaveTelecomState(latest)
		}
		s.opLock.Unlock()
		if err != nil {
			return nil, fmt.Errorf("[STORAGE_ERROR] 更新短信冷却记录失败: %w", err)
		}
	}
	if reqErr != nil {
		return nil, translateCarrierError(reqErr, adapter.Info().Name, "发送短信验证码")
	}

	return &SMSRequestResult{
		Carrier:         adapter.Info().ID,
		PhoneMasked:     MaskPhone(phone),
		CooldownSeconds: SMSCooldownSeconds,
	}, nil
}

func (s *Service) GetChinaTelecomSMSPuzzle(phone string) (*SMSPuzzle, error) {
	a, ok := s.adapters[CarrierTelecom].(*chinaTelecomAdapter)
	if !ok {
		return nil, errors.New("[UNSUPPORTED_AUTH] 当前电信登录方式不支持拼图验证")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	puzzle, err := a.puzzle(ctx, sanitizePhone(phone))
	if err != nil {
		return nil, translateCarrierError(err, a.Info().Name, "获取验证图片")
	}
	return puzzle, nil
}

func (s *Service) VerifyChinaTelecomSMSPuzzle(phone, id string, points []SliderPoint) error {
	a, ok := s.adapters[CarrierTelecom].(*chinaTelecomAdapter)
	if !ok {
		return errors.New("[UNSUPPORTED_AUTH] 当前电信登录方式不支持拼图验证")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.verifyPuzzle(ctx, sanitizePhone(phone), id, points); err != nil {
		return translateCarrierError(err, a.Info().Name, "拼图验证")
	}
	return nil
}

func (s *Service) LoginWithSMS(carrier, name, phone, code, existingAccountID string) (*AccountDisplay, error) {
	return s.login(carrier, name, phone, code, existingAccountID, true)
}

func (s *Service) LoginWithCredential(carrier, name, phone, secret, existingAccountID string) (*AccountDisplay, error) {
	return s.login(carrier, name, phone, secret, existingAccountID, false)
}

func (s *Service) login(carrier, name, rawPhone, secret, existingAccountID string, bySMS bool) (*AccountDisplay, error) {
	if s.storageMgr == nil {
		return nil, errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}
	adapter, err := s.requireSupportedAdapter(carrier)
	if err != nil {
		return nil, err
	}
	carrierID := adapter.Info().ID

	phone := sanitizePhone(rawPhone)
	if !phoneRegex.MatchString(phone) {
		return nil, errors.New("[INVALID_PHONE] 请输入有效的 11 位中国大陆手机号")
	}
	secret = strings.TrimSpace(secret)
	var authenticate func(context.Context, string, string) (*cred.TelecomCredentialPayload, error)
	if sms, ok := adapter.(smsAdapter); bySMS && ok {
		if !smsCodeRegex.MatchString(secret) {
			return nil, errors.New("[INVALID_CODE] 请输入 6 位数字短信验证码")
		}
		authenticate = sms.LoginSMS
	} else if login, ok := adapter.(credentialAdapter); !bySMS && ok {
		authenticate = login.LoginCredential
	} else {
		return nil, errors.New("[UNSUPPORTED_AUTH] 该运营商不支持此登录方式")
	}

	targetID := strings.TrimSpace(existingAccountID)
	trimmedName := strings.TrimSpace(name)

	// Validate uniqueness or reauth target before hitting the carrier login endpoint.
	s.opLock.Lock()
	preState, _, loadErr := s.storageMgr.LoadTelecomState()
	s.opLock.Unlock()
	if loadErr != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取运营商号码存储失败: %w", loadErr)
	}
	if targetID != "" {
		found := false
		for _, r := range preState.Accounts {
			if r.ID == targetID {
				found = true
				if r.Carrier != carrierID {
					return nil, errors.New("[INVALID_INPUT] 重新验证的运营商与原号码不一致")
				}
				if r.Phone != phone {
					return nil, errors.New("[INVALID_INPUT] 重新验证的手机号与原号码不一致")
				}
				break
			}
		}
		if !found {
			return nil, errors.New("[NOT_FOUND] 未找到需要重新验证的号码记录")
		}
	} else {
		for _, r := range preState.Accounts {
			if r.Carrier == carrierID && r.Phone == phone {
				return nil, errors.New("[DUPLICATE_PHONE] 该手机号已添加，如需刷新登录状态请点击「重新验证」")
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	credPayload, loginErr := authenticate(ctx, phone, secret)
	cancel()
	if loginErr != nil {
		return nil, translateCarrierError(loginErr, adapter.Info().Name, "登录")
	}

	// New carriers must return actual usage before an imported or renewed session
	// can replace the previous one. Preserve Broadnet's existing SMS behavior.
	fetchCtx, fetchCancel := context.WithTimeout(context.Background(), 25*time.Second)
	initialSnap, fetchErr := adapter.FetchUsage(fetchCtx, phone, credPayload, true, true)
	fetchCancel()
	if fetchErr != nil && carrierID != CarrierBroadnet {
		return nil, translateCarrierError(fetchErr, adapter.Info().Name, "首次查询余量")
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	state, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取运营商号码存储失败: %w", err)
	}

	var usageSnap storage.TelecomUsageSnapshot
	if initialSnap != nil {
		usageSnap = *initialSnap
	} else {
		usageSnap = storage.TelecomUsageSnapshot{
			Unavailable: []string{},
			AuthInvalid: false,
		}
		if fetchErr != nil {
			usageSnap.ErrorMessage = formatUserErrorMessage(translateCarrierError(fetchErr, adapter.Info().Name, "首次查询余量"))
		}
	}

	if targetID != "" {
		idx := -1
		for i := range state.Accounts {
			if state.Accounts[i].ID == targetID {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, errors.New("[NOT_FOUND] 未找到需要重新验证的号码记录")
		}
		if err := s.creds.Write(targetID, credPayload); err != nil {
			return nil, fmt.Errorf("[CRED_WRITE_ERROR] 保存运营商登录凭据失败: %w", err)
		}
		if trimmedName != "" {
			state.Accounts[idx].Name = trimmedName
		}
		if initialSnap != nil {
			state.Accounts[idx].Usage = usageSnap
		} else {
			// Preserve last known numeric metrics if initial fetch had a transient error, but clear AuthInvalid.
			state.Accounts[idx].Usage.AuthInvalid = false
			state.Accounts[idx].Usage.ErrorMessage = usageSnap.ErrorMessage
		}
		if err := s.storageMgr.SaveTelecomState(state); err != nil {
			return nil, fmt.Errorf("[STORAGE_ERROR] 保存运营商号码失败: %w", err)
		}
		disp := toAccountDisplay(state.Accounts[idx])
		return &disp, nil
	}

	for _, r := range state.Accounts {
		if r.Carrier == carrierID && r.Phone == phone {
			return nil, errors.New("[DUPLICATE_PHONE] 该手机号已添加，如需刷新登录状态请点击「重新验证」")
		}
	}

	accountID := uuid.NewString()
	displayName := trimmedName
	if displayName == "" {
		displayName = nextDefaultTelecomName(adapter.Info().Name, state.Accounts, carrierID)
	}

	if err := s.creds.Write(accountID, credPayload); err != nil {
		return nil, fmt.Errorf("[CRED_WRITE_ERROR] 保存运营商登录凭据失败: %w", err)
	}

	rec := storage.TelecomAccountRecord{
		ID:          accountID,
		Carrier:     carrierID,
		Name:        displayName,
		Phone:       phone,
		PhoneMasked: MaskPhone(phone),
		CreatedAt:   s.now().UTC().Format(time.RFC3339),
		Usage:       usageSnap,
	}
	state.Accounts = append(state.Accounts, rec)
	if err := s.storageMgr.SaveTelecomState(state); err != nil {
		_ = s.creds.Delete(accountID)
		return nil, fmt.Errorf("[STORAGE_ERROR] 保存运营商号码失败: %w", err)
	}

	disp := toAccountDisplay(rec)
	return &disp, nil
}

// UpdateAccountName renames an existing telecom phone account.
func (s *Service) UpdateAccountName(accountID string, name string) (*AccountDisplay, error) {
	if s.storageMgr == nil {
		return nil, errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}
	accountID = strings.TrimSpace(accountID)
	trimmedName := strings.TrimSpace(name)
	if accountID == "" {
		return nil, errors.New("[NOT_FOUND] 未找到指定的号码记录")
	}
	if trimmedName == "" {
		return nil, errors.New("[INVALID_INPUT] 请输入有效的号码备注名称")
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	state, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取运营商号码失败: %w", err)
	}
	for i := range state.Accounts {
		if state.Accounts[i].ID == accountID {
			state.Accounts[i].Name = trimmedName
			if err := s.storageMgr.SaveTelecomState(state); err != nil {
				return nil, fmt.Errorf("[STORAGE_ERROR] 保存运营商号码失败: %w", err)
			}
			disp := toAccountDisplay(state.Accounts[i])
			return &disp, nil
		}
	}
	return nil, errors.New("[NOT_FOUND] 未找到指定的号码记录")
}

// RefreshAccount refreshes core usage, monthly bill, and allowance details for one telecom account.
func (s *Service) RefreshAccount(accountID string) (*AccountDisplay, error) {
	if s.storageMgr == nil {
		return nil, errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}
	state, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取运营商号码失败: %w", err)
	}

	var target *storage.TelecomAccountRecord
	for i := range state.Accounts {
		if state.Accounts[i].ID == accountID {
			copyRec := state.Accounts[i]
			target = &copyRec
			break
		}
	}
	if target == nil {
		return nil, errors.New("[NOT_FOUND] 未找到指定的号码记录")
	}

	adapter, err := s.requireSupportedAdapter(target.Carrier)
	if err != nil {
		return nil, err
	}

	payload, readErr := s.creds.Read(target.ID)
	if readErr != nil {
		if errors.Is(readErr, cred.ErrNotFound) {
			s.markRefreshFailure(target.ID, true, "本地会话凭据已丢失，请前往设置重新验证")
			return nil, errors.New("[AUTH_EXPIRED] 本地会话凭据已丢失，请前往设置重新验证")
		}
		return nil, fmt.Errorf("[CRED_READ_ERROR] 读取运营商凭据失败: %w", readErr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	snap, fetchErr := adapter.FetchUsage(ctx, target.Phone, payload, true, true)
	cancel()
	if fetchErr != nil {
		translated := translateCarrierError(fetchErr, adapter.Info().Name, "查询余量")
		isExpired := errors.Is(fetchErr, ErrAuthExpired)
		s.markRefreshFailure(target.ID, isExpired, formatUserErrorMessage(translated))
		return nil, translated
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	latest, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取运营商号码失败: %w", err)
	}
	for i := range latest.Accounts {
		if latest.Accounts[i].ID == accountID {
			latest.Accounts[i].Usage = *snap
			if err := s.storageMgr.SaveTelecomState(latest); err != nil {
				return nil, fmt.Errorf("[STORAGE_ERROR] 保存运营商余量失败: %w", err)
			}
			disp := toAccountDisplay(latest.Accounts[i])
			return &disp, nil
		}
	}
	return nil, errors.New("[NOT_FOUND] 未找到指定的号码记录")
}

// RefreshAllAccounts refreshes stored telecom accounts concurrently.
// If carrierFilter is non-empty, only accounts of that carrier are refreshed.
// If skipExpired is true (used by background polling), accounts already marked AuthInvalid are skipped.
func (s *Service) RefreshAllAccounts(
	carrierFilter string,
	skipExpired bool,
	onProgress func(BatchRefreshResult),
) ([]BatchRefreshResult, error) {
	if !s.opLock.TryLock() {
		return nil, errors.New("[BUSY] 正在操作运营商号码，请稍候")
	}
	if s.storageMgr == nil {
		s.opLock.Unlock()
		return []BatchRefreshResult{}, nil
	}
	state, _, err := s.storageMgr.LoadTelecomState()
	s.opLock.Unlock()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取运营商号码失败: %w", err)
	}

	filter := normalizeCarrier(carrierFilter)
	targets := make([]storage.TelecomAccountRecord, 0, len(state.Accounts))
	for _, rec := range state.Accounts {
		if filter != "" && rec.Carrier != filter {
			continue
		}
		if skipExpired && rec.Usage.AuthInvalid {
			continue
		}
		adapter, ok := s.adapters[rec.Carrier]
		if !ok || !adapter.Info().Supported {
			continue
		}
		targets = append(targets, rec)
	}
	if len(targets) == 0 {
		return []BatchRefreshResult{}, nil
	}

	type workResult struct {
		idx         int
		result      BatchRefreshResult
		updatedSnap *storage.TelecomUsageSnapshot
	}

	jobs := make(chan int, len(targets))
	outCh := make(chan workResult, len(targets))

	workers := defaultTelecomRefreshConcurrency
	if len(targets) < workers {
		workers = len(targets)
	}

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				rec := targets[idx]
				label := firstNonEmpty(rec.Name, rec.PhoneMasked, rec.ID)
				adapter := s.adapters[rec.Carrier]

				payload, readErr := s.creds.Read(rec.ID)
				if readErr != nil {
					nextSnap := rec.Usage
					nextSnap.AuthInvalid = true
					nextSnap.ErrorMessage = "本地会话凭据已丢失，请前往设置重新验证"
					disp := toAccountDisplay(withUsage(rec, nextSnap))
					res := BatchRefreshResult{
						AccountID: rec.ID,
						Carrier:   rec.Carrier,
						Label:     label,
						Success:   false,
						Account:   &disp,
						Error:     nextSnap.ErrorMessage,
					}
					if onProgress != nil {
						onProgress(res)
					}
					outCh <- workResult{idx: idx, result: res, updatedSnap: &nextSnap}
					continue
				}

				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				snap, fetchErr := adapter.FetchUsage(ctx, rec.Phone, payload, true, true)
				cancel()
				if fetchErr != nil {
					translated := translateCarrierError(fetchErr, adapter.Info().Name, "查询余量")
					msg := formatUserErrorMessage(translated)
					nextSnap := rec.Usage
					if errors.Is(fetchErr, ErrAuthExpired) {
						nextSnap.AuthInvalid = true
					}
					nextSnap.ErrorMessage = msg
					disp := toAccountDisplay(withUsage(rec, nextSnap))
					res := BatchRefreshResult{
						AccountID: rec.ID,
						Carrier:   rec.Carrier,
						Label:     label,
						Success:   false,
						Account:   &disp,
						Error:     msg,
					}
					if onProgress != nil {
						onProgress(res)
					}
					outCh <- workResult{idx: idx, result: res, updatedSnap: &nextSnap}
					continue
				}

				disp := toAccountDisplay(withUsage(rec, *snap))
				res := BatchRefreshResult{
					AccountID: rec.ID,
					Carrier:   rec.Carrier,
					Label:     label,
					Success:   true,
					Account:   &disp,
				}
				if onProgress != nil {
					onProgress(res)
				}
				outCh <- workResult{idx: idx, result: res, updatedSnap: snap}
			}
		}()
	}

	for i := range targets {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	close(outCh)

	results := make([]BatchRefreshResult, len(targets))
	snapsByID := make(map[string]storage.TelecomUsageSnapshot, len(targets))
	for wr := range outCh {
		results[wr.idx] = wr.result
		if wr.updatedSnap != nil {
			snapsByID[targets[wr.idx].ID] = *wr.updatedSnap
		}
	}

	s.opLock.Lock()
	latest, _, loadErr := s.storageMgr.LoadTelecomState()
	if loadErr == nil {
		for i := range latest.Accounts {
			if snap, ok := snapsByID[latest.Accounts[i].ID]; ok {
				latest.Accounts[i].Usage = snap
			}
		}
		_ = s.storageMgr.SaveTelecomState(latest)
	}
	s.opLock.Unlock()

	return results, nil
}

// DeleteAccount removes a telecom phone record and deletes its Windows Credential Manager entry.
func (s *Service) DeleteAccount(accountID string) error {
	if s.storageMgr == nil {
		return errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	state, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return fmt.Errorf("[STORAGE_ERROR] 读取运营商号码失败: %w", err)
	}

	filtered := make([]storage.TelecomAccountRecord, 0, len(state.Accounts))
	found := false
	for _, r := range state.Accounts {
		if r.ID == accountID {
			found = true
			continue
		}
		filtered = append(filtered, r)
	}
	if !found {
		return errors.New("[NOT_FOUND] 未找到指定的号码记录")
	}

	state.Accounts = filtered
	if err := s.storageMgr.SaveTelecomState(state); err != nil {
		return fmt.Errorf("[STORAGE_ERROR] 保存运营商号码失败: %w", err)
	}
	if err := s.creds.Delete(accountID); err != nil && !errors.Is(err, cred.ErrNotFound) {
		return fmt.Errorf("[CRED_DELETE_ERROR] 删除运营商凭据失败: %w", err)
	}
	return nil
}

func (s *Service) requireSupportedAdapter(rawCarrier string) (CarrierAdapter, error) {
	id := normalizeCarrier(rawCarrier)
	adapter, ok := s.adapters[id]
	if !ok {
		return nil, fmt.Errorf("[INVALID_CARRIER] 未知的运营商: %s", rawCarrier)
	}
	if !adapter.Info().Supported {
		return nil, fmt.Errorf("[CARRIER_NOT_SUPPORTED] %s 暂未接入查询协议，敬请期待后续支持", adapter.Info().Name)
	}
	return adapter, nil
}

func (s *Service) markRefreshFailure(accountID string, authInvalid bool, errMsg string) {
	s.opLock.Lock()
	defer s.opLock.Unlock()

	state, _, err := s.storageMgr.LoadTelecomState()
	if err != nil {
		return
	}
	for i := range state.Accounts {
		if state.Accounts[i].ID == accountID {
			if authInvalid {
				state.Accounts[i].Usage.AuthInvalid = true
			}
			state.Accounts[i].Usage.ErrorMessage = errMsg
			_ = s.storageMgr.SaveTelecomState(state)
			return
		}
	}
}

// MaskPhone masks the middle four digits of an 11-digit mainland China phone number.
func MaskPhone(phone string) string {
	p := sanitizePhone(phone)
	if len(p) == 11 {
		return p[:3] + "****" + p[7:]
	}
	if len(p) <= 4 {
		return "****"
	}
	return p[:2] + "****" + p[len(p)-2:]
}

func sanitizePhone(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}

func normalizeCarrier(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func smsCooldownKey(carrier, phone string) string {
	return carrier + ":" + phone
}

func cooldownRemaining(lastSentUnix, nowUnix int64) int {
	if lastSentUnix <= 0 {
		return 0
	}
	elapsed := nowUnix - lastSentUnix
	if elapsed < 0 {
		return SMSCooldownSeconds
	}
	rem := int64(SMSCooldownSeconds) - elapsed
	if rem <= 0 {
		return 0
	}
	return int(rem)
}

func pruneExpiredCooldowns(m map[string]int64, nowUnix int64) {
	for k, ts := range m {
		if cooldownRemaining(ts, nowUnix) == 0 {
			delete(m, k)
		}
	}
}

func translateCarrierError(err error, carrierName string, action string) error {
	var mobileErr *mobileFormError
	if errors.As(err, &mobileErr) {
		return mobileErr
	}
	switch {
	case errors.Is(err, errSMSPuzzle):
		return errors.New("[SMS_PUZZLE_REQUIRED] 请完成中国电信拼图验证")
	case errors.Is(err, errPuzzleExpired):
		return errors.New("[SMS_PUZZLE_EXPIRED] 拼图已失效，请重新发起验证")
	case errors.Is(err, errPuzzleRejected):
		return errors.New("[SMS_PUZZLE_REJECTED] 拼图验证未通过，请换一张再试")
	case errors.Is(err, ErrAuthExpired):
		return fmt.Errorf("[AUTH_EXPIRED] %s会话已过期，请前往设置重新验证", carrierName)
	case errors.Is(err, ErrInvalidSecret):
		return fmt.Errorf("[INVALID_CREDENTIAL] 请检查%s的登录凭据是否完整、有效", carrierName)
	case errors.Is(err, ErrPhoneMismatch):
		return errors.New("[PHONE_MISMATCH] 营业厅会话与填写的手机号不一致，请切换号码后重试")
	case errors.Is(err, ErrDeviceVerification):
		return fmt.Errorf("[DEVICE_VERIFICATION] %s需要额外验证，请先在官方营业厅完成验证后重试或导入登录会话", carrierName)
	case errors.Is(err, ErrInvalidCode):
		return errors.New("[INVALID_CODE] 短信登录被拒绝，请检查手机号、验证码及有效期")
	case errors.Is(err, ErrCannotConnect):
		return fmt.Errorf("[CARRIER_NETWORK_ERROR] 连接%s服务器失败，请检查网络或稍后重试", carrierName)
	case errors.Is(err, ErrProtocolError):
		return fmt.Errorf("[CARRIER_PROTOCOL_ERROR] %s返回的数据格式与当前客户端不匹配", carrierName)
	case errors.Is(err, ErrCarrierRejected):
		return fmt.Errorf("[CARRIER_REJECTED] %s未能%s，请稍后重试", carrierName, action)
	case errors.Is(err, ErrUnsupportedCarrier):
		return fmt.Errorf("[CARRIER_NOT_SUPPORTED] %s暂未接入查询协议", carrierName)
	default:
		return fmt.Errorf("[TELECOM_ERROR] %s%s失败: %v", carrierName, action, err)
	}
}

func formatUserErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if strings.HasPrefix(msg, "[") {
		if idx := strings.Index(msg, "] "); idx > 0 {
			return strings.TrimSpace(msg[idx+2:])
		}
	}
	return msg
}

func nextDefaultTelecomName(carrierName string, records []storage.TelecomAccountRecord, carrierID string) string {
	used := make(map[string]bool, len(records))
	count := 0
	for _, r := range records {
		if r.Carrier == carrierID {
			count++
			used[strings.TrimSpace(r.Name)] = true
		}
	}
	for i := 1; i <= count+100; i++ {
		candidate := fmt.Sprintf("%s号码 %d", carrierName, i)
		if !used[candidate] {
			return candidate
		}
	}
	return fmt.Sprintf("%s号码 %d", carrierName, count+1)
}

func withUsage(r storage.TelecomAccountRecord, snap storage.TelecomUsageSnapshot) storage.TelecomAccountRecord {
	r.Usage = snap
	return r
}

func toAccountDisplay(r storage.TelecomAccountRecord) AccountDisplay {
	usage := r.Usage
	if usage.Unavailable == nil {
		usage.Unavailable = []string{}
	}
	if usage.Resources != nil && usage.Resources.Allowances == nil {
		usage.Resources.Allowances = []storage.TelecomAllowance{}
	}
	masked := r.PhoneMasked
	if masked == "" {
		masked = MaskPhone(r.Phone)
	}
	return AccountDisplay{
		ID:          r.ID,
		Carrier:     r.Carrier,
		Name:        r.Name,
		Phone:       r.Phone,
		PhoneMasked: masked,
		CreatedAt:   r.CreatedAt,
		Usage:       usage,
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
