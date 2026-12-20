import { Image } from 'expo-image';
import { Pressable, StyleSheet } from 'react-native';

import { color, radius, space } from '@/theme/tokens';

interface IconButtonProps {
  readonly icon: number;
  readonly label: string;
  readonly onPress: () => void;
  readonly disabled?: boolean;
}

/** The round 44 px control from the detail header. The label is what a screen reader says. */
export function IconButton({ icon, label, onPress, disabled = false }: IconButtonProps) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      disabled={disabled}
      onPress={onPress}
      style={styles.button}
    >
      <Image source={icon} style={styles.icon} contentFit="contain" />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: {
    width: space.iconButton,
    height: space.iconButton,
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.card,
    alignItems: 'center',
    justifyContent: 'center',
  },
  icon: { width: 20, height: 20 },
});
