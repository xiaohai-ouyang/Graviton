package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"graviton/internal/cred"
	"graviton/internal/device"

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
func (cs *ClientSwitcher) SwitchAccount(payload *cred.CredentialPayload, clientOverridePath, accountID string, deviceProfile device.Profile) (*SwitchResult, error) {
	if payload == nil {
		return nil, errors.New("cannot switch: nil credential payload")
	}
	if payload.Token.RefreshToken == "" || payload.Token.AccessToken == "" {
		return nil, errors.New("目标账号凭据不完整，请重新收录")
	}
	if !deviceProfile.Complete() {
		return nil, errors.New("账号设备指纹不完整，请重新收录该账号")
	}

	clientPath, err := DetectClientPath(clientOverridePath)
	if err != nil {
		return nil, err
	}
	version := DetectClientVersion(clientPath)
	if version == "" || !IsModernVersion(version) {
		for _, dbPath := range FindCandidateLegacyDBPaths(os.Getenv("APPDATA"), clientPath) {
			if cs.dbSync.ValidateDBSchema(dbPath) == nil {
				return cs.switchLegacy(payload, clientPath, dbPath, deviceProfile)
			}
		}
	}
	profile, err := cs.accountProfile(accountID)
	if err != nil {
		return nil, err
	}
	return cs.switchModern(payload, clientPath, profile, deviceProfile)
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
	cmdLine := GetProcessCommandLine(proc.PID)
	if cmdLine == "" {
		return nil, errors.New("无法读取启动参数，请先手动退出 Antigravity 后再切换")
	}
	args := ParseCommandLineArgs(cmdLine)
	if profileFlag(activeProfileDir(args), "runInBackground") {
		timeout = 0
	}
	manual := false
	if err := closeAndWait(proc.PID, timeout, func() bool {
		manual = true
		return promptClientQuit()
	}); err != nil {
		return nil, err
	}
	// A user may have reopened the client while the quit dialog was up.
	if manual {
		running, err := cs.findMain()
		if err != nil {
			return nil, fmt.Errorf("重新检测客户端进程失败: %w", err)
		}
		if running != nil {
			return nil, errors.New("检测到其他 Antigravity 进程，请完全退出后再切换")
		}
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

func (cs *ClientSwitcher) switchModern(payload *cred.CredentialPayload, clientPath, profile string, deviceProfile device.Profile) (_ *SwitchResult, resultErr error) {
	update, err := cred.PrepareClientUpdate(payload)
	if err != nil {
		return nil, err
	}

	// Electron selects its configuration and session cache at process startup.
	recovery := switchRecovery{undoCredential: update.Rollback}
	args, err := cs.stopClient(clientPath, 10*time.Second, &recovery)
	if err != nil {
		return nil, err
	}
	defer recovery.finish(&resultErr)
	if err := recovery.clearSessionCaches(profile); err != nil {
		return nil, fmt.Errorf("清理旧会话缓存失败: %w", err)
	}
	if err := update.Apply(); err != nil {
		return nil, err
	}
	if err := recovery.captureStorage(filepath.Join(profile, "User", "globalStorage")); err != nil {
		return nil, fmt.Errorf("备份客户端配置失败: %w", err)
	}
	// Inject the account's persistent device fingerprint into its isolated Electron profile before launch.
	if err := device.ApplyToGlobalStorageDir(filepath.Join(profile, "User", "globalStorage"), deviceProfile); err != nil {
		return nil, fmt.Errorf("写入账号设备指纹失败: %w", err)
	}
	timeout := startupTimeout(profile)
	recovery.launched, err = LaunchClient(clientPath, profileLaunchArgs(args, profile)...)
	if err != nil {
		return nil, fmt.Errorf("启动 Antigravity 失败: %w", err)
	}
	if !WaitForLanguageServer(uint32(recovery.launched.Pid), timeout) {
		return nil, errors.New("未检测到新客户端的语言服务，请确认 Antigravity 已启动并完成或跳过安装向导")
	}
	if err := verifyActiveAccount(payload); err != nil {
		return nil, err
	}
	return &SwitchResult{Success: true, ClientRelaunched: true, Message: "已打开账号独立环境"}, nil
}

// Do not replay the previous profile, cache paths, project arguments or login URLs.
func profileLaunchArgs(previous []string, profile string) []string {
	args := []string{"--user-data-dir=" + profile}
	for _, arg := range previous {
		flag, _, _ := strings.Cut(arg, "=")
		switch flag {
		case "--lang", "--disable-gpu", "--force-device-scale-factor", "--remote-debugging-port":
			args = append(args, arg)
		}
	}
	return args
}

func verifyActiveAccount(want *cred.CredentialPayload) error {
	got, err := cred.ReadClientCredential()
	if err != nil || got.Token.RefreshToken != want.Token.RefreshToken || !strings.EqualFold(got.IDTokenEmail, want.IDTokenEmail) {
		return errors.New("客户端当前凭据与目标账号不一致")
	}
	return nil
}

func (r *switchRecovery) clearSessionCaches(profile string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	gemini := filepath.Join(home, ".gemini")
	for _, path := range []string{
		filepath.Join(profile, "credential-user-scope"),
		filepath.Join(gemini, "credential-user-scope"),
		filepath.Join(gemini, "needs-auth-cache.json"),
		filepath.Join(gemini, "antigravity", "credential-user-scope"),
		filepath.Join(gemini, "antigravity", "needs-auth-cache.json"),
	} {
		if err := r.capture(path); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (cs *ClientSwitcher) switchLegacy(payload *cred.CredentialPayload, clientPath, dbPath string, deviceProfile device.Profile) (_ *SwitchResult, resultErr error) {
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

	// Inject the account's persistent device fingerprint next to the legacy state.vscdb.
	if err := device.ApplyToGlobalStorageDir(filepath.Dir(dbPath), deviceProfile); err != nil {
		return nil, fmt.Errorf("写入账号设备指纹失败: %w", err)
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
