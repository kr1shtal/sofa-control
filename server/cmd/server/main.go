package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime"
	"strings"
	"syscall"

	"sofa-control/server/internal/auth"
	"sofa-control/server/internal/input"
	"sofa-control/server/internal/netutil"
	"sofa-control/server/internal/ws"
)

func enableWindowsUTF8Console() {
	if runtime.GOOS != "windows" {
		return
	}
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setCP := kernel32.NewProc("SetConsoleOutputCP")
	_, _, _ = setCP.Call(uintptr(65001))
}

func main() {
	enableWindowsUTF8Console()

	port := flag.Int("port", 9876, "TCP port for HTTP pairing and WebSocket remote control")
	hostOverride := flag.String("host", "", "Override detected LAN IPv4 address for QR code")
	sensitivity := flag.Float64("sensitivity", 1.65, "Base touchpad pointer sensitivity")
	newPIN := flag.Bool("new-pin", false, "Generate a fresh 6-digit pairing PIN")
	flag.Parse()

	pcName, err := os.Hostname()
	if err != nil || strings.TrimSpace(pcName) == "" {
		pcName = "Windows-PC"
	}

	statePath, err := auth.DefaultStatePath()
	if err != nil {
		log.Fatalf("Failed to determine state directory: %v", err)
	}

	store, err := auth.NewStore(statePath, *newPIN)
	if err != nil {
		log.Fatalf("Failed to initialize pairing store: %v", err)
	}

	driver, err := input.NewDriver()
	if err != nil {
		log.Fatalf("Failed to initialize OS input driver: %v", err)
	}

	physCfg := input.DefaultPhysicsConfig()
	if *sensitivity > 0 {
		physCfg.BaseSensitivity = *sensitivity
	}
	controller := input.NewController(driver, physCfg)

	candidates := netutil.DetectLANIPs()
	lanIP := netutil.PrimaryLANIP()
	if strings.TrimSpace(*hostOverride) != "" {
		lanIP = strings.TrimSpace(*hostOverride)
	}

	payload, err := auth.BuildQRPayloadJSON(lanIP, *port, store.PIN(), pcName)
	if err != nil {
		log.Fatalf("Failed to build QR payload: %v", err)
	}

	fmt.Println("============================================================")
	fmt.Printf("  SOFA CONTROL — PC Remote Server (%s)\n", pcName)
	fmt.Println("============================================================")
	fmt.Printf("  LAN IP & Port : %s:%d\n", lanIP, *port)
	if len(candidates) > 1 {
		var others []string
		for _, c := range candidates[1:] {
			if c.Score > 0 {
				others = append(others, fmt.Sprintf("%s (%s)", c.IP, c.Interface))
			}
		}
		if len(others) > 0 {
			fmt.Printf("  Other LAN IPs : %s\n", strings.Join(others, ", "))
		}
	}
	fmt.Printf("  6-Digit PIN   : %s\n", store.PIN())
	fmt.Printf("  Browser QR    : http://localhost:%d/pair\n", *port)
	fmt.Println("------------------------------------------------------------")
	fmt.Println("  Scan this QR code in the Sofa Control mobile app:")
	fmt.Println()
	if qrArt, err := auth.RenderTerminalQR(payload); err == nil {
		fmt.Print(qrArt)
	}
	fmt.Println("------------------------------------------------------------")
	fmt.Println("  Waiting for phone connection... (Press Ctrl+C to stop)")
	fmt.Println()

	srv := ws.NewServer(lanIP, *port, pcName, store, controller)
	if err := http.ListenAndServe(srv.ListenAddr(), srv.Handler()); err != nil {
		log.Fatalf("Server stopped: %v", err)
	}
}
