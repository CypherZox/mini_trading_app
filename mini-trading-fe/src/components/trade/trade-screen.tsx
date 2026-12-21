import { useCallback, useMemo, useState } from 'react';
import { FlatList, Pressable, StyleSheet, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { AppText } from '@/components/ui/app-text';
import { InstrumentRow } from '@/components/ui/instrument-row';
import { ListCardRow } from '@/components/ui/list-card';
import { SegmentedTabs } from '@/components/ui/segmented-tabs';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useInstruments } from '@/hooks/instruments/use-instruments';
import { QuoteScopeBoundary } from '@/providers/quote-scope-boundary';
import { useWatchlistSymbols } from '@/hooks/watchlist/use-watchlist-symbols';
import { color, space } from '@/theme/tokens';

const TABS = [
  { id: 'most_active', label: 'Most active' },
  { id: 'watchlist', label: 'Watchlist' },
] as const;

type TradeTab = (typeof TABS)[number]['id'];
const ROW_VIEWABILITY = { itemVisiblePercentThreshold: 50 };

interface Row {
  readonly symbol: InstrumentSymbol;
  readonly volume?: number;
}

interface TradeScreenProps {
  /** Called with the symbol of the row that was tapped. */
  readonly onOpen?: (symbol: InstrumentSymbol) => void;
  /** False while another page covers this one, so its rows stop asking for prices. */
  readonly isFocused?: boolean;
}

export function TradeScreen({ onOpen, isFocused = true }: TradeScreenProps) {
  const [tab, setTab] = useState<TradeTab>('most_active');
  const [visibleSymbols, setVisibleSymbols] = useState<ReadonlySet<InstrumentSymbol>>(
    () => new Set(),
  );
  const instruments = useInstruments();
  const watchlist = useWatchlistSymbols();

  const rankedRows = useMemo<readonly Row[]>(
    () =>
      (instruments.data?.items ?? [])
        .filter((item) => item.section === 'most_active')
        .map((item) => ({ symbol: item.symbol, volume: item.mostActive?.volume })),
    [instruments.data],
  );
  const watchedRows = useMemo<readonly Row[]>(
    () => (watchlist.data ?? []).map((symbol) => ({ symbol })),
    [watchlist.data],
  );

  const isMostActive = tab === 'most_active';
  const source = isMostActive ? instruments : watchlist;
  const rows = source.error === null && !source.isPending ? (isMostActive ? rankedRows : watchedRows) : [];
  const emptyText = isMostActive
    ? instruments.data?.warnings.includes('most_active_unavailable') === true
      ? 'Most active is unavailable.'
      : 'No most active symbols.'
    : 'No saved symbols.';

  const onViewableItemsChanged = useCallback(
    ({ viewableItems }: { viewableItems: { item: Row }[] }) => {
      const next = new Set(viewableItems.map(({ item }) => item.symbol));
      setVisibleSymbols((current) =>
        current.size === next.size && [...next].every((symbol) => current.has(symbol))
          ? current
          : next,
      );
    },
    [],
  );

  return (
    <QuoteScopeBoundary>
      <SafeAreaView style={styles.safe} edges={['left', 'right']}>
        {/* The list renders ahead for a smooth first scroll. Only viewable rows subscribe, so
            the pinned initial rows do not use the backend's 15-symbol stream limit offscreen. */}
        <FlatList
          testID="trade-list"
          style={styles.scroll}
          contentContainerStyle={styles.content}
          data={rows}
          keyExtractor={(row) => row.symbol}
          renderItem={({ item, index }) => (
            <ListCardRow isFirst={index === 0} isLast={index === rows.length - 1}>
              <InstrumentRow
                symbol={item.symbol}
                volume={item.volume}
                onOpen={onOpen}
                isLive={isFocused && visibleSymbols.has(item.symbol)}
              />
            </ListCardRow>
          )}
          extraData={isFocused}
          initialNumToRender={10}
          windowSize={2}
          onViewableItemsChanged={onViewableItemsChanged}
          viewabilityConfig={ROW_VIEWABILITY}
          ListHeaderComponent={
            <View style={styles.header}>
              <AppText variant="title" style={styles.title}>
                Trade
              </AppText>
              <SegmentedTabs tabs={TABS} selected={tab} onSelect={setTab} />
              <ListHeading
                isMostActive={isMostActive}
                showCount={source.error === null && !source.isPending}
                count={rows.length}
              />
            </View>
          }
          ListEmptyComponent={
            <ListStatus
              isLoading={source.isPending}
              error={source.error}
              empty={emptyText}
              onRetry={() => void source.refetch()}
            />
          }
        />
      </SafeAreaView>
    </QuoteScopeBoundary>
  );
}

function ListHeading({
  isMostActive,
  showCount,
  count,
}: {
  readonly isMostActive: boolean;
  readonly showCount: boolean;
  readonly count: number;
}) {
  if (isMostActive) {
    return (
      <View style={styles.heading}>
        <AppText variant="section">Most active today</AppText>
        <AppText variant="caption" style={styles.byVolume}>
          By volume
        </AppText>
      </View>
    );
  }
  return showCount ? <AppText variant="section">{`My watchlist · ${count}`}</AppText> : null;
}

function ListStatus({
  isLoading,
  error,
  empty,
  onRetry,
}: {
  readonly isLoading: boolean;
  readonly error: Error | null;
  readonly empty: string;
  readonly onRetry: () => void;
}) {
  if (isLoading) return <AppText variant="caption">Loading…</AppText>;
  if (error !== null) {
    return (
      <Pressable onPress={onRetry} accessibilityRole="button">
        <AppText variant="caption">Could not load the list. Try again.</AppText>
      </Pressable>
    );
  }
  return <AppText variant="caption">{empty}</AppText>;
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.canvas },
  scroll: { flex: 1, backgroundColor: color.screen },
  content: {
    flexGrow: 1,
    width: '100%',
    maxWidth: 390,
    alignSelf: 'center',
    backgroundColor: color.screen,
    paddingHorizontal: space.xl,
    paddingBottom: space.screenBottom,
  },
  header: { gap: space.xxl, paddingBottom: space.md },
  title: { textAlign: 'center', width: '100%', paddingTop: space.tradeTop },
  heading: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'flex-start' },
  byVolume: { paddingTop: 3 },
});
