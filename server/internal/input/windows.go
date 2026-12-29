//go:build windows

package input

import (
	"fmt"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	procSendInput      = user32.NewProc("SendInput")
	procMapVirtualKeyW = user32.NewProc("MapVirtualKeyW")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventFMove       = 0x0001
	mouseEventFLeftDown   = 0x0002
	mouseEventFLeftUp     = 0x0004
	mouseEventFRightDown  = 0x0008
	mouseEventFRightUp    = 0x0010
	mouseEventFMiddleDown = 0x0020
	mouseEventFMiddleUp   = 0x0040
	mouseEventFWheel      = 0x0800

	keyEventFExtendedKey = 0x0001
	keyEventFKeyUp       = 0x0002
	keyEventFUnicode     = 0x0004

	mapvkVkToVsc = 0

	// Win32 Virtual-Key Codes
	vkBack           = 0x08
	vkReturn         = 0x0D
	vkEscape         = 0x1B
	vkSpace          = 0x20
	vkLeft           = 0x25
	vkRight          = 0x27
	vkKeyF           = 0x46
	vkVolumeMute     = 0xAD
	vkVolumeDown     = 0xAE
	vkVolumeUp       = 0xAF
	vkMediaPlayPause = 0xB3
)

// mouseInput matches Win32 MOUSEINPUT (32 bytes on amd64, 24 bytes on 386).
type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// keybdInput matches Win32 KEYBDINPUT (24 bytes on amd64, 16 bytes on 386).
type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// winMouseInput matches Win32 INPUT union holding MOUSEINPUT (40 bytes on amd64).
type winMouseInput struct {
	inputType uint32
	mi        mouseInput
}

// winKeybdInput matches Win32 INPUT union holding KEYBDINPUT, padded to match MOUSEINPUT union size (40 bytes on amd64).
type winKeybdInput struct {
	inputType uint32
	ki        keybdInput
	_         [unsafe.Sizeof(mouseInput{}) - unsafe.Sizeof(keybdInput{})]byte
}

type WindowsDriver struct{}

func NewDriver() (Driver, error) {
	return &WindowsDriver{}, nil
}

func sendMouseInputs(inputs []winMouseInput) error {
	if len(inputs) == 0 {
		return nil
	}
	ret, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(winMouseInput{}),
	)
	if ret != uintptr(len(inputs)) {
		return fmt.Errorf("SendInput mouse sent %d/%d events: %w", ret, len(inputs), err)
	}
	return nil
}

func sendKeybdInputs(inputs []winKeybdInput) error {
	if len(inputs) == 0 {
		return nil
	}
	ret, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		unsafe.Sizeof(winKeybdInput{}),
	)
	if ret != uintptr(len(inputs)) {
		return fmt.Errorf("SendInput keyboard sent %d/%d events: %w", ret, len(inputs), err)
	}
	return nil
}

func (d *WindowsDriver) MoveMouseRelative(dx, dy int32) error {
	return sendMouseInputs([]winMouseInput{
		{
			inputType: inputMouse,
			mi: mouseInput{
				dx:      dx,
				dy:      dy,
				dwFlags: mouseEventFMove,
			},
		},
	})
}

func (d *WindowsDriver) MouseButton(btn MouseButton, state ClickState) error {
	var downFlag, upFlag uint32
	switch btn {
	case ButtonLeft:
		downFlag, upFlag = mouseEventFLeftDown, mouseEventFLeftUp
	case ButtonRight:
		downFlag, upFlag = mouseEventFRightDown, mouseEventFRightUp
	case ButtonMiddle:
		downFlag, upFlag = mouseEventFMiddleDown, mouseEventFMiddleUp
	default:
		return fmt.Errorf("unsupported mouse button: %q", btn)
	}

	makeEvt := func(flag uint32) winMouseInput {
		return winMouseInput{
			inputType: inputMouse,
			mi:        mouseInput{dwFlags: flag},
		}
	}

	switch state {
	case ClickDown:
		return sendMouseInputs([]winMouseInput{makeEvt(downFlag)})
	case ClickUp:
		return sendMouseInputs([]winMouseInput{makeEvt(upFlag)})
	case ClickTap:
		return sendMouseInputs([]winMouseInput{makeEvt(downFlag), makeEvt(upFlag)})
	case ClickDouble:
		return sendMouseInputs([]winMouseInput{
			makeEvt(downFlag), makeEvt(upFlag),
			makeEvt(downFlag), makeEvt(upFlag),
		})
	default:
		return fmt.Errorf("unsupported click state: %q", state)
	}
}

func (d *WindowsDriver) ScrollVertical(wheelDelta int32) error {
	return sendMouseInputs([]winMouseInput{
		{
			inputType: inputMouse,
			mi: mouseInput{
				mouseData: uint32(wheelDelta),
				dwFlags:   mouseEventFWheel,
			},
		},
	})
}

func makeVkKeyPair(vk uint16, extended bool) []winKeybdInput {
	scan, _, _ := procMapVirtualKeyW.Call(uintptr(vk), mapvkVkToVsc)
	var baseFlags uint32
	if extended {
		baseFlags |= keyEventFExtendedKey
	}
	return []winKeybdInput{
		{
			inputType: inputKeyboard,
			ki: keybdInput{
				wVk:     vk,
				wScan:   uint16(scan),
				dwFlags: baseFlags,
			},
		},
		{
			inputType: inputKeyboard,
			ki: keybdInput{
				wVk:     vk,
				wScan:   uint16(scan),
				dwFlags: baseFlags | keyEventFKeyUp,
			},
		},
	}
}

func (d *WindowsDriver) TapAction(action ActionKey) error {
	var vk uint16
	var extended bool

	switch action {
	case ActionPlayPause, ActionSpace:
		vk = vkSpace
	case ActionMediaPlayPause:
		vk, extended = vkMediaPlayPause, true
	case ActionSkipBackward:
		vk, extended = vkLeft, true
	case ActionSkipForward:
		vk, extended = vkRight, true
	case ActionVolumeUp:
		vk, extended = vkVolumeUp, true
	case ActionVolumeDown:
		vk, extended = vkVolumeDown, true
	case ActionMute:
		vk, extended = vkVolumeMute, true
	case ActionFullscreen:
		vk = vkKeyF
	case ActionBrightnessUp:
		return globalLaptopBrightness.Adjust(brightnessStep)
	case ActionBrightnessDown:
		return globalLaptopBrightness.Adjust(-brightnessStep)
	case ActionEscape:
		vk = vkEscape
	case ActionEnter:
		vk = vkReturn
	case ActionBackspace:
		vk = vkBack
	default:
		return fmt.Errorf("unsupported action key: %q", action)
	}

	return sendKeybdInputs(makeVkKeyPair(vk, extended))
}

func (d *WindowsDriver) SupportsBrightness() bool {
	return globalLaptopBrightness.Supported()
}

func (d *WindowsDriver) TypeUnicode(text string) error {
	var events []winKeybdInput
	runes := []rune(text)

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case '\r':
			if i+1 < len(runes) && runes[i+1] == '\n' {
				i++
			}
			events = append(events, makeVkKeyPair(vkReturn, false)...)
		case '\n':
			events = append(events, makeVkKeyPair(vkReturn, false)...)
		case '\b':
			events = append(events, makeVkKeyPair(vkBack, false)...)
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				events = append(events,
					winKeybdInput{
						inputType: inputKeyboard,
						ki: keybdInput{
							wScan:   u,
							dwFlags: keyEventFUnicode,
						},
					},
					winKeybdInput{
						inputType: inputKeyboard,
						ki: keybdInput{
							wScan:   u,
							dwFlags: keyEventFUnicode | keyEventFKeyUp,
						},
					},
				)
			}
		}
	}

	return sendKeybdInputs(events)
}
