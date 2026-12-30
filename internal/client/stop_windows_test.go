//go:build windows

package client

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestDesktopStopTargets(t *testing.T) {
	const app = `C:\Apps\Antigravity\Antigravity.exe`
	const server = `c:\apps\Antigravity\resources\bin\language_server_windows_x64.exe`
	root := ProcessInfo{PID: 10, ExePath: app}
	renderer := ProcessInfo{PID: 11, ParentPID: 10, ExePath: app}
	ls := ProcessInfo{PID: 12, ParentPID: 11, ExePath: server}
	procs := []ProcessInfo{
		ls, root, renderer,
		{PID: 13, ParentPID: 10, ExePath: `C:\Windows\System32\cmd.exe`},
		{PID: 14, ParentPID: 13, ExePath: app},
		{PID: 15, ParentPID: 10, ExePath: `D:\Other\Antigravity.exe`},
		{PID: 16, ParentPID: 10, ExePath: `D:\Other\resources\bin\language_server.exe`},
		{PID: 17, ParentPID: 10, ExePath: `C:\Apps\Antigravity\resources\bin\other.exe`},
		{PID: 18, ParentPID: 12, ExePath: app},
		{PID: 19, ParentPID: 1, ExePath: app},
		{PID: 20, ParentPID: 19, ExePath: server},
	}
	require.Equal(t, []ProcessInfo{root, renderer, ls}, desktopStopTargets(root, procs))
}

func TestStopDesktopProcessBackground(t *testing.T) {
	if os.Getenv("GRAVITON_TEST_TRAY_CHILD") == "1" {
		time.Sleep(15 * time.Second)
		return
	}
	// This isolated test executable has no window and cannot handle WM_CLOSE.
	exe, err := os.Executable()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "Antigravity.exe")
	binary, err := os.ReadFile(exe)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, binary, 0700))
	cmd := exec.Command(path, "-test.run=^TestStopDesktopProcessBackground$")
	cmd.Env = append(os.Environ(), "GRAVITON_TEST_TRAY_CHILD=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	require.NoError(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	proc := ProcessInfo{PID: uint32(cmd.Process.Pid), ExePath: filepath.Join(t.TempDir(), "Antigravity.exe")}
	require.ErrorContains(t, stopDesktopProcess(proc, time.Millisecond), "路径已变化")
	proc.ExePath = path
	require.NoError(t, stopDesktopProcess(proc, 50*time.Millisecond))
	require.Error(t, cmd.Wait())
	require.Equal(t, 1, cmd.ProcessState.ExitCode())
}
