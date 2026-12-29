import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { StatusBar } from 'expo-status-bar';
import { GestureHandlerRootView } from 'react-native-gesture-handler';
import { SafeAreaProvider, SafeAreaView } from 'react-native-safe-area-context';
import { Ionicons } from '@expo/vector-icons';

import { colors } from './src/theme/colors';
import {
  clearPairedServer,
  loadPairedServer,
  PairedServer,
  savePairedServer,
} from './src/services/storage';
import {
  ConnectionStatus,
  RemoteAction,
  RemoteSocketClient,
} from './src/services/socket';
import { TouchpadArea } from './src/components/TouchpadArea';
import { MediaDeck } from './src/components/MediaDeck';
import { KeyboardSheet } from './src/components/KeyboardSheet';
import { PairModal } from './src/components/PairModal';

export default function App() {
  const clientRef = useRef<RemoteSocketClient | null>(null);
  if (!clientRef.current) {
    clientRef.current = new RemoteSocketClient();
  }

  const [pairedServer, setPairedServer] = useState<PairedServer | null>(null);
  const [status, setStatus] = useState<ConnectionStatus>('unpaired');
  const [supportsBrightness, setSupportsBrightness] = useState(false);
  const [pairModalOpen, setPairModalOpen] = useState(false);
  const [keyboardOpen, setKeyboardOpen] = useState(false);
  const [bootstrapped, setBootstrapped] = useState(false);

  useEffect(() => {
    const client = clientRef.current!;
    const unsubscribe = client.subscribe(setStatus);
    const unsubscribeCaps = client.subscribeCapabilities((caps) => {
      setSupportsBrightness(caps.brightness);
    });

    void (async () => {
      const saved = await loadPairedServer();
      if (saved) {
        setPairedServer(saved);
        client.connect(saved);
      } else {
        setPairModalOpen(true);
      }
      setBootstrapped(true);
    })();

    return () => {
      unsubscribe();
      unsubscribeCaps();
      client.destroy();
    };
  }, []);

  const handlePaired = useCallback(async (server: PairedServer) => {
    await savePairedServer(server);
    setPairedServer(server);
    setPairModalOpen(false);
    clientRef.current?.connect(server);
  }, []);

  const handleUnpair = useCallback(async () => {
    clientRef.current?.disconnect();
    await clearPairedServer();
    setPairedServer(null);
  }, []);

  const handleMove = useCallback((dx: number, dy: number) => {
    clientRef.current?.queueMove(dx, dy);
  }, []);

  const handleScroll = useCallback((dy: number) => {
    clientRef.current?.queueScroll(dy);
  }, []);

  const handleLeftClick = useCallback(() => {
    clientRef.current?.sendClick('left', 'tap');
  }, []);

  const handleRightClick = useCallback(() => {
    clientRef.current?.sendClick('right', 'tap');
  }, []);

  const handleAction = useCallback((action: RemoteAction) => {
    clientRef.current?.sendAction(action);
  }, []);

  const handleSendText = useCallback((text: string) => {
    clientRef.current?.sendText(text);
  }, []);

  const handleStatusPillPress = () => {
    if (!pairedServer || status === 'auth_failed') {
      setPairModalOpen(true);
      return;
    }
    if (status !== 'connected') {
      clientRef.current?.reconnectNow();
    } else {
      setPairModalOpen(true);
    }
  };

  const statusMeta = getStatusMeta(status, pairedServer);

  return (
    <GestureHandlerRootView style={styles.root}>
      <SafeAreaProvider>
        <SafeAreaView style={styles.safeArea} edges={['top', 'bottom']}>
          <StatusBar style="light" />

          {/* Top Bar */}
          <View style={styles.topBar}>
            <Pressable onPress={handleStatusPillPress} style={styles.statusPill}>
              <View style={[styles.statusDot, { backgroundColor: statusMeta.dotColor }]} />
              <View style={styles.statusTextWrap}>
                <Text style={styles.pcTitle} numberOfLines={1}>
                  {pairedServer ? pairedServer.name : 'Sofa Control'}
                </Text>
                <Text style={styles.statusSub} numberOfLines={1}>
                  {statusMeta.subtitle}
                </Text>
              </View>
            </Pressable>

            <Pressable
              onPress={() => setPairModalOpen(true)}
              style={({ pressed }) => [styles.pairIconBtn, pressed && { opacity: 0.7 }]}
              hitSlop={8}
            >
              <Ionicons name="qr-code-outline" size={20} color={colors.textPrimary} />
            </Pressable>
          </View>

          {/* Touchpad Surface */}
          <TouchpadArea
            connected={status === 'connected'}
            onMove={handleMove}
            onScroll={handleScroll}
            onLeftClick={handleLeftClick}
            onRightClick={handleRightClick}
          />

          {/* Media & Keyboard Deck */}
          <MediaDeck
            showBrightness={supportsBrightness}
            onAction={handleAction}
            onOpenKeyboard={() => setKeyboardOpen(true)}
          />

          {/* Popup Phone Keyboard Sheet */}
          <KeyboardSheet
            visible={keyboardOpen}
            onClose={() => setKeyboardOpen(false)}
            onSendText={handleSendText}
            onAction={handleAction}
          />

          {/* Pairing Modal (QR + Manual IP/PIN) */}
          {bootstrapped && (
            <PairModal
              visible={pairModalOpen}
              currentServer={pairedServer}
              onClose={() => {
                if (pairedServer) {
                  setPairModalOpen(false);
                }
              }}
              onPaired={(srv) => void handlePaired(srv)}
              onUnpair={() => void handleUnpair()}
            />
          )}
        </SafeAreaView>
      </SafeAreaProvider>
    </GestureHandlerRootView>
  );
}

function getStatusMeta(
  status: ConnectionStatus,
  server: PairedServer | null
): { dotColor: string; subtitle: string } {
  if (!server || status === 'unpaired') {
    return { dotColor: colors.danger, subtitle: 'Tap to pair with your PC' };
  }
  switch (status) {
    case 'connected':
      return { dotColor: colors.success, subtitle: `Connected • ${server.host}` };
    case 'connecting':
      return { dotColor: colors.warning, subtitle: `Connecting to ${server.host}...` };
    case 'reconnecting':
      return { dotColor: colors.warning, subtitle: 'Reconnecting... (tap to retry)' };
    case 'auth_failed':
      return { dotColor: colors.danger, subtitle: 'PIN changed — tap to re-pair' };
  }
}

const styles = StyleSheet.create({
  root: {
    flex: 1,
    backgroundColor: colors.bg,
  },
  safeArea: {
    flex: 1,
    backgroundColor: colors.bg,
  },
  topBar: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 14,
    paddingTop: 6,
    gap: 10,
  },
  statusPill: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.surface,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: colors.border,
    paddingHorizontal: 14,
    paddingVertical: 9,
    gap: 10,
  },
  statusDot: {
    width: 9,
    height: 9,
    borderRadius: 5,
  },
  statusTextWrap: {
    flex: 1,
  },
  pcTitle: {
    color: colors.textPrimary,
    fontSize: 14,
    fontWeight: '700',
  },
  statusSub: {
    color: colors.textSecondary,
    fontSize: 11,
    marginTop: 1,
  },
  pairIconBtn: {
    width: 44,
    height: 44,
    borderRadius: 15,
    backgroundColor: colors.surface,
    borderWidth: 1,
    borderColor: colors.border,
    alignItems: 'center',
    justifyContent: 'center',
  },
});
