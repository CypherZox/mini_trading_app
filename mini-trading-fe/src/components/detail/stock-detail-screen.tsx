import { useState } from 'react';
import { StyleSheet, View } from 'react-native';

import detailBack from '@/assets/images/detail-back.svg';
import detailStarFilled from '@/assets/images/detail-star-filled.svg';
import detailStarOutline from '@/assets/images/detail-star-outline.svg';
import { StockChart } from '@/components/chart/stock-chart';
import { AppText } from '@/components/ui/app-text';
import { IconButton } from '@/components/ui/icon-button';
import { PeriodTabs, type PeriodTab } from '@/components/ui/period-tabs';
import { Screen } from '@/components/ui/screen';
import { StatGrid, type Stat } from '@/components/ui/stat-grid';
import { formatChange } from '@/domain/format/format-change';
import { formatPrice } from '@/domain/format/format-price';
import { formatVolume } from '@/domain/format/format-volume';
import type { HistoryPeriod } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useStockChart } from '@/hooks/chart/use-stock-chart';
import { useInstrument } from '@/hooks/instruments/use-instrument';
import { useLiveQuote } from '@/hooks/streaming/use-live-quote';
import { usePriceChange } from '@/hooks/streaming/use-price-change';
import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { useAddToWatchlist } from '@/hooks/watchlist/use-add-to-watchlist';
import { useIsWatchlisted } from '@/hooks/watchlist/use-is-watchlisted';
import { useRemoveFromWatchlist } from '@/hooks/watchlist/use-remove-from-watchlist';
import { QuoteScopeBoundary } from '@/providers/quote-scope-boundary';
import type { StreamChannel } from '@/streaming/protocol/messages';
import { color, radius, space } from '@/theme/tokens';

const PERIODS: readonly PeriodTab<HistoryPeriod>[] = [
  { id: '1D', label: '1D' },
  { id: '1W', label: '1W' },
  { id: '1M', label: '1M' },
  { id: '3M', label: '3M' },
  { id: '1Y', label: '1Y' },
  { id: '5Y', label: '5Y' },
];

// Outside the component, so that it stays the same array. Lists ask for prices only.
const DETAIL_CHANNELS: readonly StreamChannel[] = ['prices', 'quotes', 'bars'];

/** Shown where the backend has no value yet. */
const NO_VALUE = '–';

interface StockDetailScreenProps {
  readonly symbol: InstrumentSymbol;
  readonly onBack: () => void;
  /** False while another page covers this one. Live data is released then. */
  readonly isFocused: boolean;
}

export function StockDetailScreen(props: StockDetailScreenProps) {
  return (
    <QuoteScopeBoundary>
      <StockDetail {...props} />
    </QuoteScopeBoundary>
  );
}

function StockDetail({ symbol, onBack, isFocused }: StockDetailScreenProps) {
  const { quote } = useLiveQuote(symbol);
  const change = usePriceChange(symbol);
  const instrument = useInstrument(symbol);

  useQuoteSubscriptions([symbol], isFocused, DETAIL_CHANNELS);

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

        <ChartBlock symbol={symbol} isFocused={isFocused} />

        <StatGrid stats={stats} />
      </View>
    </Screen>
  );
}

/** Apart from the header, so that a new price doesn't render the chart. */
function ChartBlock({ symbol, isFocused }: Pick<StockDetailScreenProps, 'symbol' | 'isFocused'>) {
  const [period, setPeriod] = useState<HistoryPeriod>('1D');
  const chart = useStockChart(symbol, period, isFocused);
  return (
    <View style={styles.chartBlock}>
      <PeriodTabs tabs={PERIODS} selected={period} onSelect={setPeriod} />
      <StockChart symbol={symbol} period={period} chart={chart} />
    </View>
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
});
