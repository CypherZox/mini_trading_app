import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import detailBack from '@/assets/images/detail-back.svg';
import detailStarFilled from '@/assets/images/detail-star-filled.svg';
import detailStarOutline from '@/assets/images/detail-star-outline.svg';
import { AppText } from '@/components/ui/app-text';
import { IconButton } from '@/components/ui/icon-button';
import { PeriodTabs } from '@/components/ui/period-tabs';
import { Screen } from '@/components/ui/screen';
import { StatGrid, type Stat } from '@/components/ui/stat-grid';
import { formatChange } from '@/domain/format/format-change';
import { formatPrice } from '@/domain/format/format-price';
import { formatVolume } from '@/domain/format/format-volume';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useInstrument } from '@/hooks/instruments/use-instrument';
import { useLiveQuote } from '@/hooks/streaming/use-live-quote';
import { usePriceChange } from '@/hooks/streaming/use-price-change';
import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { useAddToWatchlist } from '@/hooks/watchlist/use-add-to-watchlist';
import { useIsWatchlisted } from '@/hooks/watchlist/use-is-watchlisted';
import { useRemoveFromWatchlist } from '@/hooks/watchlist/use-remove-from-watchlist';
import { QuoteScopeBoundary } from '@/providers/quote-scope-boundary';
import { color, radius, space } from '@/theme/tokens';

const PERIODS = [
  { id: '5m', label: '5m' },
  { id: '15m', label: '15m' },
  { id: '1H', label: '1H' },
  { id: '4H', label: '4H' },
  { id: '1D', label: '1D' },
  { id: '1W', label: '1W' },
] as const;

type Period = (typeof PERIODS)[number]['id'];

/** Shown where the backend has no value yet. */
const NO_VALUE = '–';

interface StockDetailScreenProps {
  readonly symbol: InstrumentSymbol;
  readonly onBack: () => void;
}

export function StockDetailScreen(props: StockDetailScreenProps) {
  return (
    <QuoteScopeBoundary>
      <StockDetail {...props} />
    </QuoteScopeBoundary>
  );
}

function StockDetail({ symbol, onBack }: StockDetailScreenProps) {
  const [period, setPeriod] = useState<Period>('15m');
  const { quote } = useLiveQuote(symbol);
  const change = usePriceChange(symbol);
  const instrument = useInstrument(symbol);

  // Live while the page is open. One symbol, released when the page unmounts.
  useQuoteSubscriptions([symbol], true);

  const volume = instrument.data?.mostActive?.volume;
  // Open, Day high, Day low and Market cap are not in any backend contract yet.
  const stats: readonly Stat[] = [
    { label: 'Open', value: NO_VALUE },
    { label: 'Day high', value: NO_VALUE },
    { label: 'Day low', value: NO_VALUE },
    {
      label: 'Prev. close',
      value: quote?.previousClose == null ? NO_VALUE : formatPrice(quote.previousClose),
    },
    { label: 'Volume', value: volume === undefined ? NO_VALUE : formatVolume(volume) },
    { label: 'Market cap', value: NO_VALUE },
  ];

  const isNegative = change.absolute !== null && change.absolute < 0;

  return (
    <Screen>
      <View style={styles.page}>
        <View style={styles.header}>
          <IconButton icon={detailBack} label="Back" onPress={onBack} />
          <AppText variant="detailSymbol">{symbol}</AppText>
          <WatchlistButton symbol={symbol} />
        </View>

        <View style={styles.priceBlock}>
          <AppText variant="detailPrice">
            {quote === null ? NO_VALUE : formatPrice(quote.price)}
          </AppText>
          {change.absolute === null ? null : (
            <View style={styles.changeLine}>
              <View style={[styles.pill, isNegative ? styles.negativeFill : styles.positiveFill]}>
                <AppText
                  variant="detailChange"
                  style={{ color: isNegative ? color.negative : color.positive }}
                >
                  {formatChange(change.absolute, change.percentage)}
                </AppText>
              </View>
              <AppText variant="detailCaption">Today</AppText>
            </View>
          )}
        </View>

        <View style={styles.chartBlock}>
          <PeriodTabs tabs={PERIODS} selected={period} onSelect={setPeriod} />
          {/* Left empty on purpose. The frame keeps the design's size. */}
          <View testID="chart-area" style={styles.chart} />
        </View>

        <StatGrid stats={stats} />
      </View>
    </Screen>
  );
}

function WatchlistButton({ symbol }: { readonly symbol: InstrumentSymbol }) {
  const isWatchlisted = useIsWatchlisted(symbol);
  const add = useAddToWatchlist();
  const remove = useRemoveFromWatchlist();

  return (
    <IconButton
      icon={isWatchlisted === true ? detailStarFilled : detailStarOutline}
      label={isWatchlisted === true ? 'Remove from watchlist' : 'Add to watchlist'}
      // Membership is unknown until the list loads, so a tap could do the wrong thing.
      disabled={isWatchlisted === undefined}
      onPress={() => (isWatchlisted === true ? remove.mutate(symbol) : add.mutate(symbol))}
    />
  );
}

/** For a route whose symbol isn't in the backend's format. */
export function SymbolNotFound({ onBack }: { readonly onBack: () => void }) {
  return (
    <Screen>
      <View style={styles.page}>
        <View style={styles.header}>
          <IconButton icon={detailBack} label="Back" onPress={onBack} />
        </View>
        <AppText variant="section">Symbol not found</AppText>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  page: { gap: space.detailGap, paddingTop: space.detailTop },
  header: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  priceBlock: { gap: 6 },
  changeLine: { flexDirection: 'row', alignItems: 'center', gap: space.sm },
  pill: { paddingHorizontal: space.sm, paddingVertical: space.xxs, borderRadius: radius.pill },
  positiveFill: { backgroundColor: color.positiveFill },
  negativeFill: { backgroundColor: color.negativeFill },
  chartBlock: { gap: space.md },
  chart: {
    height: space.chartHeight,
    borderRadius: radius.card,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.chartSurface,
  },
});
