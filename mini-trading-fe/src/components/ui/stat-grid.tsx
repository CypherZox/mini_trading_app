import { StyleSheet, View } from 'react-native';

import { AppText } from '@/components/ui/app-text';
import { color, radius, space } from '@/theme/tokens';

export interface Stat {
  readonly label: string;
  readonly value: string;
}

interface StatGridProps {
  readonly stats: readonly Stat[];
}

const COLUMNS = 3;

/** The stats card: labels over values, three to a row. */
export function StatGrid({ stats }: StatGridProps) {
  const rows: Stat[][] = [];
  for (let index = 0; index < stats.length; index += COLUMNS) {
    rows.push(stats.slice(index, index + COLUMNS));
  }
  return (
    <View style={styles.card}>
      {rows.map((row) => (
        <View key={row[0]?.label} style={styles.row}>
          {row.map((stat) => (
            <View key={stat.label} style={styles.cell}>
              <AppText variant="statLabel">{stat.label}</AppText>
              <AppText variant="statValue">{stat.value}</AppText>
            </View>
          ))}
        </View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: space.md,
    paddingHorizontal: space.lg,
    paddingVertical: 15,
    borderRadius: radius.card,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.card,
  },
  row: { flexDirection: 'row', gap: space.md },
  // `flex: 1` shares the row equally, as the design's three 98 px columns do.
  cell: { flex: 1, gap: space.xxs },
});
