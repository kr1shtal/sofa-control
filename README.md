# Sofa Control (Iteration 1 MVP)

A lightweight, low-latency PC remote control built for watching movies from the sofa.

- **`server/`** — Single-binary **Go** companion server for Windows (pure-Go Win32 `SendInput`, pointer velocity acceleration + sub-pixel remainder accumulator, QR & 6-digit PIN pairing, low-latency `TCP_NODELAY` WebSocket).
- **`mobile/`** — **React Native (Expo + TypeScript)** mobile remote (OLED true-black theme, 60–120 Hz touchpad gestures, press-and-hold volume/skip buttons, popup phone keyboard for typing movie titles, and automatic wake reconnect).

---

## Quick Start (Test on Your Android 11 Phone)

Make sure your **PC** and **Android 11 phone** are connected to the **same home router** (not Guest Wi-Fi).

### 1. Start the PC Server

Open PowerShell or Windows Terminal:

```powershell
cd C:\Dev\Projects\sofa-control\server
.\sofa-control-server.exe
# (or run directly from source: go run ./cmd/server)
```

- **First run**: If Windows Defender Firewall prompts you, check **Private networks** (and **Public networks** if your home Wi-Fi profile is marked Public) and click **Allow access**.
- The console prints your **LAN IP**, **6-digit PIN**, and a **QR code** (you can also view a crisp browser QR code locally at `http://localhost:9876/pair`).

> **If your phone cannot reach the PC** because Windows Firewall blocked port `9876`, run this once in an Administrator PowerShell window:
> ```powershell
> New-NetFirewallRule -DisplayName "Sofa Control Server" -Direction Inbound -Protocol TCP -LocalPort 9876 -Action Allow
> ```

### 2. Run the Mobile App in Expo Go (Live Preview — No Google Play Publishing)

1. On your Android 11 phone, install the free **Expo Go** developer viewer app.
2. On your PC, open a second terminal window:
   ```powershell
   cd C:\Dev\Projects\sofa-control\mobile
   npm.cmd start
   ```
   *( Note: If PowerShell blocks `npm`, use `npm.cmd start` or run from `cmd.exe` / Git Bash ).*
3. Open **Expo Go** on your phone and scan the Expo terminal QR code to open **Sofa Control**.
4. Inside **Sofa Control**, scan the **Go PC Server's QR code** (or switch to the **IP & PIN** tab and enter the PC IP + 6-digit PIN).

Your phone remembers the paired PC token and reconnects automatically whenever you unlock your screen mid-movie!

---

## Controls Included in Iteration 1

- **Touchpad**:
  - **1-finger drag**: Smooth velocity-accelerated cursor movement
  - **1-finger tap**: Left Click
  - **2-finger tap**: Right Click
  - **2-finger vertical drag**: Mouse Wheel Scroll
- **Media Deck**:
  - **Play / Pause** (`Space`)
  - **Skip - / Skip +** (`Left Arrow` / `Right Arrow` — hold to repeat)
  - **Vol - / Mute / Vol +** (Global Windows System Volume & Mute — hold volume to repeat)
  - **Bright - / Bright +** (Laptop-only native Windows brightness — shown automatically when paired with a laptop, hidden on desktop PCs)
  - **Fullscreen** (`F` key — universal across YouTube, Netflix, VLC, Plex)
  - **Keyboard**: Pops up your phone's keyboard (supports typing & voice dictation) to send Unicode movie titles + `Enter` / `Backspace` to the PC.

---

## Building a Private Standalone `.apk` (No Google Play Publishing Needed)

Once you're happy with how the app feels and want your own **Sofa Control** icon on your Android 11 home screen (without running `npm start` on your PC):

```powershell
cd C:\Dev\Projects\sofa-control\mobile
npx.cmd eas-cli build -p android --profile preview
```

Expo's cloud builder compiles a private `.apk` download link you can tap and install directly on your Android 11 phone.
