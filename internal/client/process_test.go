//go:build windows

package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"graviton/internal/cred"
	"graviton/internal/device"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
