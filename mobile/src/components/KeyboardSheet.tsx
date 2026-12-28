import React, { useEffect, useRef, useState } from 'react';
import {
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  StyleSheet,
  Text,
  TextInput,
  View,
} from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import * as Haptics from 'expo-haptics';
import { colors } from '../theme/colors';
import { RemoteAction } from '../services/socket';

interface KeyboardSheetProps {
  visible: boolean;
  onClose: () => void;
  onSendText: (text: string) => void;
  onAction: (action: RemoteAction) => void;
}

export function KeyboardSheet({ visible, onClose, onSendText, onAction }: KeyboardSheetProps) {
  const [text, setText] = useState('');
  const inputRef = useRef<React.ComponentRef<typeof TextInput>>(null);

  useEffect(() => {
    if (visible) {
      const timer = setTimeout(() => {
        inputRef.current?.focus();
      }, 120);
      return () => clearTimeout(timer);
    } else {
      setText('');
    }
  }, [visible]);

  const handleSend = (pressEnterAfter: boolean) => {
    void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Light);
    if (text.length > 0) {
      onSendText(text);
      setText('');
    }
    if (pressEnterAfter) {
      setTimeout(() => onAction('enter'), 30);
    }
  };

  const triggerKey = (action: RemoteAction) => {
    void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Light);
    onAction(action);
  };

  return (
    <Modal visible={visible} transparent animationType="slide" onRequestClose={onClose}>
      <KeyboardAvoidingView
        style={styles.backdrop}
        behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
      >
        <Pressable style={styles.dismissArea} onPress={onClose} />

        <View style={styles.sheet}>
          <View style={styles.header}>
            <Text style={styles.title}>Type on PC</Text>
            <Pressable onPress={onClose} hitSlop={12} style={styles.closeBtn}>
              <Ionicons name="close" size={22} color={colors.textSecondary} />
            </Pressable>
          </View>

          <View style={styles.inputRow}>
            <TextInput
              ref={inputRef}
              autoFocus
              value={text}
              onChangeText={setText}
              placeholder="Movie title or search query..."
              placeholderTextColor={colors.textMuted}
              style={styles.input}
              returnKeyType="search"
              onSubmitEditing={() => handleSend(true)}
              autoCapitalize="none"
            />
            <Pressable
              onPress={() => handleSend(false)}
              disabled={text.length === 0}
              style={({ pressed }) => [
                styles.sendBtn,
                text.length === 0 && styles.sendBtnDisabled,
                pressed && styles.btnPressed,
              ]}
            >
              <Text style={styles.sendBtnText}>Type</Text>
            </Pressable>
            <Pressable
              onPress={() => handleSend(true)}
              style={({ pressed }) => [styles.sendEnterBtn, pressed && styles.btnPressed]}
            >
              <Ionicons name="return-down-back" size={18} color="#04131d" />
              <Text style={styles.sendEnterText}>Search</Text>
            </Pressable>
          </View>

          <View style={styles.quickRow}>
            <Pressable
              onPress={() => triggerKey('backspace')}
              style={({ pressed }) => [styles.quickKey, pressed && styles.btnPressed]}
            >
              <Ionicons name="backspace-outline" size={18} color={colors.textPrimary} />
              <Text style={styles.quickKeyText}>Backspace</Text>
            </Pressable>

            <Pressable
              onPress={() => triggerKey('space')}
              style={({ pressed }) => [styles.quickKey, pressed && styles.btnPressed]}
            >
              <Text style={styles.quickKeyText}>Space</Text>
            </Pressable>

            <Pressable
              onPress={() => triggerKey('enter')}
              style={({ pressed }) => [styles.quickKey, pressed && styles.btnPressed]}
            >
              <Ionicons name="return-down-back" size={18} color={colors.textPrimary} />
              <Text style={styles.quickKeyText}>Enter</Text>
            </Pressable>
          </View>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: {
    flex: 1,
    backgroundColor: 'rgba(0, 0, 0, 0.65)',
    justifyContent: 'flex-end',
  },
  dismissArea: {
    flex: 1,
  },
  sheet: {
    backgroundColor: colors.surface,
    borderTopLeftRadius: 24,
    borderTopRightRadius: 24,
    borderTopWidth: 1,
    borderColor: colors.border,
    paddingHorizontal: 16,
    paddingTop: 16,
    paddingBottom: 22,
    gap: 12,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
  },
  title: {
    color: colors.textPrimary,
    fontSize: 16,
    fontWeight: '700',
  },
  closeBtn: {
    padding: 4,
  },
  inputRow: {
    flexDirection: 'row',
    gap: 8,
    alignItems: 'center',
  },
  input: {
    flex: 1,
    height: 48,
    backgroundColor: colors.bg,
    borderWidth: 1,
    borderColor: colors.border,
    borderRadius: 14,
    paddingHorizontal: 14,
    color: colors.textPrimary,
    fontSize: 15,
  },
  sendBtn: {
    height: 48,
    paddingHorizontal: 14,
    backgroundColor: colors.surfaceElevated,
    borderWidth: 1,
    borderColor: colors.border,
    borderRadius: 14,
    justifyContent: 'center',
    alignItems: 'center',
  },
  sendBtnDisabled: {
    opacity: 0.45,
  },
  sendBtnText: {
    color: colors.textPrimary,
    fontWeight: '600',
    fontSize: 14,
  },
  sendEnterBtn: {
    height: 48,
    paddingHorizontal: 14,
    backgroundColor: colors.accent,
    borderRadius: 14,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
  },
  sendEnterText: {
    color: '#04131d',
    fontWeight: '700',
    fontSize: 14,
  },
  quickRow: {
    flexDirection: 'row',
    gap: 8,
  },
  quickKey: {
    flex: 1,
    height: 42,
    backgroundColor: colors.surfaceElevated,
    borderRadius: 12,
    borderWidth: 1,
    borderColor: colors.border,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
  },
  quickKeyText: {
    color: colors.textSecondary,
    fontSize: 13,
    fontWeight: '600',
  },
  btnPressed: {
    opacity: 0.75,
  },
});
