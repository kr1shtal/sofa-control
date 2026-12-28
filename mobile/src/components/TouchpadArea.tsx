import React, { useMemo, useRef, useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { Gesture, GestureDetector } from 'react-native-gesture-handler';
import * as Haptics from 'expo-haptics';
import { colors } from '../theme/colors';

interface TouchpadAreaProps {
  connected: boolean;
  onMove: (dx: number, dy: number) => void;
  onScroll: (dy: number) => void;
  onLeftClick: () => void;
  onRightClick: () => void;
}

export function TouchpadArea({
  connected,
  onMove,
  onScroll,
  onLeftClick,
  onRightClick,
}: TouchpadAreaProps) {
  const [touchActive, setTouchActive] = useState(false);
  const lastPan = useRef({ x: 0, y: 0 });
  const lastScrollY = useRef(0);

  const composedGesture = useMemo(() => {
    const oneFingerPan = Gesture.Pan()
      .minPointers(1)
      .maxPointers(1)
      .minDistance(4)
      .runOnJS(true)
      .onBegin(() => {
        lastPan.current = { x: 0, y: 0 };
        setTouchActive(true);
      })
      .onUpdate((e) => {
        const dx = e.translationX - lastPan.current.x;
        const dy = e.translationY - lastPan.current.y;
        lastPan.current.x = e.translationX;
        lastPan.current.y = e.translationY;
        onMove(dx, dy);
      })
      .onFinalize(() => {
        setTouchActive(false);
      });

    const twoFingerScroll = Gesture.Pan()
      .minPointers(2)
      .maxPointers(2)
      .minDistance(4)
      .runOnJS(true)
      .onBegin(() => {
        lastScrollY.current = 0;
        setTouchActive(true);
      })
      .onUpdate((e) => {
        const dy = e.translationY - lastScrollY.current;
        lastScrollY.current = e.translationY;
        onScroll(dy);
      })
      .onFinalize(() => {
        setTouchActive(false);
      });

    const twoFingerTap = Gesture.Tap()
      .minPointers(2)
      .maxDuration(280)
      .maxDistance(24)
      .runOnJS(true)
      .onEnd((_e, success) => {
        if (success) {
          void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Medium);
          onRightClick();
        }
      });

    const singleTap = Gesture.Tap()
      .minPointers(1)
      .maxDuration(220)
      .maxDistance(10)
      .runOnJS(true)
      .onEnd((_e, success) => {
        if (success) {
          void Haptics.impactAsync(Haptics.ImpactFeedbackStyle.Light);
          onLeftClick();
        }
      });

    return Gesture.Race(
      twoFingerScroll,
      oneFingerPan,
      Gesture.Exclusive(twoFingerTap, singleTap)
    );
  }, [onMove, onScroll, onLeftClick, onRightClick]);

  return (
    <GestureDetector gesture={composedGesture}>
      <View
        style={[
          styles.pad,
          touchActive && connected && styles.padActive,
          !connected && styles.padOffline,
        ]}
      >
        <View style={styles.centerWatermark} pointerEvents="none">
          <View style={styles.crosshairDot} />
          <Text style={styles.hintTitle}>TOUCHPAD</Text>
          <Text style={styles.hintSub}>
            Drag to move  •  Tap = Left click  •  2-finger tap = Right click
          </Text>
          <Text style={styles.hintSub}>2-finger drag = Scroll</Text>
        </View>
      </View>
    </GestureDetector>
  );
}

const styles = StyleSheet.create({
  pad: {
    flex: 1,
    backgroundColor: colors.surface,
    borderRadius: 24,
    borderWidth: 1,
    borderColor: colors.border,
    marginHorizontal: 14,
    marginTop: 10,
    marginBottom: 12,
    justifyContent: 'center',
    alignItems: 'center',
    overflow: 'hidden',
  },
  padActive: {
    borderColor: 'rgba(56, 189, 248, 0.45)',
    backgroundColor: '#12121a',
  },
  padOffline: {
    opacity: 0.65,
  },
  centerWatermark: {
    alignItems: 'center',
    paddingHorizontal: 24,
  },
  crosshairDot: {
    width: 6,
    height: 6,
    borderRadius: 3,
    backgroundColor: colors.textMuted,
    marginBottom: 10,
    opacity: 0.5,
  },
  hintTitle: {
    color: colors.textMuted,
    fontSize: 12,
    fontWeight: '700',
    letterSpacing: 3,
    marginBottom: 6,
  },
  hintSub: {
    color: colors.textMuted,
    fontSize: 11,
    textAlign: 'center',
    lineHeight: 17,
    opacity: 0.85,
  },
});
