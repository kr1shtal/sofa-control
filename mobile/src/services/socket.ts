import { AppState, AppStateStatus, Platform } from 'react-native';
import { PairedServer } from './storage';

export type ConnectionStatus = 'unpaired' | 'connecting' | 'connected' | 'reconnecting' | 'auth_failed';

export type RemoteAction =
  | 'play_pause'
  | 'skip_back'
  | 'skip_fwd'
  | 'vol_down'
  | 'vol_up'
  | 'mute'
  | 'fullscreen'
  | 'brightness_down'
  | 'brightness_up'
  | 'enter'
  | 'backspace'
  | 'space';

export interface ServerCapabilities {
  brightness: boolean;
}

type StatusListener = (status: ConnectionStatus) => void;
type CapabilitiesListener = (caps: ServerCapabilities) => void;

function round2(n: number): number {
  return Math.round(n * 100) / 100;
}

export async function pairWithPC(
  host: string,
  port: number,
  pin: string,
  deviceName?: string
): Promise<PairedServer> {
  const cleanHost = host.trim();
  const cleanPin = pin.trim();
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 5000);

  try {
    const res = await fetch(`http://${cleanHost}:${port}/api/pair`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        pin: cleanPin,
        deviceName: deviceName || `${Platform.OS === 'android' ? 'Android' : 'Mobile'} Remote`,
      }),
      signal: controller.signal,
    });

    if (res.status === 401) {
      throw new Error('Incorrect 6-digit PIN. Check the PIN shown on your PC.');
    }
    if (!res.ok) {
      throw new Error(`PC returned status ${res.status}`);
    }

    const data = (await res.json()) as { token: string; name: string };
    return {
      host: cleanHost,
      port,
      token: data.token,
      name: data.name || cleanHost,
    };
  } catch (err: unknown) {
    if (err instanceof Error && err.name === 'AbortError') {
      throw new Error(
        `Could not reach ${cleanHost}:${port}. Make sure your PC server is running and both devices are on the same Wi-Fi.`
      );
    }
    throw err;
  } finally {
    clearTimeout(timeout);
  }
}

export class RemoteSocketClient {
  private server: PairedServer | null = null;
  private ws: WebSocket | null = null;
  private status: ConnectionStatus = 'unpaired';
  private capabilities: ServerCapabilities = { brightness: false };
  private listeners = new Set<StatusListener>();
  private capListeners = new Set<CapabilitiesListener>();
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private heartbeatTimer: ReturnType<typeof setInterval> | null = null;
  private appStateSub: { remove: () => void } | null = null;
  private manualStop = false;

  // Coalesced high-frequency touchpad deltas flushed once per animation frame
  private pendingMoveX = 0;
  private pendingMoveY = 0;
  private pendingScrollY = 0;
  private rafId: number | null = null;

  constructor() {
    this.appStateSub = AppState.addEventListener('change', this.handleAppStateChange);
  }

  public destroy(): void {
    this.disconnect();
    this.appStateSub?.remove();
    this.appStateSub = null;
    this.listeners.clear();
    this.capListeners.clear();
  }

  public getStatus(): ConnectionStatus {
    return this.status;
  }

  public subscribe(listener: StatusListener): () => void {
    this.listeners.add(listener);
    listener(this.status);
    return () => {
      this.listeners.delete(listener);
    };
  }

  public subscribeCapabilities(listener: CapabilitiesListener): () => void {
    this.capListeners.add(listener);
    listener(this.capabilities);
    return () => {
      this.capListeners.delete(listener);
    };
  }

  private setCapabilities(next: ServerCapabilities): void {
    if (this.capabilities.brightness === next.brightness) return;
    this.capabilities = next;
    this.capListeners.forEach((fn) => fn(next));
  }

  private setStatus(next: ConnectionStatus): void {
    if (this.status === next) return;
    this.status = next;
    this.listeners.forEach((fn) => fn(next));
  }

  public connect(server: PairedServer): void {
    this.manualStop = false;
    this.server = server;
    this.clearTimers();
    this.closeSocketOnly();
    this.openSocket(true);
  }

  public disconnect(): void {
    this.manualStop = true;
    this.server = null;
    this.clearTimers();
    this.closeSocketOnly();
    this.setStatus('unpaired');
  }

  public reconnectNow(): void {
    if (!this.server) return;
    this.manualStop = false;
    if (this.ws && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return;
    }
    this.clearTimers();
    this.openSocket(false);
  }

  private handleAppStateChange = (nextState: AppStateStatus): void => {
    if (nextState === 'active' && this.server && !this.manualStop) {
      this.reconnectNow();
    }
  };

  private openSocket(initial: boolean): void {
    if (!this.server || this.manualStop) return;

    this.setStatus(initial ? 'connecting' : 'reconnecting');
    const url = `ws://${this.server.host}:${this.server.port}/ws?token=${encodeURIComponent(this.server.token)}`;

    let opened = false;
    const socket = new WebSocket(url);
    this.ws = socket;

    socket.onopen = () => {
      if (this.ws !== socket) return;
      opened = true;
      this.setStatus('connected');
      this.startHeartbeat();
    };

    socket.onmessage = (evt) => {
      if (this.ws !== socket || typeof evt.data !== 'string') return;
      try {
        const msg = JSON.parse(evt.data) as { t?: string; brightness?: boolean };
        if (msg.t === 'hello') {
          this.setCapabilities({ brightness: Boolean(msg.brightness) });
        }
      } catch {
        // ignore non-JSON frames
      }
    };

    socket.onclose = () => {
      if (this.ws !== socket) return;
      this.ws = null;
      this.stopHeartbeat();
      if (this.manualStop || !this.server) return;

      if (!opened) {
        void this.checkIfAuthRejected(this.server);
      }
      this.scheduleReconnect();
    };

    socket.onerror = () => {
      // Handled by onclose
    };
  }

  private async checkIfAuthRejected(srv: PairedServer): Promise<void> {
    try {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 2000);
      const ping = await fetch(`http://${srv.host}:${srv.port}/api/ping`, {
        signal: controller.signal,
      });
      clearTimeout(timer);
      if (ping.ok && this.ws === null && this.server?.token === srv.token) {
        // Server is reachable over HTTP, so WebSocket rejection means the saved token is no longer valid
        this.manualStop = true;
        this.clearTimers();
        this.setStatus('auth_failed');
      }
    } catch {
      // PC is simply offline or unreachable right now; keep retrying
    }
  }

  private scheduleReconnect(): void {
    if (this.manualStop || !this.server || this.reconnectTimer) return;
    this.setStatus('reconnecting');
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      this.openSocket(false);
    }, 1800);
  }

  private startHeartbeat(): void {
    this.stopHeartbeat();
    this.heartbeatTimer = setInterval(() => {
      this.sendRaw({ t: 'ping' });
    }, 20000);
  }

  private stopHeartbeat(): void {
    if (this.heartbeatTimer) {
      clearInterval(this.heartbeatTimer);
      this.heartbeatTimer = null;
    }
  }

  private clearTimers(): void {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.rafId !== null) {
      cancelAnimationFrame(this.rafId);
      this.rafId = null;
    }
    this.pendingMoveX = 0;
    this.pendingMoveY = 0;
    this.pendingScrollY = 0;
    this.stopHeartbeat();
  }

  private closeSocketOnly(): void {
    if (this.ws) {
      const old = this.ws;
      this.ws = null;
      old.onopen = null;
      old.onmessage = null;
      old.onclose = null;
      old.onerror = null;
      try {
        old.close();
      } catch {
        // ignore
      }
    }
  }

  private sendRaw(payload: Record<string, unknown>, dropIfBackpressured = false): void {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
    if (dropIfBackpressured && this.ws.bufferedAmount > 4096) {
      return;
    }
    try {
      this.ws.send(JSON.stringify(payload));
    } catch {
      // ignore transient socket error
    }
  }

  private scheduleFrameFlush(): void {
    if (this.rafId !== null) return;
    this.rafId = requestAnimationFrame(() => {
      this.rafId = null;
      if (this.pendingMoveX !== 0 || this.pendingMoveY !== 0) {
        const dx = round2(this.pendingMoveX);
        const dy = round2(this.pendingMoveY);
        this.pendingMoveX = 0;
        this.pendingMoveY = 0;
        if (dx !== 0 || dy !== 0) {
          this.sendRaw({ t: 'm', dx, dy }, true);
        }
      }
      if (this.pendingScrollY !== 0) {
        const dy = round2(this.pendingScrollY);
        this.pendingScrollY = 0;
        if (dy !== 0) {
          this.sendRaw({ t: 's', dy }, true);
        }
      }
    });
  }

  public queueMove(dx: number, dy: number): void {
    this.pendingMoveX += dx;
    this.pendingMoveY += dy;
    this.scheduleFrameFlush();
  }

  public queueScroll(dy: number): void {
    this.pendingScrollY += dy;
    this.scheduleFrameFlush();
  }

  public sendClick(button: 'left' | 'right' = 'left', state: 'tap' | 'double' = 'tap'): void {
    this.sendRaw({ t: 'c', b: button, s: state });
  }

  public sendAction(action: RemoteAction): void {
    this.sendRaw({ t: 'k', a: action });
  }

  public sendText(value: string): void {
    if (!value) return;
    this.sendRaw({ t: 'txt', v: value });
  }
}
