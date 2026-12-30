//go:build windows

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modkernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procCreateToolhelp32Snapshot = modkernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = modkernel32.NewProc("Process32FirstW")
	procProcess32NextW           = modkernel32.NewProc("Process32NextW")
)

const (
	TH32CS_SNAPPROCESS = 0x00000002
)

type processEntry32W struct {
	dwSize              uint32
	cntUsage            uint32
	th32ProcessID       uint32
	th32DefaultHeapID   uintptr
	th32ModuleID        uint32
	cntThreads          uint32
	th32ParentProcessID uint32
	pcPriClassBase      int32
	dwFlags             uint32
	szExeFile           [windows.MAX_PATH]uint16
}

type ProcessInfo struct {
	PID       uint32
	ParentPID uint32
	ExeFile   string
	ExePath   string
	args      []string
}

// SnapshotProcesses returns all current running processes.
func SnapshotProcesses() ([]ProcessInfo, error) {
	hSnapshot, _, err := procCreateToolhelp32Snapshot.Call(uintptr(TH32CS_SNAPPROCESS), 0)
	if hSnapshot == uintptr(windows.InvalidHandle) {
		return nil, fmt.Errorf("CreateToolhelp32Snapshot failed: %w", err)
	}
	defer windows.CloseHandle(windows.Handle(hSnapshot))

	var entry processEntry32W
	entry.dwSize = uint32(unsafe.Sizeof(entry))

	r1, _, _ := procProcess32FirstW.Call(hSnapshot, uintptr(unsafe.Pointer(&entry)))
	if r1 == 0 {
		return nil, errors.New("Process32FirstW failed")
	}

	var list []ProcessInfo
	for {
		name := windows.UTF16ToString(entry.szExeFile[:])
		pInfo := ProcessInfo{
			PID:       entry.th32ProcessID,
			ParentPID: entry.th32ParentProcessID,
			ExeFile:   name,
		}

		// Try resolving full path
		hProc, errOpen := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.th32ProcessID)
		if errOpen == nil {
			var buf [windows.MAX_PATH]uint16
			size := uint32(len(buf))
			if errQuery := windows.QueryFullProcessImageName(hProc, 0, &buf[0], &size); errQuery == nil {
				pInfo.ExePath = windows.UTF16ToString(buf[:size])
			}
			windows.CloseHandle(hProc)
		}

		list = append(list, pInfo)

		rNext, _, nextErr := procProcess32NextW.Call(hSnapshot, uintptr(unsafe.Pointer(&entry)))
		if rNext == 0 {
			if !errors.Is(nextErr, windows.ERROR_NO_MORE_FILES) {
				return nil, fmt.Errorf("Process32NextW: %w", nextErr)
			}
			break
		}
	}

	return list, nil
}

// IsAntigravityMainProcess checks if the process matches Antigravity main application.
func IsAntigravityMainProcess(p ProcessInfo, myPID uint32) bool {
	if p.PID == myPID {
		return false
	}
	name := strings.ToLower(p.ExeFile)
	path := strings.ToLower(p.ExePath)

	// Exclude self and manager tools
	if strings.Contains(name, "graviton") || strings.Contains(path, "graviton") ||
		strings.Contains(name, "codetool") || strings.Contains(path, "codetool") {
		return false
	}
	if strings.Contains(name, "antigravity-tools") || strings.Contains(path, "antigravity-tools") {
		return false
	}
	if strings.Contains(name, "antigravity_tools") || strings.Contains(path, "antigravity_tools") {
		return false
	}
	if strings.Contains(name, "language_server") || strings.Contains(path, "language_server") {
		return false
	}

	// Must match Antigravity
	return name == "antigravity.exe" || name == "antigravity"
}

// FindRunningAntigravityMain searches for the active main Antigravity process (the root of the process tree).
func FindRunningAntigravityMain() (*ProcessInfo, error) {
	myPID := uint32(os.Getpid())
	procs, err := SnapshotProcesses()
	if err != nil {
		return nil, err
	}
	var session uint32
	if err := windows.ProcessIdToSessionId(myPID, &session); err != nil {
		return nil, err
	}
	for i, p := range procs {
		if IsAntigravityMainProcess(p, myPID) {
			var other uint32
			if err := windows.ProcessIdToSessionId(p.PID, &other); err != nil || session != other {
				procs[i].ExeFile = ""
			}
		}
	}

	return selectDesktop(procs, myPID, GetProcessCommandLine)
}

func selectDesktop(procs []ProcessInfo, myPID uint32, commandLine func(uint32) string) (*ProcessInfo, error) {
	candidates := make(map[uint32]bool)
	for _, p := range procs {
		if IsAntigravityMainProcess(p, myPID) {
			candidates[p.PID] = true
		}
	}
	var main *ProcessInfo
	for _, p := range procs {
		if !candidates[p.PID] || candidates[p.ParentPID] {
			continue
		}
		// Node helpers can outlive their parent and use the desktop executable.
		raw := commandLine(p.PID)
		if raw == "" {
			return nil, fmt.Errorf("无法确认 Antigravity 进程 %d 的启动参数", p.PID)
		}
		p.args = ParseCommandLineArgs(raw)
		if isDesktopHelper(p.args) {
			continue
		}
		if main != nil {
			return nil, errors.New("检测到多个 Antigravity 实例，请先退出多余的客户端")
		}
		main = &p
	}
	return main, nil
}

func isDesktopHelper(args []string) bool {
	for _, arg := range args {
		flag, _, _ := strings.Cut(arg, "=")
		switch strings.ToLower(flag) {
		case "--type", "--import", "--ms-enable-electron-run-as-node":
			return true
		}
	}
	return false
}

// GetProcessCommandLine retrieves the raw command line of a process by PID using WMI.
func GetProcessCommandLine(pid uint32) string {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		fmt.Sprintf("[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); (Get-CimInstance Win32_Process -Filter 'ProcessId = %d').CommandLine", pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ParseCommandLineArgs parses command line arguments using Win32 CommandLineToArgvW and sanitizes internal args.
func ParseCommandLineArgs(cmdLine string) []string {
	if cmdLine == "" {
		return nil
	}
	cmdLinePtr, err := windows.UTF16PtrFromString(cmdLine)
	if err != nil {
		return nil
	}
	var numArgs int32
	argv, err := windows.CommandLineToArgv(cmdLinePtr, &numArgs)
	if err != nil {
		return nil
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(argv)))
	if numArgs <= 1 {
		return nil
	}

	var args []string
	for i := 1; i < int(numArgs) && i < len(argv); i++ {
		arg := windows.UTF16ToString(argv[i][:])
		lower := strings.ToLower(arg)
		// Filter out internal engine and language server flags (matching upstream)
		if strings.HasPrefix(lower, "--standalone") ||
			strings.HasPrefix(lower, "--override_ide_name") ||
			strings.HasPrefix(lower, "--subclient_type") ||
			strings.Contains(lower, "language_server") {
			continue
		}
		args = append(args, arg)
	}
	return args
}

// ClosePIDGraceful attempts a graceful close of a process using taskkill without /F.
func ClosePIDGraceful(pid uint32) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(int(pid)))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

// Electron keeps settings in the active user-data directory, which can differ
// from the target profile. The desktop client stores booleans as strings.
func activeProfileDir(args []string) string {
	for i, arg := range args {
		if path, ok := strings.CutPrefix(arg, "--user-data-dir="); ok && path != "" {
			return path
		}
		if arg == "--user-data-dir" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return filepath.Join(os.Getenv("APPDATA"), "Antigravity")
}

func profileFlag(dir, key string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "app_storage.json"))
	var settings map[string]json.RawMessage
	if err != nil || json.Unmarshal(data, &settings) != nil {
		return false
	}
	return string(settings[key]) == `"true"` || string(settings[key]) == "true"
}

func startupTimeout(profile string) time.Duration {
	// Check before launch: the client marks the wizard shown as soon as it opens.
	if !profileFlag(profile, "ide-install-wizard-shown") {
		return 5 * time.Minute
	}
	return 20 * time.Second
}

// Wait for the new desktop and its own language server to agree on a stable
// account. A one-off keyring read immediately after launch only sees our write.
func waitForDesktop(pid uint32, timeout time.Duration, accountReady func() bool) error {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return fmt.Errorf("无法确认新客户端是否仍在运行: %w", err)
	}
	defer windows.CloseHandle(h)
	var stableSince time.Time
	var lastServer uint32
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status, err := windows.WaitForSingleObject(h, 500)
		if err != nil {
			return fmt.Errorf("检查 Antigravity 启动状态失败: %w", err)
		}
		if status != uint32(windows.WAIT_TIMEOUT) {
			return errors.New("Antigravity 启动后已退出，请检查是否正在自动更新或有其他客户端在运行")
		}
		procs, err := SnapshotProcesses()
		if err != nil {
			return err
		}
		var server uint32
		for _, p := range procs {
			if p.PID != pid {
				continue
			}
			for _, child := range desktopStopTargets(p, procs) {
				if isDesktopLanguageServer(p.ExePath, child.ExePath) {
					server = child.PID
					break
				}
			}
			break
		}
		if server == 0 || server != lastServer {
			lastServer = server
			stableSince = time.Time{}
		}
		if server == 0 {
			continue
		}
		if !accountReady() {
			stableSince = time.Time{}
			continue
		}
		if stableSince.IsZero() {
			stableSince = time.Now()
		} else if time.Since(stableSince) >= 3*time.Second {
			if status, err := windows.WaitForSingleObject(h, 0); err == nil && status == uint32(windows.WAIT_TIMEOUT) {
				return nil
			}
		}
	}
	if lastServer == 0 {
		return errors.New("尚未检测到语言服务，请完成或跳过安装向导，客户端已保留")
	}
	return errors.New("未确认目标账号登录状态，客户端已保留，请在 Antigravity 中核对账号")
}

func usesUnifiedSession(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return false
	}
	major, errMajor := strconv.Atoi(parts[0])
	minor, errMinor := strconv.Atoi(parts[1])
	return errMajor == nil && errMinor == nil && (major > 2 || major == 2 && minor >= 40)
}

// DetectClientPath finds Antigravity executable path from running process or candidate paths.
func DetectClientPath(overridePath string) (string, error) {
	if overridePath != "" {
		if _, err := os.Stat(overridePath); err == nil {
			return overridePath, nil
		}
		return "", fmt.Errorf("指定的客户端路径不存在: %s", overridePath)
	}

	// Try running process
	if mainProc, err := FindRunningAntigravityMain(); err != nil {
		return "", fmt.Errorf("检测客户端进程失败: %w", err)
	} else if mainProc != nil && mainProc.ExePath != "" {
		return mainProc.ExePath, nil
	}

	return installedClientPath()
}

func installedClientPath() (string, error) {
	localAppData := os.Getenv("LOCALAPPDATA")
	progFiles := os.Getenv("ProgramFiles")
	progFilesX86 := os.Getenv("ProgramFiles(x86)")

	candidates := []string{
		filepath.Join(localAppData, "Programs", "Antigravity", "Antigravity.exe"),
		filepath.Join(localAppData, "Antigravity", "Antigravity.exe"),
		filepath.Join(progFiles, "Antigravity", "Antigravity.exe"),
		filepath.Join(progFilesX86, "Antigravity", "Antigravity.exe"),
	}

	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", errors.New("未找到 Antigravity 客户端可执行文件，请在设置中指定路径")
}

// The adjacent version file can report Electron (44.x) instead of Antigravity (2.x).
func DetectClientVersion(clientPath string) string {
	if clientPath == "" {
		return ""
	}
	if size, err := windows.GetFileVersionInfoSize(clientPath, nil); err == nil && size > 0 {
		buf := make([]byte, size)
		ptr := unsafe.Pointer(&buf[0])
		var info *windows.VS_FIXEDFILEINFO
		var n uint32
		if windows.GetFileVersionInfo(clientPath, 0, size, ptr) == nil &&
			windows.VerQueryValue(ptr, `\`, unsafe.Pointer(&info), &n) == nil && info.ProductVersionMS != 0 {
			return fmt.Sprintf("%d.%d.%d", info.ProductVersionMS>>16, info.ProductVersionMS&0xffff, info.ProductVersionLS>>16)
		}
	}
	dir := filepath.Dir(clientPath)
	versionFile := filepath.Join(dir, "version")
	if data, err := os.ReadFile(versionFile); err == nil {
		v := strings.TrimSpace(string(data))
		if v != "" {
			return v
		}
	}
	return ""
}

// IsModernVersion returns true if version is >= 2.0.0, or if version is empty (defaults to modern).
func IsModernVersion(ver string) bool {
	if ver == "" {
		return true // Default modern
	}
	parts := strings.Split(ver, ".")
	if len(parts) > 0 {
		major, err := strconv.Atoi(parts[0])
		if err == nil {
			return major >= 2
		}
	}
	return true
}

// LaunchClient starts the Antigravity application.
func LaunchClient(clientPath string, args ...string) (*os.Process, error) {
	if clientPath == "" {
		return nil, errors.New("client executable path is empty")
	}
	cmd := exec.Command(clientPath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: false}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}
