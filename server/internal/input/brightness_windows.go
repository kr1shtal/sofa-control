//go:build windows

package input

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	// Win32 WDDM integrated laptop panel device & IOCTLs (<ntddvdeo.h>)
	lcdDevicePath                    = `\\.\LCD`
	ioctlVideoQueryDisplayBrightness = 0x00230498
	ioctlVideoSetDisplayBrightness   = 0x0023049C
	displayPolicyBoth                = 0x03
	brightnessStep                   = 10
)

// displayBrightness matches Win32 DISPLAY_BRIGHTNESS (3 bytes).
type displayBrightness struct {
	ucDisplayPolicy byte
	ucACBrightness  byte
	ucDCBrightness  byte
}

type laptopBrightness struct {
	once        sync.Once
	hasLCD      bool
	hasWMI      bool
	mu          sync.Mutex
	cachedLevel int
}

var globalLaptopBrightness = &laptopBrightness{cachedLevel: -1}

func openLCDHandle() (syscall.Handle, error) {
	pathPtr, err := syscall.UTF16PtrFromString(lcdDevicePath)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	return syscall.CreateFile(
		pathPtr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		0,
		0,
	)
}

func (l *laptopBrightness) detect() {
	l.once.Do(func() {
		// 1. Fast native check for integrated laptop panel (\\.\LCD)
		if h, err := openLCDHandle(); err == nil && h != syscall.InvalidHandle {
			var db displayBrightness
			var bytesRet uint32
			err := syscall.DeviceIoControl(
				h,
				ioctlVideoQueryDisplayBrightness,
				nil,
				0,
				(*byte)(unsafe.Pointer(&db)),
				uint32(unsafe.Sizeof(db)),
				&bytesRet,
				nil,
			)
			_ = syscall.CloseHandle(h)
			if err == nil {
				l.hasLCD = true
				return
			}
		}

		// 2. Fallback check for WMI integrated laptop backlight
		cmd := exec.Command(
			"powershell.exe",
			"-NoProfile",
			"-NonInteractive",
			"-Command",
			"(Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightness -ErrorAction Stop | Select-Object -First 1).CurrentBrightness",
		)
		if out, err := cmd.Output(); err == nil {
			if val, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil {
				l.hasWMI = true
				l.cachedLevel = val
			}
		}
	})
}

func (l *laptopBrightness) Supported() bool {
	l.detect()
	return l.hasLCD || l.hasWMI
}

func (l *laptopBrightness) Adjust(delta int) error {
	l.detect()
	if !l.hasLCD && !l.hasWMI {
		return nil // Desktop PC without integrated laptop display: safely ignore
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.hasLCD {
		h, err := openLCDHandle()
		if err == nil && h != syscall.InvalidHandle {
			defer syscall.CloseHandle(h)

			var db displayBrightness
			var bytesRet uint32
			if err := syscall.DeviceIoControl(
				h,
				ioctlVideoQueryDisplayBrightness,
				nil,
				0,
				(*byte)(unsafe.Pointer(&db)),
				uint32(unsafe.Sizeof(db)),
				&bytesRet,
				nil,
			); err == nil {
				cur := int(db.ucDCBrightness)
				if db.ucACBrightness > db.ucDCBrightness {
					cur = int(db.ucACBrightness)
				}
				next := clampPercent(cur + delta)
				setReq := displayBrightness{
					ucDisplayPolicy: displayPolicyBoth,
					ucACBrightness:  byte(next),
					ucDCBrightness:  byte(next),
				}
				err = syscall.DeviceIoControl(
					h,
					ioctlVideoSetDisplayBrightness,
					(*byte)(unsafe.Pointer(&setReq)),
					uint32(unsafe.Sizeof(setReq)),
					nil,
					0,
					&bytesRet,
					nil,
				)
				if err == nil {
					l.cachedLevel = next
					return nil
				}
			}
		}
	}

	if l.hasWMI {
		script := fmt.Sprintf(
			`$b = Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightness -ErrorAction Stop | Select-Object -First 1; `+
				`$next = [math]::Max(0, [math]::Min(100, [int]$b.CurrentBrightness + (%d))); `+
				`Invoke-CimMethod -InputObject (Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightnessMethods | Select-Object -First 1) -MethodName WmiSetBrightness -Arguments @{Timeout=1; Brightness=[byte]$next} | Out-Null`,
			delta,
		)
		return exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script).Run()
	}

	return nil
}

func clampPercent(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
