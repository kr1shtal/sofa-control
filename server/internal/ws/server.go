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
)

type Envelope struct {
	Type   string  `json:"t"`
	DX     float64 `json:"dx,omitempty"`
	DY     float64 `json:"dy,omitempty"`
	Button string  `json:"b,omitempty"`
	State  string  `json:"s,omitempty"`
	Action string  `json:"a,omitempty"`
	Value  string  `json:"v,omitempty"`
}

type Server struct {
	host          string
	port          int
	pcName        string
	authStore     *auth.Store
	controller    *input.Controller
	upgrader      websocket.Upgrader
	activeClients atomic.Int32
}

func NewServer(host string, port int, pcName string, authStore *auth.Store, controller *input.Controller) *Server {
	return &Server{
		host:       host,
		port:       port,
		pcName:     pcName,
		authStore:  authStore,
		controller: controller,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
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
		"version":    "0.2.0",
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

	// Ensure TCP_NODELAY for instant low-latency touchpad delivery.
	if tcpConn, ok := conn.UnderlyingConn().(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(30 * time.Second)
	}

	count := s.activeClients.Add(1)
	log.Printf("[connected] %s (%s) — active remotes: %d", dev.Name, r.RemoteAddr, count)
	defer func() {
		rem := s.activeClients.Add(-1)
		log.Printf("[disconnected] %s (%s) — active remotes: %d", dev.Name, r.RemoteAddr, rem)
	}()

	var writeMu sync.Mutex
	writeJSONMsg := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(v)
	}

	// Send initial server capabilities so the mobile UI shows brightness controls only on laptops.
	_ = writeJSONMsg(map[string]any{
		"t":          "hello",
		"name":       s.pcName,
		"brightness": s.controller.SupportsBrightness(),
	})

	conn.SetReadLimit(8192)
	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})

	done := make(chan struct{})
	defer close(done)

	// Server ping loop so dead Wi-Fi sockets clean up automatically.
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				writeMu.Lock()
				_ = conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
				writeMu.Unlock()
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
		case "ping":
			_ = writeJSONMsg(map[string]string{"t": "pong"})
		}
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
