import React, { useCallback, useEffect, useRef } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { MaterialCommunityIcons } from '@expo/vector-icons';
import * as Haptics from 'expo-haptics';
import { colors } from '../theme/colors';
import { RemoteAction } from '../services/socket';

interface MediaDeckProps {
  showBrightness: boolean;
  onAction: (action: RemoteAction) => void;
  onOpenKeyboard: () => void;
}

interface ActionBtnProps {
  icon: keyof typeof MaterialCommunityIcons.glyphMap;
  label: string;
  onTrigger: () => void;
  primary?: boolean;
  compact?: boolean;
  repeatable?: boolean;
  repeatMs?: number;
}

function DeckButton({
  icon,
  label,
  onTrigger,
  primary = false,
  compact = false,
  repeatable = false,
  repeatMs = 115,
}: ActionBtnProps) {
  const holdTimeout = useRef<ReturnType<typeof setTimeout> | null>(null);
  const repeatInterval = useRef<ReturnType<typeof setInterval> | null>(null);

  const stopRepeat = useCallback(() => {
    if (holdTimeout.current) {
      clearTimeout(holdTimeout.current);
      holdTimeout.current = null;
    }
    if (repeatInterval.current) {
      clearInterval(repeatInterval.current);
      repeatInterval.current = null;
    }
  }, []);

  useEffect(() => stopRepeat, [stopRepeat]);

  const handlePressIn = () => {
    void Haptics.impactAsync(
      primary ? Haptics.ImpactFeedbackStyle.Medium : Haptics.ImpactFeedbackStyle.Light
    );
    onTrigger();

    if (repeatable) {
      stopRepeat();
      holdTimeout.current = setTimeout(() => {
        repeatInterval.current = setInterval(() => {
          void Haptics.selectionAsync();
          onTrigger();
        }, repeatMs);
      }, 320);
    }
  };

  return (
    <Pressable
      onPressIn={handlePressIn}
      onPressOut={stopRepeat}
      style={({ pressed }) => [
        styles.btn,
        compact && styles.btnCompact,
        primary && styles.btnPrimary,
        pressed && (primary ? styles.btnPrimaryPressed : styles.btnPressed),
      ]}
    >
      <MaterialCommunityIcons
        name={icon}
        size={primary ? 27 : compact ? 20 : 22}
        color={primary ? colors.accent : colors.textPrimary}
      />
      <Text
        style={[
          styles.btnLabel,
          compact && styles.btnLabelCompact,
          primary && styles.btnLabelPrimary,
        ]}
        numberOfLines={1}
      >
        {label}
      </Text>
    </Pressable>
  );
}

export function MediaDeck({ showBrightness, onAction, onOpenKeyboard }: MediaDeckProps) {
  return (
    <View style={styles.container}>
      {/* Row 1: Skip Back, Play/Pause, Skip Forward */}
      <View style={styles.row}>
        <DeckButton
          icon="rewind"
          label="Skip -"
          repeatable
          onTrigger={() => onAction('skip_back')}
        />
        <DeckButton
          icon="play-pause"
          label="Play / Pause"
          primary
          onTrigger={() => onAction('play_pause')}
        />
        <DeckButton
          icon="fast-forward"
          label="Skip +"
          repeatable
          onTrigger={() => onAction('skip_fwd')}
        />
      </View>

      {/* Row 2: Volume Down, Mute, Volume Up */}
      <View style={styles.row}>
        <DeckButton
          icon="volume-minus"
          label="Vol -"
          repeatable
          onTrigger={() => onAction('vol_down')}
        />
        <DeckButton
          icon="volume-off"
          label="Mute"
          onTrigger={() => onAction('mute')}
        />
        <DeckButton
          icon="volume-plus"
          label="Vol +"
          repeatable
          onTrigger={() => onAction('vol_up')}
        />
      </View>

      {/* Row 3: Screen & Input (Brightness shown automatically on laptops) */}
      <View style={styles.row}>
        {showBrightness && (
          <>
            <DeckButton
              icon="brightness-5"
              label="Bright -"
              compact
              repeatable
              repeatMs={150}
              onTrigger={() => onAction('brightness_down')}
            />
            <DeckButton
              icon="brightness-7"
              label="Bright +"
              compact
              repeatable
              repeatMs={150}
              onTrigger={() => onAction('brightness_up')}
            />
          </>
        )}
        <DeckButton
          icon="fullscreen"
          label="Fullscreen"
          compact={showBrightness}
          onTrigger={() => onAction('fullscreen')}
        />
        <DeckButton
          icon="keyboard-outline"
          label="Keyboard"
          compact={showBrightness}
          onTrigger={onOpenKeyboard}
        />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    paddingHorizontal: 14,
    paddingBottom: 14,
    gap: 9,
  },
  row: {
    flexDirection: 'row',
    gap: 9,
  },
  btn: {
    flex: 1,
    height: 58,
    backgroundColor: colors.surfaceElevated,
    borderRadius: 17,
    borderWidth: 1,
    borderColor: colors.border,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 3,
    paddingHorizontal: 4,
  },
  btnCompact: {
    height: 52,
    borderRadius: 15,
  },
  btnPrimary: {
    flex: 1.35,
    backgroundColor: colors.accentDim,
    borderColor: 'rgba(56, 189, 248, 0.35)',
  },
  btnPressed: {
    backgroundColor: colors.surfacePressed,
    transform: [{ scale: 0.97 }],
  },
  btnPrimaryPressed: {
    backgroundColor: 'rgba(56, 189, 248, 0.25)',
    transform: [{ scale: 0.97 }],
  },
  btnLabel: {
    color: colors.textSecondary,
    fontSize: 11,
    fontWeight: '600',
  },
  btnLabelCompact: {
    fontSize: 10,
  },
  btnLabelPrimary: {
    color: colors.accent,
    fontWeight: '700',
  },
});
