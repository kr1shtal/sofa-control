package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

type PairedDevice struct {
	Name     string    `json:"name"`
	PairedAt time.Time `json:"pairedAt"`
	LastSeen time.Time `json:"lastSeen"`
}

type persistedState struct {
	PIN     string                  `json:"pin"`
	Devices map[string]PairedDevice `json:"devices"`
}

type QRPayload struct {
	Version int    `json:"v"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	PIN     string `json:"pin"`
	Name    string `json:"name"`
}

type Store struct {
	mu       sync.RWMutex
	filePath string
	state    persistedState
}

func DefaultStatePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".sofa-control", "state.json"), nil
}

func NewStore(filePath string, forceNewPIN bool) (*Store, error) {
	s := &Store{
		filePath: filePath,
		state: persistedState{
			Devices: make(map[string]PairedDevice),
		},
	}

	if data, err := os.ReadFile(filePath); err == nil {
		_ = json.Unmarshal(data, &s.state)
		if s.state.Devices == nil {
			s.state.Devices = make(map[string]PairedDevice)
		}
	}

	if forceNewPIN || len(s.state.PIN) != 6 {
		pin, err := generate6DigitPIN()
		if err != nil {
			return nil, err
		}
		s.state.PIN = pin
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}

	return s, nil
}

func (s *Store) PIN() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.PIN
}

func (s *Store) DeviceCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.state.Devices)
}

func (s *Store) PairWithPIN(pin, deviceName string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cleanPIN := strings.TrimSpace(pin)
	if subtle.ConstantTimeCompare([]byte(cleanPIN), []byte(s.state.PIN)) != 1 {
		return "", errors.New("invalid pairing PIN")
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", err
	}
	token := hex.EncodeToString(tokenBytes)

	if strings.TrimSpace(deviceName) == "" {
		deviceName = "Mobile Remote"
	}
	now := time.Now()
	s.state.Devices[token] = PairedDevice{
		Name:     deviceName,
		PairedAt: now,
		LastSeen: now,
	}

	if err := s.saveLocked(); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) ValidateToken(token string) (PairedDevice, bool) {
	if token == "" {
		return PairedDevice{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	dev, ok := s.state.Devices[token]
	if !ok {
		return PairedDevice{}, false
	}
	dev.LastSeen = time.Now()
	s.state.Devices[token] = dev
	return dev, true
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

func generate6DigitPIN() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func BuildQRPayloadJSON(host string, port int, pin, pcName string) (string, error) {
	b, err := json.Marshal(QRPayload{
		Version: 1,
		Host:    host,
		Port:    port,
		PIN:     pin,
		Name:    pcName,
	})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func GenerateQRPNG(payload string, size int) ([]byte, error) {
	return qrcode.Encode(payload, qrcode.Medium, size)
}

// RenderTerminalQR renders a compact QR code using Unicode half-blocks so 2 vertical modules fit in 1 line.
func RenderTerminalQR(payload string) (string, error) {
	qr, err := qrcode.New(payload, qrcode.Low)
	if err != nil {
		return "", err
	}
	bmp := qr.Bitmap()
	if len(bmp) == 0 {
		return "", nil
	}

	var sb strings.Builder
	// In go-qrcode, true = black module, false = white quiet-zone/background.
	// On a dark terminal background, rendering light blocks on dark background (inverted) or dark-on-light quiet zone:
	// Standard dark-on-white quiet zone ensures phone cameras scan reliably on BOTH dark and light terminal themes!
	for y := 0; y < len(bmp); y += 2 {
		sb.WriteString("  ")
		for x := 0; x < len(bmp[y]); x++ {
			topBlack := bmp[y][x]
			botBlack := false
			if y+1 < len(bmp) {
				botBlack = bmp[y+1][x]
			}
			// Draw white modules with full/half blocks so black QR modules are dark background with a bright white border.
			topWhite := !topBlack
			botWhite := !botBlack

			switch {
			case topWhite && botWhite:
				sb.WriteRune('█')
			case topWhite && !botWhite:
				sb.WriteRune('▀')
			case !topWhite && botWhite:
				sb.WriteRune('▄')
			default:
				sb.WriteRune(' ')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String(), nil
}
