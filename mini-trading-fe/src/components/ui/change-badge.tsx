import { StyleSheet, View } from 'react-native';

import { AppText } from '@/components/ui/app-text';
import { formatPercent } from '@/domain/format/format-percent';
import { color, radius, space } from '@/theme/tokens';

interface ChangeBadgeProps {
  readonly percentage: number;
}

export function ChangeBadge({ percentage }: ChangeBadgeProps) {
  const tone = percentage < 0 ? 'negative' : 'positive';
  return (
    <View style={[styles.badge, tone === 'negative' ? styles.negative : styles.positive]}>
      <AppText variant="change" style={tone === 'negative' ? styles.negativeText : styles.positiveText}>
        {formatPercent(percentage)}
      </AppText>
    </View>
  );
}

const styles = StyleSheet.create({
  badge: {
    paddingHorizontal: space.sm,
    paddingVertical: space.xxs,
    borderRadius: radius.pill,
  },
  positive: { backgroundColor: color.positiveFill },
  negative: { backgroundColor: color.negativeFill },
  positiveText: { color: color.positive },
  negativeText: { color: color.negative },
});
