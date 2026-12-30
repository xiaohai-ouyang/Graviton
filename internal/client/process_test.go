//go:build windows

package client

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"graviton/internal/cred"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDesktopLifecycleSettings(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	dir := filepath.Join(root, "Antigravity")
	require.NoError(t, os.Mkdir(dir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app_storage.json"),
		[]byte(`{"runInBackground":"true","ide-install-wizard-shown":"true"}`), 0600))
	require.True(t, profileFlag(activeProfileDir(nil), "runInBackground"))
	require.Equal(t, 20*time.Second, startupTimeout(dir))

	other := filepath.Join(root, "独立 环境")
	require.NoError(t, os.Mkdir(other, 0700))
	require.Equal(t, 5*time.Minute, startupTimeout(other))
	require.NoError(t, os.WriteFile(filepath.Join(other, "app_storage.json"),
		[]byte(`{"runInBackground":false,"ide-install-wizard-shown":"false"}`), 0600))
	for _, args := range [][]string{{"--user-data-dir=" + other}, {"--lang=zh", "--user-data-dir", other}} {
		require.Equal(t, other, activeProfileDir(args))
		require.False(t, profileFlag(activeProfileDir(args), "runInBackground"))
		require.Equal(t, 5*time.Minute, startupTimeout(activeProfileDir(args)))
	}
}

func TestWaitForLanguageServerStopsOnExit(t *testing.T) {
	// Use an empty test subprocess so no desktop or real account is involved.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	require.NoError(t, cmd.Start())
	start := time.Now()
	err := waitForDesktop(uint32(cmd.Process.Pid), 10*time.Second, func() bool { return true })
	require.NoError(t, cmd.Wait())
	require.Error(t, err)
	require.Less(t, time.Since(start), 10*time.Second)
}

func TestAccountProfileIsolation(t *testing.T) {
	base := filepath.Join(t.TempDir(), "用户 数据")
	cs := NewClientSwitcher(base)
	const a = "36283d32-f9eb-4075-b279-25056cb83822"
	const b = "48516940-3342-4a61-9b43-b4452bce5a7d"
	first, err := cs.accountProfile(a)
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(first, "Session Storage"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(first, "app_storage.json"), []byte("{}"), 0600))
	second, err := cs.accountProfile(b)
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	require.NoFileExists(t, filepath.Join(second, "app_storage.json"))
	require.NoDirExists(t, filepath.Join(second, "Session Storage"))
	reopened, err := NewClientSwitcher(base).accountProfile(a)
	require.NoError(t, err)
	require.Equal(t, first, reopened)
	require.FileExists(t, filepath.Join(reopened, "app_storage.json"))
	require.DirExists(t, filepath.Join(reopened, "Session Storage"))
	_, err = cs.accountProfile(`..\other`)
	require.Error(t, err)
}

func TestProfileLaunchArgs(t *testing.T) {
	dir := `C:\用户 数据\B`
	prev := []string{"--user-data-dir=old", "--user-data-dir", "old", "--disk-cache-dir=cache", "--profile-directory=Default", "--lang=zh-CN", "--disable-gpu", "--remote-debugging-port=9222", "project-A", "app://open"}
	require.Equal(t, []string{"--user-data-dir=" + dir, "--lang=zh-CN", "--disable-gpu", "--remote-debugging-port=9222"}, profileLaunchArgs(prev, dir))
	require.Equal(t, []string{"--user-data-dir=" + dir}, profileLaunchArgs(nil, dir))
	require.Equal(t, []string{"--lang=zh-CN", "--disable-gpu", "--remote-debugging-port=9222"}, profileLaunchArgs(prev, ""))
	require.Empty(t, profileLaunchArgs(nil, ""))
}

func TestIgnoreDesktopHelper(t *testing.T) {
	assert.False(t, IsAntigravityMainProcess(ProcessInfo{PID: 2, ExeFile: "helper.exe", ExePath: `C:\Antigravity\helper.exe`}, 1))
	procs := []ProcessInfo{
		{PID: 12, ExeFile: "Antigravity.exe"},
		{PID: 13, ExeFile: "Antigravity.exe", ParentPID: 12},
		{PID: 14, ExeFile: "Antigravity.exe"},
	}
	commands := map[uint32]string{12: "Antigravity.exe", 14: "Antigravity.exe --import helper.js"}
	lookup := func(pid uint32) string { return commands[pid] }
	main, err := selectDesktop(procs, 1, lookup)
	require.NoError(t, err)
	require.Equal(t, uint32(12), main.PID)
	main, err = selectDesktop(procs[1:], 1, func(uint32) string { return "Antigravity.exe --type=renderer" })
	require.NoError(t, err)
	require.Nil(t, main)
	commands[14] = "Antigravity.exe --user-data-dir=second"
	_, err = selectDesktop(procs, 1, lookup)
	require.ErrorContains(t, err, "多个")
}

func TestUnifiedDesktopVersion(t *testing.T) {
	for version, want := range map[string]bool{"": false, "2.9.0": false, "2.39.9": false, "2.40.0": true, "2.43.1": true, "3.0.0": true} {
		require.Equal(t, want, usesUnifiedSession(version), version)
	}
}

func TestActiveAccountRefreshDuringStartup(t *testing.T) {
	want := &cred.CredentialPayload{IDTokenEmail: "a@example.org", Token: cred.TokenInfo{RefreshToken: "old"}}
	got := &cred.CredentialPayload{IDTokenEmail: "A@example.org", Token: cred.TokenInfo{AccessToken: "access", RefreshToken: "rotated"}}
	require.True(t, matchesActiveAccount(want, got))
	got.IDTokenEmail = "other@example.org"
	require.False(t, matchesActiveAccount(want, got))
	require.False(t, matchesActiveAccount(want, nil))
}

func TestClearSessionCachesKeepsUnifiedMarker(t *testing.T) {
	root := t.TempDir()
	t.Setenv("USERPROFILE", root)
	t.Setenv("APPDATA", root)
	cache := filepath.Join(root, "Antigravity", "credential-user-scope")
	isolatedCache := filepath.Join(root, "separate", "needs-auth-cache.json")
	marker := filepath.Join(root, ".gemini", "antigravity-unified-session")
	for _, path := range []string{cache, isolatedCache, marker} {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
		require.NoError(t, os.WriteFile(path, nil, 0600))
	}
	var recovery switchRecovery
	require.NoError(t, recovery.clearSessionCaches(filepath.Dir(isolatedCache)))
	require.NoFileExists(t, cache)
	require.NoFileExists(t, isolatedCache)
	require.FileExists(t, marker)
	failure := errors.New("模拟后续步骤失败")
	recovery.finish(&failure)
	require.FileExists(t, cache)
	require.FileExists(t, isolatedCache)
}

func TestParseCommandLineArgs(t *testing.T) {
	// Standard quoted command line
	cmdLine := `"C:\Program Files\Antigravity\Antigravity.exe" --user-data-dir="C:\data" --flag1 --standalone --override_ide_name="test"`
	args := ParseCommandLineArgs(cmdLine)
	assert.Contains(t, args, `--user-data-dir=C:\data`)
	assert.Contains(t, args, "--flag1")
	// Internal engine flags should be filtered out
	for _, a := range args {
		assert.NotContains(t, a, "--standalone")
		assert.NotContains(t, a, "--override_ide_name")
	}

	// Empty
	assert.Nil(t, ParseCommandLineArgs(""))
}

func TestClientSwitcher_NilPayloadValidation(t *testing.T) {
	switcher := NewClientSwitcher(t.TempDir())
	require.NotNil(t, switcher)

	// Nil payload should fail with clear error
	_, err := switcher.SwitchAccount(nil, "", "")
	assert.Error(t, err)
}

func TestDetectClientPath_NonExistentOverride(t *testing.T) {
	_, err := DetectClientPath(`C:\DefinitelyNonExistentDirectory_12345\Antigravity.exe`)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "指定的客户端路径不存在")
}
