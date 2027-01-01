package ws

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"sofa-control/server/internal/auth"
	"sofa-control/server/internal/input"
	"sofa-control/server/internal/power"
)

type noopPowerExec struct{}

func (noopPowerExec) EnterSleep() error                                         { return nil }
func (noopPowerExec) TryGracefulBrowserClose(time.Duration) ([]string, error)   { return nil, nil }
func (noopPowerExec) ShutdownNormal() error                                     { return nil }


type mockDriver struct {
	mu      sync.Mutex
	moves   [][2]int32
	clicks  []string
	scrolls []int32
	actions []input.ActionKey
	texts   []string
	notify  chan struct{}
}

func newMockDriver() *mockDriver {
	return &mockDriver{notify: make(chan struct{}, 32)}
}

func (m *mockDriver) signal() {
	select {
	case m.notify <- struct{}{}:
	default:
	}
}

func (m *mockDriver) MoveMouseRelative(dx, dy int32) error {
	m.mu.Lock()
	m.moves = append(m.moves, [2]int32{dx, dy})
	m.mu.Unlock()
	m.signal()
	return nil
}

func (m *mockDriver) MouseButton(btn input.MouseButton, state input.ClickState) error {
	m.mu.Lock()
	m.clicks = append(m.clicks, string(btn)+":"+string(state))
	m.mu.Unlock()
	m.signal()
	return nil
}

func (m *mockDriver) ScrollVertical(wheelDelta int32) error {
	m.mu.Lock()
	m.scrolls = append(m.scrolls, wheelDelta)
	m.mu.Unlock()
	m.signal()
	return nil
}

func (m *mockDriver) TapAction(action input.ActionKey) error {
	m.mu.Lock()
	m.actions = append(m.actions, action)
	m.mu.Unlock()
	m.signal()
	return nil
}

func (m *mockDriver) TypeUnicode(text string) error {
	m.mu.Lock()
	m.texts = append(m.texts, text)
	m.mu.Unlock()
	m.signal()
	return nil
}

func (m *mockDriver) SupportsBrightness() bool {
	return false
}

func TestPairingAndWebSocketControlFlow(t *testing.T) {
	stateFile := filepath.Join(t.TempDir(), "state.json")
	store, err := auth.NewStore(stateFile, true)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	var _ power.Executor = noopPowerExec{}
	drv := newMockDriver()
	ctrl := input.NewController(drv, input.DefaultPhysicsConfig())
	srv := NewServer("192.168.1.50", 9876, "Test-PC", store, ctrl, noopPowerExec{})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Invalid PIN rejected
	badBody, _ := json.Marshal(map[string]string{"pin": "000000", "deviceName": "Android 11"})
	if store.PIN() == "000000" {
		badBody, _ = json.Marshal(map[string]string{"pin": "999999", "deviceName": "Android 11"})
	}
	res, err := http.Post(ts.URL+"/api/pair", "application/json", bytes.NewReader(badBody))
	if err != nil {
		t.Fatalf("POST /api/pair: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong PIN, got %d", res.StatusCode)
	}

	// 2. Valid PIN issues persistent token
	goodBody, _ := json.Marshal(map[string]string{"pin": store.PIN(), "deviceName": "Android 11"})
	res, err = http.Post(ts.URL+"/api/pair", "application/json", bytes.NewReader(goodBody))
	if err != nil {
		t.Fatalf("POST /api/pair valid: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on valid PIN, got %d", res.StatusCode)
	}
	var pairResp struct {
		Token string `json:"token"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(res.Body).Decode(&pairResp); err != nil {
		t.Fatalf("decode pair response: %v", err)
	}
	if len(pairResp.Token) != 64 || pairResp.Name != "Test-PC" {
		t.Fatalf("unexpected pair response: %+v", pairResp)
	}

	// 3. Connect WebSocket & stream move, click, scroll, media action, and text
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws?token=" + pairResp.Token
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Dial ws: %v", err)
	}
	defer conn.Close()

	commands := []Envelope{
		{Type: "m", DX: 12.0, DY: -6.0},
		{Type: "c", Button: "left", State: "tap"},
		{Type: "s", DY: -25.0},
		{Type: "k", Action: "play_pause"},
		{Type: "txt", Value: "Interstellar"},
	}

	for _, cmd := range commands {
		if err := conn.WriteJSON(cmd); err != nil {
			t.Fatalf("WriteJSON(%+v): %v", cmd, err)
		}
		select {
		case <-drv.notify:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for command %+v", cmd)
		}
	}

	drv.mu.Lock()
	defer drv.mu.Unlock()
	if len(drv.moves) != 1 || drv.moves[0][0] <= 0 || drv.moves[0][1] >= 0 {
		t.Fatalf("unexpected moves: %+v", drv.moves)
	}
	if len(drv.clicks) != 1 || drv.clicks[0] != "left:tap" {
		t.Fatalf("unexpected clicks: %+v", drv.clicks)
	}
	if len(drv.scrolls) != 1 || drv.scrolls[0] >= 0 {
		t.Fatalf("unexpected scrolls: %+v", drv.scrolls)
	}
	if len(drv.actions) != 1 || drv.actions[0] != input.ActionPlayPause {
		t.Fatalf("unexpected actions: %+v", drv.actions)
	}
	if len(drv.texts) != 1 || drv.texts[0] != "Interstellar" {
		t.Fatalf("unexpected texts: %+v", drv.texts)
	}

	// 4. Verify /pair page is restricted strictly to loopback requests
	req := httptest.NewRequest(http.MethodGet, "/pair", nil)
	req.RemoteAddr = "192.168.1.99:55123"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-loopback /pair access, got %d", rec.Code)
	}
}
