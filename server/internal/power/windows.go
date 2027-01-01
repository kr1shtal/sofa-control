//go:build windows

package power

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	powrprof            = syscall.NewLazyDLL("powrprof.dll")
	procSetSuspendState = powrprof.NewProc("SetSuspendState")

	user32                       = syscall.NewLazyDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procPostMessageW             = user32.NewProc("PostMessageW")

	kernel32                      = syscall.NewLazyDLL("kernel32.dll")
	procQueryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	wmClose                        = 0x0010
	processQueryLimitedInformation = 0x1000
)

var knownBrowserExes = map[string]bool{
	"chrome.exe":    true,
	"msedge.exe":    true,
	"firefox.exe":   true,
	"brave.exe":     true,
	"opera.exe":     true,
	"vivaldi.exe":   true,
	"arc.exe":       true,
	"browser.exe":   true, // Yandex Browser
	"waterfox.exe":  true,
	"librewolf.exe": true,
	"zen.exe":       true,
}

type browserWindow struct {
	hwnd    uintptr
	exeName string
}

var enumBrowserWindowsCB = syscall.NewCallback(func(hwnd, lParam uintptr) uintptr {
	if lParam == 0 {
		return 1
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	// Ignore untitled helper/tooltip windows so only real top-level browser windows count
	titleLen, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if titleLen == 0 {
		return 1
	}

	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 1
	}

	exeName := getProcessBaseName(pid)
	if knownBrowserExes[strings.ToLower(exeName)] {
		list := (*[]browserWindow)(unsafe.Pointer(lParam))
		*list = append(*list, browserWindow{hwnd: hwnd, exeName: exeName})
	}
	return 1
})

func getProcessBaseName(pid uint32) string {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil || h == 0 {
		return ""
	}
	defer syscall.CloseHandle(h)

	buf := make([]uint16, 512)
	size := uint32(len(buf))
	ret, _, _ := procQueryFullProcessImageName.Call(
		uintptr(h),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ret == 0 || size == 0 {
		return ""
	}
	fullPath := syscall.UTF16ToString(buf[:size])
	return filepath.Base(fullPath)
}

func findVisibleBrowserWindows() []browserWindow {
	var wins []browserWindow
	_, _, _ = procEnumWindows.Call(enumBrowserWindowsCB, uintptr(unsafe.Pointer(&wins)))
	return wins
}

func uniqueBrowserNames(wins []browserWindow) []string {
	seen := make(map[string]bool)
	var out []string
	for _, w := range wins {
		lower := strings.ToLower(w.exeName)
		if !seen[lower] {
			seen[lower] = true
			out = append(out, lower)
		}
	}
	sort.Strings(out)
	return out
}

type WindowsExecutor struct{}

func NewExecutor() Executor {
	return &WindowsExecutor{}
}

// EnterSleep suspends the PC to RAM (true Sleep, not Hibernate) via powrprof.dll SetSuspendState(0, 0, 0).
func (e *WindowsExecutor) EnterSleep() error {
	ret, _, err := procSetSuspendState.Call(0, 0, 0)
	if ret == 0 {
		return fmt.Errorf("SetSuspendState failed: %w", err)
	}
	return nil
}

// TryGracefulBrowserClose sends WM_CLOSE to all visible browser windows and waits up to timeout.
// Returns any browser names still displaying a visible window (e.g., blocked by a "Leave site?" popup).
func (e *WindowsExecutor) TryGracefulBrowserClose(timeout time.Duration) ([]string, error) {
	initial := findVisibleBrowserWindows()
	if len(initial) == 0 {
		return nil, nil
	}

	for _, w := range initial {
		_, _, _ = procPostMessageW.Call(w.hwnd, wmClose, 0, 0)
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(350 * time.Millisecond)
		remaining := findVisibleBrowserWindows()
		if len(remaining) == 0 {
			return nil, nil
		}
	}

	remaining := findVisibleBrowserWindows()
	return uniqueBrowserNames(remaining), nil
}

// ShutdownNormal initiates a clean non-forced Windows power-off (shutdown.exe /s /t 0).
func (e *WindowsExecutor) ShutdownNormal() error {
	return exec.Command("shutdown.exe", "/s", "/t", "0").Run()
}
