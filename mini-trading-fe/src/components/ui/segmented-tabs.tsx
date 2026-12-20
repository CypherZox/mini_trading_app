import { Pressable, StyleSheet, View } from 'react-native';

import { AppText } from '@/components/ui/app-text';
import { color, radius, space } from '@/theme/tokens';

export interface SegmentedTab<T extends string> {
  readonly id: T;
  readonly label: string;
}

interface SegmentedTabsProps<T extends string> {
  readonly tabs: readonly SegmentedTab<T>[];
  readonly selected: T;
  readonly onSelect: (id: T) => void;
}

export function SegmentedTabs<T extends string>({
  tabs,
  selected,
  onSelect,
}: SegmentedTabsProps<T>) {
  return (
    <View style={styles.row}>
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
            <AppText variant={isSelected ? 'tabSelected' : 'tab'}>{tab.label}</AppText>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: space.sm },
  tab: {
    paddingHorizontal: space.xl,
    paddingVertical: 10,
    borderRadius: radius.pill,
  },
  selected: { backgroundColor: color.tabSelected },
});
