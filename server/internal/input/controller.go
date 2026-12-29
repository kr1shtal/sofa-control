package input

import (
	"sync"
	"time"
)

type MouseButton string

const (
	ButtonLeft   MouseButton = "left"
	ButtonRight  MouseButton = "right"
	ButtonMiddle MouseButton = "middle"
)

type ClickState string

const (
	ClickTap    ClickState = "tap"
	ClickDouble ClickState = "double"
	ClickDown   ClickState = "down"
	ClickUp     ClickState = "up"
)

type ActionKey string

const (
	ActionPlayPause      ActionKey = "play_pause"
	ActionMediaPlayPause ActionKey = "media_play_pause"
	ActionSkipForward    ActionKey = "skip_fwd"
	ActionSkipBackward   ActionKey = "skip_back"
	ActionVolumeUp       ActionKey = "vol_up"
	ActionVolumeDown     ActionKey = "vol_down"
	ActionMute           ActionKey = "mute"
	ActionFullscreen     ActionKey = "fullscreen"
	ActionBrightnessUp   ActionKey = "brightness_up"
	ActionBrightnessDown ActionKey = "brightness_down"
	ActionEscape         ActionKey = "esc"
	ActionEnter          ActionKey = "enter"
	ActionBackspace      ActionKey = "backspace"
	ActionSpace          ActionKey = "space"
)

// Driver abstracts OS-specific mouse and keyboard synthesis (Windows now, macOS/Linux later).
type Driver interface {
	MoveMouseRelative(dx, dy int32) error
	MouseButton(btn MouseButton, state ClickState) error
	ScrollVertical(wheelDelta int32) error
	TapAction(action ActionKey) error
	TypeUnicode(text string) error
	SupportsBrightness() bool
}

// Controller wraps an OS Driver with thread-safe pointer acceleration and sub-pixel accumulation.
type Controller struct {
	mu      sync.Mutex
	driver  Driver
	physics *PointerPhysics
}

func NewController(driver Driver, cfg PhysicsConfig) *Controller {
	return &Controller{
		driver:  driver,
		physics: NewPointerPhysics(cfg),
	}
}

func (c *Controller) MoveTouchpad(dx, dy float64) error {
	c.mu.Lock()
	moveX, moveY := c.physics.ComputeMove(dx, dy, time.Now())
	c.mu.Unlock()

	if moveX == 0 && moveY == 0 {
		return nil
	}
	return c.driver.MoveMouseRelative(moveX, moveY)
}

func (c *Controller) ScrollTouchpad(dy float64) error {
	c.mu.Lock()
	wheelDelta := c.physics.ComputeScroll(dy, time.Now())
	c.mu.Unlock()

	if wheelDelta == 0 {
		return nil
	}
	return c.driver.ScrollVertical(wheelDelta)
}

func (c *Controller) Click(btn MouseButton, state ClickState) error {
	if btn == "" {
		btn = ButtonLeft
	}
	if state == "" {
		state = ClickTap
	}
	return c.driver.MouseButton(btn, state)
}

func (c *Controller) TriggerAction(action ActionKey) error {
	return c.driver.TapAction(action)
}

func (c *Controller) SendText(text string) error {
	if text == "" {
		return nil
	}
	return c.driver.TypeUnicode(text)
}

func (c *Controller) SupportsBrightness() bool {
	return c.driver.SupportsBrightness()
}
