package ws

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"sofa-control/server/internal/auth"
	"sofa-control/server/internal/input"
	"sofa-control/server/internal/netutil"
	"sofa-control/server/internal/power"
)

type Envelope struct {
	Type          string  `json:"t"`
	DX            float64 `json:"dx,omitempty"`
	DY            float64 `json:"dy,omitempty"`
	Button        string  `json:"b,omitempty"`
	State         string  `json:"s,omitempty"`
	Action        string  `json:"a,omitempty"`
	Value         string  `json:"v,omitempty"`
	Cmd           string  `json:"cmd,omitempty"`
	Mode          string  `json:"mode,omitempty"`
	Seconds       int     `json:"seconds,omitempty"`
	Clock         string  `json:"clock,omitempty"`
	FallbackSleep bool    `json:"fallbackSleep,omitempty"`
}

type wsClient struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
}

func (c *wsClient) writeJSON(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteJSON(v)
}

func (c *wsClient) writePing() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
}

type Server struct {
	host          string
	port          int
	pcName        string
	authStore     *auth.Store
	controller    *input.Controller
	powerSched    *power.Scheduler
	upgrader      websocket.Upgrader
	activeClients atomic.Int32
	clientsMu     sync.RWMutex
	clients       map[*wsClient]struct{}
}

func NewServer(
	host string,
	port int,
	pcName string,
	authStore *auth.Store,
	controller *input.Controller,
	powerExec ...power.Executor,
) *Server {
	var execImpl power.Executor
	if len(powerExec) > 0 && powerExec[0] != nil {
		execImpl = powerExec[0]
	} else {
		execImpl = power.NewExecutor()
	}

	s := &Server{
		host:       host,
		port:       port,
		pcName:     pcName,
		authStore:  authStore,
		controller: controller,
		clients:    make(map[*wsClient]struct{}),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
	}

	s.powerSched = power.NewScheduler(
		execImpl,
		func(snap power.StateSnapshot) {
			if snap.Active {
				log.Printf("[power-timer] %s scheduled for %s (%ds remaining)", snap.Mode, snap.TargetClock, snap.RemainingSec)
			} else {
				log.Printf("[power-timer] cleared/inactive")
			}
			s.BroadcastJSON(snap)
		},
		func(ev power.BlockedEvent) {
			log.Printf("[power-blocked] %s", ev.Message)
			s.BroadcastJSON(ev)
		},
	)

	return s
}

func (s *Server) BroadcastJSON(v any) {
	s.clientsMu.RLock()
	list := make([]*wsClient, 0, len(s.clients))
	for c := range s.clients {
		list = append(list, c)
	}
	s.clientsMu.RUnlock()

	for _, c := range list {
		_ = c.writeJSON(v)
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ping", s.withCORS(s.handlePing))
	mux.HandleFunc("/api/pair", s.withCORS(s.handlePair))
	mux.HandleFunc("/ws", s.handleWS)
	mux.HandleFunc("/pair", s.handleLocalPairPage)
	mux.HandleFunc("/pair/qr.png", s.handleLocalQRImage)
	return mux
}

func (s *Server) withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"name":       s.pcName,
		"version":    "0.3.0",
		"brightness": s.controller.SupportsBrightness(),
	})
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}

	var req struct {
		PIN        string `json:"pin"`
		DeviceName string `json:"deviceName"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}

	token, err := s.authStore.PairWithPIN(req.PIN, req.DeviceName)
	if err != nil {
		log.Printf("[pair-failed] from %s: %v", r.RemoteAddr, err)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Invalid PIN"})
		return
	}

	log.Printf("[paired] %q from %s", req.DeviceName, r.RemoteAddr)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"name":  s.pcName,
	})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	dev, ok := s.authStore.ValidateToken(token)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws-upgrade-error] %v", err)
		return
	}
	defer conn.Close()

	if tcpConn, ok := conn.UnderlyingConn().(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(30 * time.Second)
	}

	client := &wsClient{conn: conn}
	s.clientsMu.Lock()
	s.clients[client] = struct{}{}
	s.clientsMu.Unlock()

	count := s.activeClients.Add(1)
	log.Printf("[connected] %s (%s) — active remotes: %d", dev.Name, r.RemoteAddr, count)
	defer func() {
		s.clientsMu.Lock()
		delete(s.clients, client)
		s.clientsMu.Unlock()
		rem := s.activeClients.Add(-1)
		log.Printf("[disconnected] %s (%s) — active remotes: %d", dev.Name, r.RemoteAddr, rem)
	}()

	// Send initial capabilities and live power timer snapshot immediately on connect/wake.
	_ = client.writeJSON(map[string]any{
		"t":          "hello",
		"name":       s.pcName,
		"brightness": s.controller.SupportsBrightness(),
	})
	_ = client.writeJSON(s.powerSched.Snapshot())

	conn.SetReadLimit(8192)
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})

	done := make(chan struct{})
	defer close(done)

	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				_ = client.writePing()
			}
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))

		var env Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}

		switch env.Type {
		case "m":
			_ = s.controller.MoveTouchpad(env.DX, env.DY)
		case "s":
			_ = s.controller.ScrollTouchpad(env.DY)
		case "c":
			_ = s.controller.Click(input.MouseButton(env.Button), input.ClickState(env.State))
		case "k":
			_ = s.controller.TriggerAction(input.ActionKey(env.Action))
		case "txt":
			_ = s.controller.SendText(env.Value)
		case "pwr":
			s.handlePowerCommand(client, env)
		case "ping":
			_ = client.writeJSON(map[string]string{"t": "pong"})
		}
	}
}

func (s *Server) handlePowerCommand(client *wsClient, env Envelope) {
	mode := power.Mode(env.Mode)
	switch env.Cmd {
	case "now":
		log.Printf("[power-now] mode=%s fallbackSleep=%v", mode, env.FallbackSleep)
		s.powerSched.ExecuteNow(mode, env.FallbackSleep)
	case "duration":
		if _, err := s.powerSched.ScheduleDuration(mode, env.Seconds, env.FallbackSleep); err != nil {
			_ = client.writeJSON(map[string]string{"t": "pwr_error", "message": err.Error()})
		}
	case "clock":
		if _, err := s.powerSched.ScheduleClock(mode, env.Clock, env.FallbackSleep); err != nil {
			_ = client.writeJSON(map[string]string{"t": "pwr_error", "message": err.Error()})
		}
	case "extend":
		if _, err := s.powerSched.Extend(env.Seconds); err != nil {
			_ = client.writeJSON(map[string]string{"t": "pwr_error", "message": err.Error()})
		}
	case "cancel":
		s.powerSched.Cancel()
	case "sync":
		_ = client.writeJSON(s.powerSched.Snapshot())
	}
}

func (s *Server) handleLocalQRImage(w http.ResponseWriter, r *http.Request) {
	if !netutil.IsLoopbackRequest(r.RemoteAddr) {
		http.Error(w, "pairing QR is only accessible on the local PC", http.StatusForbidden)
		return
	}
	payload, err := auth.BuildQRPayloadJSON(s.host, s.port, s.authStore.PIN(), s.pcName)
	if err != nil {
		http.Error(w, "failed to encode payload", http.StatusInternalServerError)
		return
	}
	pngBytes, err := auth.GenerateQRPNG(payload, 320)
	if err != nil {
		http.Error(w, "failed to generate QR", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pngBytes)
}

var pairPageTmpl = template.Must(template.New("pair").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>Sofa Control — Pair Phone</title>
<style>
  body { background: #09090b; color: #fafafa; font-family: system-ui, -apple-system, sans-serif; display: flex; align-items: center; justify-content: center; min-height: 100vh; margin: 0; }
  .card { background: #18181b; border: 1px solid #27272a; border-radius: 20px; padding: 32px 36px; text-align: center; max-width: 380px; box-shadow: 0 20px 40px rgba(0,0,0,0.5); }
  h1 { font-size: 22px; margin: 0 0 6px; }
  .sub { color: #a1a1aa; font-size: 14px; margin-bottom: 22px; }
  .qr { background: #fff; padding: 14px; border-radius: 16px; display: inline-block; margin-bottom: 20px; }
  .info { background: #09090b; border: 1px solid #27272a; border-radius: 12px; padding: 14px; text-align: left; font-size: 14px; line-height: 1.7; }
  .pin { font-size: 24px; font-weight: 700; letter-spacing: 4px; color: #38bdf8; }
  code { color: #e4e4e7; font-weight: 600; }
</style>
</head>
<body>
  <div class="card">
    <h1>Sofa Control</h1>
    <div class="sub">Scan from the Sofa Control mobile app to pair with <strong>{{.PCName}}</strong></div>
    <div class="qr"><img src="/pair/qr.png" width="240" height="240" alt="Pairing QR" /></div>
    <div class="info">
      <div>PC Address: <code>{{.Host}}:{{.Port}}</code></div>
      <div>6-Digit PIN: <span class="pin">{{.PIN}}</span></div>
      <div>Active Remotes: <code>{{.Active}}</code> (Paired: <code>{{.Paired}}</code>)</div>
    </div>
  </div>
</body>
</html>`))

func (s *Server) handleLocalPairPage(w http.ResponseWriter, r *http.Request) {
	if !netutil.IsLoopbackRequest(r.RemoteAddr) {
		http.Error(w, "pairing page is only accessible on the local PC", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pairPageTmpl.Execute(w, map[string]any{
		"PCName": s.pcName,
		"Host":   s.host,
		"Port":   s.port,
		"PIN":    s.authStore.PIN(),
		"Active": s.activeClients.Load(),
		"Paired": s.authStore.DeviceCount(),
	})
}

func (s *Server) ListenAddr() string {
	return fmt.Sprintf("0.0.0.0:%d", s.port)
}
