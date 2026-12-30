package minimax

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"graviton/internal/cred"
	"graviton/internal/storage"

	"github.com/google/uuid"
)

const defaultBatchRefreshConcurrency = 3

// errAuthInvalid is the user-facing auth failure returned by fetchSnapshot. It carries the
// [AUTH_INVALID] prefix the frontend parses, and doubles as the sentinel refresh paths match on.
var errAuthInvalid = errors.New("[AUTH_INVALID] MiniMax API Key 无效或已失效，请检查后重试")

// CredStore abstracts MiniMax credential persistence so tests do not touch Windows Credential Manager.
type CredStore interface {
	Read(accountID string) (*cred.MiniMaxCredentialPayload, error)
	Write(accountID string, payload *cred.MiniMaxCredentialPayload) error
	Delete(accountID string) error
}

type windowsCredStore struct{}

func (windowsCredStore) Read(accountID string) (*cred.MiniMaxCredentialPayload, error) {
	return cred.ReadMiniMaxCredential(accountID)
}

func (windowsCredStore) Write(accountID string, payload *cred.MiniMaxCredentialPayload) error {
	return cred.WriteMiniMaxCredential(accountID, payload)
}

func (windowsCredStore) Delete(accountID string) error {
	return cred.DeleteMiniMaxCredential(accountID)
}

// Service manages MiniMax API key credentials, account metadata, and M Plan quota refresh.
type Service struct {
	storageMgr *storage.StorageManager
	client     *Client
	creds      CredStore
	now        func() time.Time

	opLock sync.Mutex
}

// NewService constructs a MiniMax Service with optional custom Client and CredStore.
func NewService(sm *storage.StorageManager, client *Client, credStore CredStore) *Service {
	if client == nil {
		client = NewClient(nil)
	}
	if credStore == nil {
		credStore = windowsCredStore{}
	}
	now := client.now
	if now == nil {
		now = time.Now
	}
	return &Service{
		storageMgr: sm,
		client:     client,
		creds:      credStore,
		now:        now,
	}
}

// IsBusy reports whether a MiniMax state-mutating operation is currently running.
func (s *Service) IsBusy() bool {
	if s.opLock.TryLock() {
		s.opLock.Unlock()
		return false
	}
	return true
}

// ListAccounts returns all stored MiniMax accounts in sanitized display form.
func (s *Service) ListAccounts() ([]AccountDisplay, error) {
	if s.storageMgr == nil {
		return []AccountDisplay{}, nil
	}
	records, _, err := s.storageMgr.LoadMiniMaxAccounts()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 加载 MiniMax 账号列表失败: %w", err)
	}
	out := make([]AccountDisplay, 0, len(records))
	for _, r := range records {
		out = append(out, toAccountDisplay(r))
	}
	return out, nil
}

// AddAccount validates an M Plan API key against GET /v1/token_plan/remains, stores the key in
// Windows Credential Manager, and persists metadata with the initial quota snapshot.
// Pay-as-you-go keys (sk-api...) are stored without any network call because they carry no
// M Plan quota, and the balance endpoint is not implemented yet.
func (s *Service) AddAccount(name string, rawAPIKey string, region string) (*AccountDisplay, error) {
	if s.storageMgr == nil {
		return nil, errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}

	apiKey := sanitizeAPIKeyInput(rawAPIKey)
	if apiKey == "" {
		return nil, errors.New("[INVALID_INPUT] 请输入有效的 MiniMax API Key")
	}
	normalizedRegion := NormalizeRegion(region)
	if _, err := BaseURLForRegion(normalizedRegion); err != nil {
		return nil, errors.New("[INVALID_INPUT] 区域只能是 global（国际）或 china（国内）")
	}
	fp := fingerprintAPIKey(apiKey)

	// Fast duplicate check before hitting the network.
	s.opLock.Lock()
	existing, _, err := s.storageMgr.LoadMiniMaxAccounts()
	s.opLock.Unlock()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号存储失败: %w", err)
	}
	for _, r := range existing {
		if r.KeyFingerprint != "" && r.KeyFingerprint == fp {
			return nil, errors.New("[DUPLICATE_KEY] 该 MiniMax API Key 已添加，请勿重复添加")
		}
	}

	var snapshot storage.MiniMaxQuotaSnapshot
	if IsPayAsYouGoKey(apiKey) {
		snapshot = notSubscribedSnapshot(s.now)
	} else {
		fetched, fetchErr := s.fetchSnapshot(apiKey, normalizedRegion)
		if fetchErr != nil {
			return nil, fetchErr
		}
		snapshot = *fetched
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	records, _, err := s.storageMgr.LoadMiniMaxAccounts()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号存储失败: %w", err)
	}
	for _, r := range records {
		if r.KeyFingerprint != "" && r.KeyFingerprint == fp {
			return nil, errors.New("[DUPLICATE_KEY] 该 MiniMax API Key 已添加，请勿重复添加")
		}
	}

	accountID := uuid.NewString()
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = nextDefaultAccountName(records)
	}

	if err := s.creds.Write(accountID, &cred.MiniMaxCredentialPayload{APIKey: apiKey}); err != nil {
		return nil, fmt.Errorf("[CRED_WRITE_ERROR] 保存 MiniMax API Key 凭据失败: %w", err)
	}

	rec := storage.MiniMaxAccountRecord{
		ID:             accountID,
		Name:           displayName,
		KeyPreview:     MaskAPIKey(apiKey),
		KeyFingerprint: fp,
		Region:         normalizedRegion,
		CreatedAt:      s.now().UTC().Format(time.RFC3339),
		Quota:          snapshot,
	}

	records = append(records, rec)
	if err := s.storageMgr.SaveMiniMaxAccounts(records); err != nil {
		_ = s.creds.Delete(accountID)
		return nil, fmt.Errorf("[STORAGE_ERROR] 保存 MiniMax 账号失败: %w", err)
	}

	disp := toAccountDisplay(rec)
	return &disp, nil
}

// UpdateAccount updates a MiniMax account's alias, region and/or replaces its API key.
// When rawAPIKey is non-empty, the new key is validated immediately before overwriting the
// stored credential and quota snapshot.
func (s *Service) UpdateAccount(accountID string, name string, rawAPIKey string, region string) (*AccountDisplay, error) {
	if s.storageMgr == nil {
		return nil, errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, errors.New("[NOT_FOUND] 未找到指定的 MiniMax 账号")
	}

	trimmedName := strings.TrimSpace(name)
	newKey := sanitizeAPIKeyInput(rawAPIKey)

	normalizedRegion := ""
	if strings.TrimSpace(region) != "" {
		normalizedRegion = NormalizeRegion(region)
		if _, err := BaseURLForRegion(normalizedRegion); err != nil {
			return nil, errors.New("[INVALID_INPUT] 区域只能是 global（国际）或 china（国内）")
		}
	}
	if trimmedName == "" && newKey == "" && normalizedRegion == "" {
		return nil, errors.New("[INVALID_INPUT] 请输入账号别名、新的 API Key 或区域")
	}

	var fp string
	if newKey != "" {
		fp = fingerprintAPIKey(newKey)
	}

	// Pre-check existence and key uniqueness before calling external API.
	s.opLock.Lock()
	records, _, err := s.storageMgr.LoadMiniMaxAccounts()
	s.opLock.Unlock()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号失败: %w", err)
	}

	found := false
	currentRegion := RegionGlobal
	for _, r := range records {
		if r.ID == accountID {
			found = true
			currentRegion = NormalizeRegion(r.Region)
			continue
		}
		if fp != "" && r.KeyFingerprint != "" && r.KeyFingerprint == fp {
			return nil, errors.New("[DUPLICATE_KEY] 该 MiniMax API Key 已被其他账号使用")
		}
	}
	if !found {
		return nil, errors.New("[NOT_FOUND] 未找到指定的 MiniMax 账号")
	}

	targetRegion := normalizedRegion
	if targetRegion == "" {
		targetRegion = currentRegion
	}

	var freshSnap *storage.MiniMaxQuotaSnapshot
	if newKey != "" {
		if IsPayAsYouGoKey(newKey) {
			snap := notSubscribedSnapshot(s.now)
			freshSnap = &snap
		} else {
			snap, fetchErr := s.fetchSnapshot(newKey, targetRegion)
			if fetchErr != nil {
				return nil, fetchErr
			}
			freshSnap = snap
		}
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	latest, _, err := s.storageMgr.LoadMiniMaxAccounts()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号失败: %w", err)
	}

	targetIdx := -1
	for i := range latest {
		if latest[i].ID == accountID {
			targetIdx = i
			continue
		}
		if fp != "" && latest[i].KeyFingerprint != "" && latest[i].KeyFingerprint == fp {
			return nil, errors.New("[DUPLICATE_KEY] 该 MiniMax API Key 已被其他账号使用")
		}
	}
	if targetIdx < 0 {
		return nil, errors.New("[NOT_FOUND] 未找到指定的 MiniMax 账号")
	}

	if newKey != "" {
		if err := s.creds.Write(accountID, &cred.MiniMaxCredentialPayload{APIKey: newKey}); err != nil {
			return nil, fmt.Errorf("[CRED_WRITE_ERROR] 更新 MiniMax API Key 凭据失败: %w", err)
		}
		latest[targetIdx].KeyPreview = MaskAPIKey(newKey)
		latest[targetIdx].KeyFingerprint = fp
		if freshSnap != nil {
			latest[targetIdx].Quota = *freshSnap
		}
	}

	if normalizedRegion != "" {
		latest[targetIdx].Region = normalizedRegion
	}
	if trimmedName != "" {
		latest[targetIdx].Name = trimmedName
	}

	if err := s.storageMgr.SaveMiniMaxAccounts(latest); err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 保存 MiniMax 账号失败: %w", err)
	}

	disp := toAccountDisplay(latest[targetIdx])
	return &disp, nil
}

// RefreshAccount refreshes the M Plan quota for a single MiniMax account.
func (s *Service) RefreshAccount(accountID string) (*AccountDisplay, error) {
	if s.storageMgr == nil {
		return nil, errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}
	records, _, err := s.storageMgr.LoadMiniMaxAccounts()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号失败: %w", err)
	}

	var target *storage.MiniMaxAccountRecord
	for i := range records {
		if records[i].ID == accountID {
			copyRec := records[i]
			target = &copyRec
			break
		}
	}
	if target == nil {
		return nil, errors.New("[NOT_FOUND] 未找到指定的 MiniMax 账号")
	}

	// Pay-as-you-go keys carry no M Plan quota and are never queried.
	if target.Quota.NotSubscribed {
		disp := toAccountDisplay(*target)
		return &disp, nil
	}

	payload, err := s.creds.Read(accountID)
	if err != nil {
		if errors.Is(err, cred.ErrNotFound) {
			s.markRefreshFailure(accountID, true, "本地凭据已丢失，请前往设置更新 API Key")
			return nil, errors.New("[AUTH_INVALID] MiniMax 凭据已丢失，请前往设置更新 API Key")
		}
		return nil, fmt.Errorf("[CRED_READ_ERROR] 读取 MiniMax 凭据失败: %w", err)
	}

	snapshot, fetchErr := s.fetchSnapshot(payload.APIKey, target.Region)
	if fetchErr != nil {
		if errors.Is(fetchErr, errAuthInvalid) {
			s.markRefreshFailure(accountID, true, "API Key 无效或已失效，请前往设置更新 Key")
			return nil, errors.New("[AUTH_INVALID] MiniMax API Key 已失效，请前往设置更新 Key")
		}
		s.markRefreshFailure(accountID, false, fetchErr.Error())
		return nil, fetchErr
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	latest, _, err := s.storageMgr.LoadMiniMaxAccounts()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号失败: %w", err)
	}
	for i := range latest {
		if latest[i].ID == accountID {
			latest[i].Quota = *snapshot
			if err := s.storageMgr.SaveMiniMaxAccounts(latest); err != nil {
				return nil, fmt.Errorf("[STORAGE_ERROR] 保存 MiniMax 额度失败: %w", err)
			}
			disp := toAccountDisplay(latest[i])
			return &disp, nil
		}
	}

	return nil, errors.New("[NOT_FOUND] 未找到指定的 MiniMax 账号")
}

// RefreshAllAccounts refreshes all stored MiniMax accounts concurrently with bounded workers.
// Pay-as-you-go accounts are reported as successful without any network call.
func (s *Service) RefreshAllAccounts(onProgress func(BatchRefreshResult)) ([]BatchRefreshResult, error) {
	return s.RefreshAccounts(nil, onProgress)
}

// RefreshAccounts restricts batch work to the selected IDs. A nil selection includes all accounts.
func (s *Service) RefreshAccounts(ids map[string]bool, onProgress func(BatchRefreshResult)) ([]BatchRefreshResult, error) {
	if !s.opLock.TryLock() {
		return nil, errors.New("[BUSY] 正在操作 MiniMax 账号，请稍候")
	}

	if s.storageMgr == nil {
		s.opLock.Unlock()
		return []BatchRefreshResult{}, nil
	}

	records, _, err := s.storageMgr.LoadMiniMaxAccounts()
	s.opLock.Unlock()
	if err != nil {
		return nil, fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号失败: %w", err)
	}
	if ids != nil {
		records = slices.DeleteFunc(records, func(r storage.MiniMaxAccountRecord) bool { return !ids[r.ID] })
	}
	if len(records) == 0 {
		return []BatchRefreshResult{}, nil
	}

	type workResult struct {
		idx         int
		result      BatchRefreshResult
		updatedSnap *storage.MiniMaxQuotaSnapshot
	}

	jobs := make(chan int, len(records))
	outCh := make(chan workResult, len(records))

	workers := defaultBatchRefreshConcurrency
	if len(records) < workers {
		workers = len(records)
	}

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				rec := records[idx]
				label := firstNonEmpty(rec.Name, rec.KeyPreview, rec.ID)

				if rec.Quota.NotSubscribed {
					disp := toAccountDisplay(rec)
					res := BatchRefreshResult{
						AccountID: rec.ID,
						Label:     label,
						Success:   true,
						Account:   &disp,
					}
					if onProgress != nil {
						onProgress(res)
					}
					outCh <- workResult{idx: idx, result: res}
					continue
				}

				payload, readErr := s.creds.Read(rec.ID)
				if readErr != nil {
					snap := rec.Quota
					snap.AuthInvalid = true
					snap.ErrorMessage = "本地凭据已丢失，请前往设置更新 API Key"
					disp := toAccountDisplay(withQuota(rec, snap))
					res := BatchRefreshResult{
						AccountID: rec.ID,
						Label:     label,
						Success:   false,
						Account:   &disp,
						Error:     "MiniMax 凭据已丢失，请前往设置更新 API Key",
					}
					if onProgress != nil {
						onProgress(res)
					}
					outCh <- workResult{idx: idx, result: res, updatedSnap: &snap}
					continue
				}

				snap, fetchErr := s.fetchSnapshot(payload.APIKey, rec.Region)
				if fetchErr != nil {
					nextSnap := rec.Quota
					errMsg := fetchErr.Error()
					if errors.Is(fetchErr, errAuthInvalid) {
						nextSnap.AuthInvalid = true
						nextSnap.ErrorMessage = "API Key 无效或已失效，请前往设置更新 Key"
						errMsg = "API Key 已失效，请前往设置更新 Key"
					} else {
						nextSnap.ErrorMessage = errMsg
					}
					disp := toAccountDisplay(withQuota(rec, nextSnap))
					res := BatchRefreshResult{
						AccountID: rec.ID,
						Label:     label,
						Success:   false,
						Account:   &disp,
						Error:     errMsg,
					}
					if onProgress != nil {
						onProgress(res)
					}
					outCh <- workResult{idx: idx, result: res, updatedSnap: &nextSnap}
					continue
				}

				disp := toAccountDisplay(withQuota(rec, *snap))
				res := BatchRefreshResult{
					AccountID: rec.ID,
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

	for i := range records {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	close(outCh)

	results := make([]BatchRefreshResult, len(records))
	snapsByID := make(map[string]storage.MiniMaxQuotaSnapshot, len(records))
	for wr := range outCh {
		results[wr.idx] = wr.result
		if wr.updatedSnap != nil {
			snapsByID[records[wr.idx].ID] = *wr.updatedSnap
		}
	}

	s.opLock.Lock()
	latest, _, loadErr := s.storageMgr.LoadMiniMaxAccounts()
	if loadErr == nil {
		for i := range latest {
			if snap, ok := snapsByID[latest[i].ID]; ok {
				latest[i].Quota = snap
			}
		}
		_ = s.storageMgr.SaveMiniMaxAccounts(latest)
	}
	s.opLock.Unlock()

	return results, nil
}

// DeleteAccount removes a MiniMax account record and deletes its Windows Credential Manager entry.
func (s *Service) DeleteAccount(accountID string) error {
	if s.storageMgr == nil {
		return errors.New("[STORAGE_ERROR] 存储管理器未初始化")
	}

	s.opLock.Lock()
	defer s.opLock.Unlock()

	records, _, err := s.storageMgr.LoadMiniMaxAccounts()
	if err != nil {
		return fmt.Errorf("[STORAGE_ERROR] 读取 MiniMax 账号失败: %w", err)
	}

	filtered := make([]storage.MiniMaxAccountRecord, 0, len(records))
	found := false
	for _, r := range records {
		if r.ID == accountID {
			found = true
			continue
		}
		filtered = append(filtered, r)
	}
	if !found {
		return errors.New("[NOT_FOUND] 未找到指定的 MiniMax 账号")
	}

	if err := s.storageMgr.SaveMiniMaxAccounts(filtered); err != nil {
		return fmt.Errorf("[STORAGE_ERROR] 保存 MiniMax 账号失败: %w", err)
	}
	if err := s.creds.Delete(accountID); err != nil && !errors.Is(err, cred.ErrNotFound) {
		return fmt.Errorf("[CRED_DELETE_WARNING] 删除 MiniMax 凭据失败: %w", err)
	}
	return nil
}

// fetchSnapshot queries the quota endpoint and maps failures to user-facing [CODE] errors.
func (s *Service) fetchSnapshot(apiKey string, region string) (*storage.MiniMaxQuotaSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	snap, err := s.client.FetchQuota(ctx, apiKey, region)
	if err != nil {
		if errors.Is(err, ErrAuthInvalid) {
			return nil, errAuthInvalid
		}
		if errors.Is(err, ErrNoPrimaryModel) {
			return nil, fmt.Errorf("[MINIMAX_QUOTA_ERROR] 未查询到主模型额度: %w", err)
		}
		return nil, fmt.Errorf("[MINIMAX_QUOTA_ERROR] 查询 MiniMax 额度失败: %w", err)
	}
	return snap, nil
}

func notSubscribedSnapshot(now func() time.Time) storage.MiniMaxQuotaSnapshot {
	return storage.MiniMaxQuotaSnapshot{
		NotSubscribed:   true,
		LastRefreshedAt: now().UTC().Format(time.RFC3339),
	}
}

func (s *Service) markRefreshFailure(accountID string, authInvalid bool, errMsg string) {
	s.opLock.Lock()
	defer s.opLock.Unlock()

	records, _, err := s.storageMgr.LoadMiniMaxAccounts()
	if err != nil {
		return
	}
	for i := range records {
		if records[i].ID == accountID {
			if authInvalid {
				records[i].Quota.AuthInvalid = true
			}
			records[i].Quota.ErrorMessage = errMsg
			_ = s.storageMgr.SaveMiniMaxAccounts(records)
			return
		}
	}
}

// MaskAPIKey produces a non-sensitive preview like "sk-cp-1...abcd".
func MaskAPIKey(apiKey string) string {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return ""
	}
	runes := []rune(key)
	n := len(runes)
	if n <= 8 {
		if n <= 4 {
			return "****"
		}
		return string(runes[:2]) + "..." + string(runes[n-2:])
	}
	if strings.HasPrefix(strings.ToLower(key), "sk-") && n >= 12 {
		return string(runes[:7]) + "..." + string(runes[n-4:])
	}
	return string(runes[:4]) + "..." + string(runes[n-4:])
}

func sanitizeAPIKeyInput(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 7 && strings.EqualFold(s[:7], "bearer ") {
		s = strings.TrimSpace(s[7:])
	}
	return s
}

func fingerprintAPIKey(apiKey string) string {
	sum := sha256.Sum256([]byte(apiKey))
	return hex.EncodeToString(sum[:])
}

func nextDefaultAccountName(records []storage.MiniMaxAccountRecord) string {
	used := make(map[string]bool, len(records))
	for _, r := range records {
		used[strings.TrimSpace(r.Name)] = true
	}
	for i := 1; i <= len(records)+100; i++ {
		candidate := fmt.Sprintf("MiniMax 账号 %d", i)
		if !used[candidate] {
			return candidate
		}
	}
	return fmt.Sprintf("MiniMax 账号 %d", len(records)+1)
}

func withQuota(r storage.MiniMaxAccountRecord, snap storage.MiniMaxQuotaSnapshot) storage.MiniMaxAccountRecord {
	r.Quota = snap
	return r
}

func toAccountDisplay(r storage.MiniMaxAccountRecord) AccountDisplay {
	return AccountDisplay{
		ID:         r.ID,
		Name:       r.Name,
		KeyPreview: r.KeyPreview,
		Region:     NormalizeRegion(r.Region),
		CreatedAt:  r.CreatedAt,
		Quota:      r.Quota,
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
