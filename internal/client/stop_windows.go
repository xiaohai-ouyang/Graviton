//go:build windows

package client

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

func isDesktopLanguageServer(clientPath, imagePath string) bool {
	bin := filepath.Join(filepath.Dir(clientPath), "resources", "bin")
	name := strings.ToLower(filepath.Base(imagePath))
	return strings.EqualFold(filepath.Dir(imagePath), bin) &&
		strings.HasPrefix(name, "language_server") && strings.HasSuffix(name, ".exe")
}

// Follow Electron processes only. A terminal or a language server may itself
// have started user tools, which must not be treated as desktop subprocesses.
func desktopStopTargets(root ProcessInfo, procs []ProcessInfo) []ProcessInfo {
	targets := []ProcessInfo{root}
	seen := map[uint32]bool{root.PID: true}
	for i := 0; i < len(targets); i++ {
		if !strings.EqualFold(targets[i].ExePath, root.ExePath) {
			continue
		}
		for _, child := range procs {
			if seen[child.PID] || child.ParentPID != targets[i].PID {
				continue
			}
			if strings.EqualFold(child.ExePath, root.ExePath) || isDesktopLanguageServer(root.ExePath, child.ExePath) {
				targets = append(targets, child)
				seen[child.PID] = true
			}
		}
	}
	return targets
}

// Pin the original processes before requesting exit. Never target processes
// found by a later rescan, which might belong to a newly opened desktop.
func stopDesktopProcess(proc ProcessInfo, grace time.Duration) error {
	if proc.PID == 0 || !filepath.IsAbs(proc.ExePath) || !strings.EqualFold(filepath.Base(proc.ExePath), "Antigravity.exe") {
		return errors.New("无法确认 Antigravity 主进程，已停止切换")
	}
	procs, err := SnapshotProcesses()
	if err != nil {
		return fmt.Errorf("获取客户端进程列表失败: %w", err)
	}
	type target struct {
		pid uint32
		h   windows.Handle
	}
	var pinned []target
	for _, p := range desktopStopTargets(proc, procs) {
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, p.PID)
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			if p.PID == proc.PID {
				return nil
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("无法打开客户端进程 %d: %w", p.PID, err)
		}
		defer windows.CloseHandle(h)
		var path [windows.MAX_PATH]uint16
		n := uint32(len(path))
		if err := windows.QueryFullProcessImageName(h, 0, &path[0], &n); err != nil {
			return fmt.Errorf("无法确认客户端进程 %d 路径: %w", p.PID, err)
		}
		if !strings.EqualFold(windows.UTF16ToString(path[:n]), p.ExePath) {
			return fmt.Errorf("进程 %d 路径已变化，已停止切换", p.PID)
		}
		pinned = append(pinned, target{p.PID, h})
	}

	// A tray-resident client may reject WM_CLOSE or stay alive after accepting it.
	// Only a signalled process handle proves the process has really exited.
	_ = ClosePIDGraceful(proc.PID)
	deadline := time.Now().Add(grace)
	for _, p := range pinned {
		remaining := max(0, time.Until(deadline).Milliseconds())
		status, err := windows.WaitForSingleObject(p.h, uint32(remaining))
		if err != nil {
			return fmt.Errorf("等待客户端进程 %d 退出失败: %w", p.pid, err)
		}
		if status == windows.WAIT_OBJECT_0 {
			continue
		}
		killErr := windows.TerminateProcess(p.h, 1)
		status, err = windows.WaitForSingleObject(p.h, 3000)
		if err != nil {
			return fmt.Errorf("确认客户端进程 %d 退出失败: %w", p.pid, err)
		}
		if status != windows.WAIT_OBJECT_0 {
			return errors.Join(fmt.Errorf("客户端进程 %d 未退出，已停止切换", p.pid), killErr)
		}
	}
	return nil
}
