package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"graviton/internal/cred"

	"github.com/google/uuid"
)

// SwitchResult contains the outcome of an account switch.
type SwitchResult struct {
	Success          bool   `json:"success"`
	HotSwitched      bool   `json:"hotSwitched"`
	ClientRelaunched bool   `json:"clientRelaunched"`
	Message          string `json:"message"`
}

// ClientSwitcher manages switching the active account in the Antigravity client.
type ClientSwitcher struct {
	dbSync      *LegacyDBSync
	profileRoot string
	findMain    func() (*ProcessInfo, error)
}

// NewClientSwitcher creates a new ClientSwitcher instance.
func NewClientSwitcher(baseDir string) *ClientSwitcher {
	return &ClientSwitcher{
		dbSync:      &LegacyDBSync{},
		findMain:    FindRunningAntigravityMain,
		profileRoot: filepath.Join(baseDir, "profiles", "antigravity"),
	}
}

// SwitchAccount executes account switching according to client version and runtime status.
func (cs *ClientSwitcher) SwitchAccount(payload *cred.CredentialPayload, clientOverridePath, profileID string) (*SwitchResult, error) {
	if payload == nil {
		return nil, errors.New("cannot switch: nil credential payload")
	}
	if payload.Token.RefreshToken == "" || payload.Token.AccessToken == "" {
		return nil, errors.New("目标账号凭据不完整，请重新收录")
	}

	clientPath, err := DetectClientPath(clientOverridePath)
	if err != nil {
		return nil, err
	}
	version := DetectClientVersion(clientPath)
	if version == "" || !IsModernVersion(version) {
		for _, dbPath := range FindCandidateLegacyDBPaths(os.Getenv("APPDATA"), clientPath) {
			if cs.dbSync.ValidateDBSchema(dbPath) == nil {
				return cs.switchLegacy(payload, clientPath, dbPath)
			}
		}
	}
	var profile string
	if profileID != "" {
		profile, err = cs.accountProfile(profileID)
		if err != nil {
			return nil, err
		}
	}
	return cs.switchModern(payload, clientPath, profile, version)
}

func (cs *ClientSwitcher) accountProfile(accountID string) (string, error) {
	id, err := uuid.Parse(accountID)
	if err != nil || id == uuid.Nil {
		return "", errors.New("账号 ID 无效，无法打开独立环境")
	}
	dir := filepath.Join(cs.profileRoot, id.String())
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("创建账号环境失败: %w", err)
	}
	return dir, nil
}

func (cs *ClientSwitcher) stopClient(clientPath string, timeout time.Duration, recovery *switchRecovery) ([]string, error) {
	proc, err := cs.findMain()
	if err != nil {
		return nil, fmt.Errorf("检测客户端进程失败: %w", err)
	}
	if proc != nil && !strings.EqualFold(proc.ExePath, clientPath) {
		return nil, errors.New("运行中的 Antigravity 与设置的客户端路径不一致，请先关闭客户端")
	}
	if proc == nil {
		return nil, nil
	}
	args := proc.args
	if profileFlag(activeProfileDir(args), "runInBackground") {
		timeout = 2 * time.Second
	}
	if err := stopDesktopProcess(*proc, timeout); err != nil {
		return nil, err
	}
	// Never close an instance started by someone else during the wait.
	if running, err := cs.findMain(); err != nil {
		return nil, fmt.Errorf("重新检测客户端进程失败: %w", err)
	} else if running != nil {
		return nil, errors.New("检测到另一个 Antigravity 实例，未更改登录状态")
	}
	recovery.reopen = func() error {
		previous, err := LaunchClient(clientPath, args...)
		if err != nil {
			return err
		}
		return previous.Release()
	}
	return args, nil
}

func (cs *ClientSwitcher) switchModern(payload *cred.CredentialPayload, clientPath, profile, version string) (_ *SwitchResult, resultErr error) {
	update, err := cred.PrepareClientUpdate(payload, usesUnifiedSession(version))
	if err != nil {
		return nil, err
	}

	// Electron selects its configuration and session cache at process startup.
	recovery := switchRecovery{undoCredential: update.Rollback}
	args, err := cs.stopClient(clientPath, 5*time.Second, &recovery)
	if err != nil {
		return nil, err
	}
	defer recovery.finish(&resultErr)
	launchArgs := profileLaunchArgs(args, profile)
	dir := activeProfileDir(launchArgs)
	if err := recovery.clearSessionCaches(dir); err != nil {
		return nil, fmt.Errorf("清理旧会话缓存失败: %w", err)
	}
	if err := update.Apply(); err != nil {
		return nil, err
	}
	timeout := startupTimeout(dir)
	recovery.launched, err = LaunchClient(clientPath, launchArgs...)
	if err != nil {
		return nil, fmt.Errorf("启动 Antigravity 失败: %w", err)
	}
	if err := waitForDesktop(uint32(recovery.launched.Pid), timeout, func() bool {
		got, err := update.ReadActive()
		return err == nil && matchesActiveAccount(payload, got)
	}); err != nil {
		return nil, err
	}
	message := "已切换账号并重新启动 Antigravity"
	if profile != "" {
		message = "已打开账号独立环境"
	}
	return &SwitchResult{Success: true, ClientRelaunched: true, Message: message}, nil
}

// Do not replay the previous profile, cache paths, project arguments or login URLs.
func profileLaunchArgs(previous []string, profile string) []string {
	var args []string
	if profile != "" {
		args = append(args, "--user-data-dir="+profile)
	}
	for _, arg := range previous {
		flag, _, _ := strings.Cut(arg, "=")
		switch flag {
		case "--lang", "--disable-gpu", "--force-device-scale-factor", "--remote-debugging-port":
			args = append(args, arg)
		}
	}
	return args
}

func matchesActiveAccount(want, got *cred.CredentialPayload) bool {
	if got == nil || got.Token.RefreshToken == "" || got.Token.AccessToken == "" {
		return false
	}
	// Refresh tokens can rotate during startup. Compare the account identity.
	if want.IDTokenEmail != "" && got.IDTokenEmail != "" {
		return strings.EqualFold(got.IDTokenEmail, want.IDTokenEmail)
	}
	return got.Token.RefreshToken == want.Token.RefreshToken
}

func (r *switchRecovery) clearSessionCaches(profile string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	gemini := filepath.Join(home, ".gemini")
	paths := []string{
		filepath.Join(profile, "credential-user-scope"),
		filepath.Join(profile, "needs-auth-cache.json"),
		filepath.Join(gemini, "credential-user-scope"),
		filepath.Join(gemini, "needs-auth-cache.json"),
		filepath.Join(gemini, "antigravity", "credential-user-scope"),
		filepath.Join(gemini, "antigravity", "needs-auth-cache.json"),
	}
	if defaultDir := activeProfileDir(nil); !strings.EqualFold(defaultDir, profile) {
		paths = append(paths, filepath.Join(defaultDir, "credential-user-scope"), filepath.Join(defaultDir, "needs-auth-cache.json"))
	}
	for _, path := range paths {
		if err := r.capture(path); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (cs *ClientSwitcher) switchLegacy(payload *cred.CredentialPayload, clientPath, dbPath string) (_ *SwitchResult, resultErr error) {
	var recovery switchRecovery
	activeArgs, err := cs.stopClient(clientPath, 15*time.Second, &recovery)
	if err != nil {
		return nil, err
	}
	defer recovery.finish(&resultErr)

	expiryTime := payload.ParseExpiry()
	expirySecs := expiryTime.Unix()
	if expirySecs <= 0 {
		expirySecs = time.Now().Add(1 * time.Hour).Unix()
	}

	if err := recovery.captureStorage(filepath.Dir(dbPath)); err != nil {
		return nil, fmt.Errorf("备份旧版数据库失败: %w", err)
	}
	if recovery.db == nil {
		return nil, errors.New("旧版数据库已不存在")
	}
	err = cs.dbSync.injectInTransaction(
		dbPath,
		payload.Token.AccessToken,
		payload.Token.RefreshToken,
		expirySecs,
		payload.IDTokenEmail,
		false,
	)
	if err != nil {
		return nil, fmt.Errorf("旧版数据库写入失败: %w", err)
	}

	// Verify readback from legacy database
	_, readbackRT, _, _, err := cs.dbSync.ReadLegacyToken(dbPath)
	if err != nil || readbackRT != payload.Token.RefreshToken {
		return nil, errors.New("旧版数据库写入后回读校验失败")
	}

	if clientPath != "" {
		if recovery.launched, err = LaunchClient(clientPath, activeArgs...); err != nil {
			return nil, fmt.Errorf("启动 Antigravity 失败: %w", err)
		}
	}

	return &SwitchResult{
		Success:          true,
		ClientRelaunched: true,
		Message:          "凭据已更新",
	}, nil
}

// ReadCurrentClientCredential extracts the current logged-in credential from the client.
func (cs *ClientSwitcher) ReadCurrentClientCredential(clientOverridePath string) (*cred.CredentialPayload, error) {
	// 1. Try modern credential first
	c, err := cred.ReadClientCredential()
	if err != nil && !errors.Is(err, cred.ErrNotFound) {
		return nil, err
	}
	if err == nil && c != nil && c.Token.RefreshToken != "" {
		return c, nil
	}

	// 2. Try legacy SQLite DB
	clientPath, _ := DetectClientPath(clientOverridePath)
	appData := os.Getenv("APPDATA")
	candidates := FindCandidateLegacyDBPaths(appData, clientPath)

	for _, cp := range candidates {
		if _, err := os.Stat(cp); err == nil {
			at, rt, exp, email, err := cs.dbSync.ReadLegacyToken(cp)
			if err == nil && rt != "" {
				return &cred.CredentialPayload{
					Token: cred.TokenInfo{
						AccessToken:  at,
						TokenType:    "Bearer",
						RefreshToken: rt,
						Expiry:       time.Unix(exp, 0).UTC().Format(time.RFC3339Nano),
						ExpiresIn:    3600,
					},
					AuthMethod:   "consumer",
					IDTokenEmail: email,
				}, nil
			}
		}
	}

	if c != nil {
		return c, nil
	}
	return nil, errors.New("未检测到当前客户端登录凭据")
}
