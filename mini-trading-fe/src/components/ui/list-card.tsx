import type { PropsWithChildren } from 'react';
import { StyleSheet, View } from 'react-native';

import { color, radius } from '@/theme/tokens';

interface ListCardRowProps extends PropsWithChildren {
  readonly isFirst: boolean;
  readonly isLast: boolean;
}

/**
 * One row of a card that is split across a virtualized list. A list only mounts the rows near the
 * screen, so the card can't be one parent view: each row draws its own slice of the border, the
 * rounded corners on the first and last, and the divider above every row after the first.
 */
export function ListCardRow({ isFirst, isLast, children }: ListCardRowProps) {
  return (
    <View
      style={[
        styles.row,
        isFirst && styles.first,
        isLast && styles.last,
      ]}
    >
      {children}
    </View>
  );
}

const styles = StyleSheet.create({
  row: {
    backgroundColor: color.card,
    borderColor: color.border,
    borderLeftWidth: 1,
    borderRightWidth: 1,
    // The divider, or the card's top edge on the first row.
    borderTopWidth: 1,
    overflow: 'hidden',
  },
  first: { borderTopLeftRadius: radius.card, borderTopRightRadius: radius.card },
  last: {
    borderBottomWidth: 1,
    borderBottomLeftRadius: radius.card,
    borderBottomRightRadius: radius.card,
  },
});
