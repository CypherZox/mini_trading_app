import type { PropsWithChildren } from 'react';
import { ScrollView, StyleSheet, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { color, space } from '@/theme/tokens';

export function Screen({ children }: PropsWithChildren) {
  return (
    <SafeAreaView style={styles.safe} edges={['left', 'right']}>
      <ScrollView contentContainerStyle={styles.content} style={styles.scroll}>
        <View style={styles.inner}>{children}</View>
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.canvas },
  scroll: { flex: 1, backgroundColor: color.screen },
  content: { flexGrow: 1, alignItems: 'center' },
  inner: {
    width: '100%',
    maxWidth: 390,
    minHeight: '100%',
    backgroundColor: color.screen,
    paddingHorizontal: space.xl,
    paddingBottom: space.screenBottom,
    gap: space.xxl,
  },
});
