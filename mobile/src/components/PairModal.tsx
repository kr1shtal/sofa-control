import React, { useRef, useState } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { CameraView, useCameraPermissions } from 'expo-camera';
import { Ionicons } from '@expo/vector-icons';
import * as Haptics from 'expo-haptics';
import { colors } from '../theme/colors';
import { PairedServer } from '../services/storage';
import { pairWithPC } from '../services/socket';

interface PairModalProps {
  visible: boolean;
  currentServer: PairedServer | null;
  onClose: () => void;
  onPaired: (server: PairedServer) => void;
  onUnpair: () => void;
}

interface QRPayload {
  v?: number;
  host?: string;
  port?: number;
  pin?: string;
  name?: string;
}

export function PairModal({
  visible,
  currentServer,
  onClose,
  onPaired,
  onUnpair,
}: PairModalProps) {
  const [mode, setMode] = useState<'qr' | 'manual'>('qr');
  const [host, setHost] = useState(currentServer?.host || '');
  const [port, setPort] = useState(String(currentServer?.port || 9876));
  const [pin, setPin] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [permission, requestPermission] = useCameraPermissions();
  const scanLock = useRef(false);

  const executePair = async (targetHost: string, targetPort: number, targetPin: string) => {
    setError(null);
    setLoading(true);
    try {
      const server = await pairWithPC(targetHost, targetPort, targetPin);
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Success);
      setPin('');
      onPaired(server);
    } catch (err: unknown) {
      void Haptics.notificationAsync(Haptics.NotificationFeedbackType.Error);
      setError(err instanceof Error ? err.message : 'Failed to pair with PC');
    } finally {
      setLoading(false);
      setTimeout(() => {
        scanLock.current = false;
      }, 1500);
    }
  };

  const handleManualSubmit = () => {
    const parsedPort = parseInt(port.trim(), 10) || 9876;
    if (!host.trim()) {
      setError('Enter the PC LAN IP address (e.g. 192.168.1.42)');
      return;
    }
    if (pin.trim().length !== 6) {
      setError('Enter the 6-digit PIN shown on your PC');
      return;
    }
    void executePair(host.trim(), parsedPort, pin.trim());
  };

  const handleBarcodeScanned = ({ data }: { data: string }) => {
    if (scanLock.current || loading) return;
    try {
      const parsed = JSON.parse(data) as QRPayload;
      if (!parsed.host || !parsed.pin) {
        return;
      }
      scanLock.current = true;
      void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium);
      void executePair(parsed.host, parsed.port || 9876, parsed.pin);
    } catch {
      // Ignore unrelated QR codes
    }
  };

  return (
    <Modal visible={visible} animationType="slide" transparent onRequestClose={onClose}>
      <KeyboardAvoidingView
        style={styles.backdrop}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
      >
        <View style={styles.card}>
          <View style={styles.header}>
            <Text style={styles.title}>Connect to PC</Text>
            {currentServer && (
              <Pressable onPress={onClose} hitSlop={12}>
                <Ionicons name="close" size={24} color={colors.textSecondary} />
              </Pressable>
            )}
          </View>

          {currentServer && (
            <View style={styles.pairedBanner}>
              <View style={{ flex: 1 }}>
                <Text style={styles.pairedLabel}>Paired PC</Text>
                <Text style={styles.pairedHost}>
                  {currentServer.name} ({currentServer.host}:{currentServer.port})
                </Text>
              </View>
              <Pressable onPress={onUnpair} style={styles.unpairBtn}>
                <Text style={styles.unpairText}>Unpair</Text>
              </Pressable>
            </View>
          )}

          {/* Mode Tabs */}
          <View style={styles.tabs}>
            <Pressable
              onPress={() => {
                setError(null);
                setMode('qr');
              }}
              style={[styles.tab, mode === 'qr' && styles.tabActive]}
            >
              <Ionicons
                name="qr-code-outline"
                size={16}
                color={mode === 'qr' ? colors.accent : colors.textSecondary}
              />
              <Text style={[styles.tabText, mode === 'qr' && styles.tabTextActive]}>
                Scan QR
              </Text>
            </Pressable>
            <Pressable
              onPress={() => {
                setError(null);
                setMode('manual');
              }}
              style={[styles.tab, mode === 'manual' && styles.tabActive]}
            >
              <Ionicons
                name="create-outline"
                size={16}
                color={mode === 'manual' ? colors.accent : colors.textSecondary}
              />
              <Text style={[styles.tabText, mode === 'manual' && styles.tabTextActive]}>
                IP & PIN
              </Text>
            </Pressable>
          </View>

          {error && (
            <View style={styles.errorBox}>
              <Text style={styles.errorText}>{error}</Text>
            </View>
          )}

          {mode === 'qr' ? (
            <View style={styles.qrSection}>
              {!permission ? (
                <ActivityIndicator color={colors.accent} />
              ) : !permission.granted ? (
                <View style={styles.permBox}>
                  <Ionicons name="camera-outline" size={36} color={colors.textSecondary} />
                  <Text style={styles.permText}>
                    Allow camera access to scan the QR code shown in your PC terminal, or use the IP
                    & PIN tab.
                  </Text>
                  <Pressable onPress={() => void requestPermission()} style={styles.primaryBtn}>
                    <Text style={styles.primaryBtnText}>Enable Camera</Text>
                  </Pressable>
                </View>
              ) : (
                <View style={styles.cameraWrapper}>
                  <CameraView
                    style={styles.camera}
                    facing="back"
                    barcodeScannerSettings={{ barcodeTypes: ['qr'] }}
                    onBarcodeScanned={handleBarcodeScanned}
                  />
                  {loading && (
                    <View style={styles.cameraOverlay}>
                      <ActivityIndicator size="large" color={colors.accent} />
                      <Text style={styles.overlayText}>Pairing with PC...</Text>
                    </View>
                  )}
                </View>
              )}
              <Text style={styles.helperText}>
                Run the Go server on your PC and point your camera at the terminal QR code (or open
                http://localhost:9876/pair on your PC).
              </Text>
            </View>
          ) : (
            <View style={styles.form}>
              <View style={styles.rowInputs}>
                <View style={{ flex: 2 }}>
                  <Text style={styles.label}>PC LAN IP</Text>
                  <TextInput
                    value={host}
                    onChangeText={setHost}
                    placeholder="192.168.1.42"
                    placeholderTextColor={colors.textMuted}
                    keyboardType="decimal-pad"
                    autoCapitalize="none"
                    style={styles.input}
                  />
                </View>
                <View style={{ flex: 1 }}>
                  <Text style={styles.label}>Port</Text>
                  <TextInput
                    value={port}
                    onChangeText={setPort}
                    placeholder="9876"
                    placeholderTextColor={colors.textMuted}
                    keyboardType="number-pad"
                    style={styles.input}
                  />
                </View>
              </View>

              <View>
                <Text style={styles.label}>6-Digit Pairing PIN</Text>
                <TextInput
                  value={pin}
                  onChangeText={setPin}
                  placeholder="123456"
                  placeholderTextColor={colors.textMuted}
                  keyboardType="number-pad"
                  maxLength={6}
                  style={[styles.input, styles.pinInput]}
                />
              </View>

              <Pressable
                onPress={handleManualSubmit}
                disabled={loading}
                style={({ pressed }) => [styles.primaryBtn, pressed && { opacity: 0.85 }]}
              >
                {loading ? (
                  <ActivityIndicator color="#04131d" />
                ) : (
                  <Text style={styles.primaryBtnText}>Pair & Connect</Text>
                )}
              </Pressable>
            </View>
          )}
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0, 0, 0, 0.78)',
    justifyContent: 'flex-end',
  },
  card: {
    backgroundColor: colors.surface,
    borderTopLeftRadius: 26,
    borderTopRightRadius: 26,
    borderTopWidth: 1,
    borderColor: colors.border,
    paddingHorizontal: 18,
    paddingTop: 18,
    paddingBottom: 28,
    gap: 14,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
  },
  title: {
    color: colors.textPrimary,
    fontSize: 19,
    fontWeight: '700',
  },
  pairedBanner: {
    flexDirection: 'row',
    alignItems: 'center',
    backgroundColor: colors.bg,
    borderRadius: 14,
    borderWidth: 1,
    borderColor: colors.border,
    padding: 12,
    gap: 10,
  },
  pairedLabel: {
    color: colors.textMuted,
    fontSize: 11,
    fontWeight: '600',
    textTransform: 'uppercase',
  },
  pairedHost: {
    color: colors.textPrimary,
    fontSize: 13,
    fontWeight: '600',
    marginTop: 2,
  },
  unpairBtn: {
    paddingHorizontal: 12,
    paddingVertical: 7,
    borderRadius: 10,
    backgroundColor: 'rgba(239, 68, 68, 0.14)',
  },
  unpairText: {
    color: colors.danger,
    fontSize: 12,
    fontWeight: '700',
  },
  tabs: {
    flexDirection: 'row',
    backgroundColor: colors.bg,
    borderRadius: 14,
    padding: 4,
    borderWidth: 1,
    borderColor: colors.border,
  },
  tab: {
    flex: 1,
    height: 38,
    borderRadius: 10,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
  },
  tabActive: {
    backgroundColor: colors.surfaceElevated,
  },
  tabText: {
    color: colors.textSecondary,
    fontSize: 13,
    fontWeight: '600',
  },
  tabTextActive: {
    color: colors.accent,
  },
  errorBox: {
    backgroundColor: 'rgba(239, 68, 68, 0.12)',
    borderColor: 'rgba(239, 68, 68, 0.35)',
    borderWidth: 1,
    borderRadius: 12,
    padding: 10,
  },
  errorText: {
    color: '#fca5a5',
    fontSize: 13,
  },
  qrSection: {
    alignItems: 'center',
    gap: 12,
  },
  cameraWrapper: {
    width: '100%',
    height: 250,
    borderRadius: 18,
    overflow: 'hidden',
    borderWidth: 1,
    borderColor: colors.border,
    backgroundColor: colors.bg,
  },
  camera: {
    flex: 1,
  },
  cameraOverlay: {
    position: 'absolute',
    top: 0,
    right: 0,
    bottom: 0,
    left: 0,
    backgroundColor: 'rgba(5, 5, 7, 0.78)',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 10,
  },
  overlayText: {
    color: colors.textPrimary,
    fontSize: 14,
    fontWeight: '600',
  },
  permBox: {
    width: '100%',
    backgroundColor: colors.bg,
    borderRadius: 18,
    borderWidth: 1,
    borderColor: colors.border,
    padding: 22,
    alignItems: 'center',
    gap: 12,
  },
  permText: {
    color: colors.textSecondary,
    fontSize: 13,
    textAlign: 'center',
    lineHeight: 19,
  },
  helperText: {
    color: colors.textMuted,
    fontSize: 12,
    textAlign: 'center',
    lineHeight: 17,
  },
  form: {
    gap: 12,
  },
  rowInputs: {
    flexDirection: 'row',
    gap: 10,
  },
  label: {
    color: colors.textSecondary,
    fontSize: 12,
    fontWeight: '600',
    marginBottom: 6,
  },
  input: {
    height: 48,
    backgroundColor: colors.bg,
    borderRadius: 14,
    borderWidth: 1,
    borderColor: colors.border,
    paddingHorizontal: 14,
    color: colors.textPrimary,
    fontSize: 15,
  },
  pinInput: {
    letterSpacing: 6,
    fontSize: 19,
    fontWeight: '700',
    textAlign: 'center',
  },
  primaryBtn: {
    height: 50,
    borderRadius: 14,
    backgroundColor: colors.accent,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 20,
    marginTop: 4,
  },
  primaryBtnText: {
    color: '#04131d',
    fontSize: 15,
    fontWeight: '700',
  },
});
