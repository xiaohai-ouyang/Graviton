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
	"graviton/internal/device"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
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

func TestWaitForClientExit(t *testing.T) {
	// A manual-reset event models the process handle without closing a real client.
	h, err := windows.CreateEvent(nil, 1, 0, nil)
	require.NoError(t, err)
	defer windows.CloseHandle(h)
	require.ErrorContains(t, waitForClientExit(h, 0, nil), "仍在运行")
	require.ErrorContains(t, waitForClientExit(h, 0, func() bool { return false }), "已取消")
	require.NoError(t, waitForClientExit(h, time.Millisecond, func() bool {
		require.NoError(t, windows.SetEvent(h))
		return true
	}))
	require.NoError(t, waitForClientExit(h, 0, func() bool {
		t.Fatal("进程已退出时不应弹窗")
		return false
	}))
}

func TestWaitForLanguageServerStopsOnExit(t *testing.T) {
	// Use an empty test subprocess so no desktop or real account is involved.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	require.NoError(t, cmd.Start())
	start := time.Now()
	ready := WaitForLanguageServer(uint32(cmd.Process.Pid), 10*time.Second)
	require.NoError(t, cmd.Wait())
	require.False(t, ready)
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
}

func TestIgnoreDesktopHelper(t *testing.T) {
	assert.False(t, IsAntigravityMainProcess(ProcessInfo{PID: 2, ExeFile: "helper.exe", ExePath: `C:\Antigravity\helper.exe`}, 1))
}

func TestClearSessionCachesKeepsUnifiedMarker(t *testing.T) {
	root := t.TempDir()
	t.Setenv("USERPROFILE", root)
	t.Setenv("APPDATA", root)
	cache := filepath.Join(root, "Antigravity", "credential-user-scope")
	marker := filepath.Join(root, ".gemini", "antigravity-unified-session")
	for _, path := range []string{cache, marker} {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
		require.NoError(t, os.WriteFile(path, nil, 0600))
	}
	var recovery switchRecovery
	require.NoError(t, recovery.clearSessionCaches(filepath.Dir(cache)))
	require.NoFileExists(t, cache)
	require.FileExists(t, marker)
	failure := errors.New("模拟后续步骤失败")
	recovery.finish(&failure)
	require.FileExists(t, cache)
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
	_, err := switcher.SwitchAccount(nil, "", "", device.Profile{})
	assert.Error(t, err)
}

func TestClientSwitcher_RejectsIncompleteDeviceProfile(t *testing.T) {
	switcher := NewClientSwitcher(t.TempDir())
	_, err := switcher.SwitchAccount(&cred.CredentialPayload{
		Token: cred.TokenInfo{AccessToken: "a", RefreshToken: "r"},
	}, "", "36283d32-f9eb-4075-b279-25056cb83822", device.Profile{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "设备指纹不完整")
}

func TestDetectClientPath_NonExistentOverride(t *testing.T) {
	_, err := DetectClientPath(`C:\DefinitelyNonExistentDirectory_12345\Antigravity.exe`)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "指定的客户端路径不存在")
}
