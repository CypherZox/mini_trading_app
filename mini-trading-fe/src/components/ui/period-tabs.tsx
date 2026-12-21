import { Pressable, StyleSheet, View } from 'react-native';

import { AppText } from '@/components/ui/app-text';
import { color, radius, space } from '@/theme/tokens';

export interface PeriodTab<T extends string> {
  readonly id: T;
  readonly label: string;
}

interface PeriodTabsProps<T extends string> {
  readonly tabs: readonly PeriodTab<T>[];
  readonly selected: T;
  readonly onSelect: (id: T) => void;
}

/** Equal-width pills that fill the row. `SegmentedTabs` is the other style: it hugs its text. */
export function PeriodTabs<T extends string>({ tabs, selected, onSelect }: PeriodTabsProps<T>) {
  return (
    <View style={styles.row} accessibilityRole="tablist">
      {tabs.map((tab) => {
        const isSelected = tab.id === selected;
        return (
          <Pressable
            key={tab.id}
            accessibilityRole="tab"
            accessibilityState={{ selected: isSelected }}
            onPress={() => onSelect(tab.id)}
            style={[styles.tab, isSelected && styles.selected]}
          >
            <AppText variant={isSelected ? 'periodSelected' : 'period'}>{tab.label}</AppText>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: space.xs, height: 36 },
  tab: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 6,
    borderRadius: radius.pill,
  },
  selected: { backgroundColor: color.periodSelected },
});
