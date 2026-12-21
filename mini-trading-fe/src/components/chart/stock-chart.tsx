import { openBrowserAsync } from 'expo-web-browser';
import { useEffect, useRef, useState, type PropsWithChildren } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';

import StockChartDom, { type StockChartDomRef } from '@/components/chart/stock-chart-dom';
import { AppText } from '@/components/ui/app-text';
import { formatPrice } from '@/domain/format/format-price';
import type { Bar, HistoryPeriod } from '@/domain/history/history';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { StockChartData } from '@/hooks/chart/use-stock-chart';
import { color, radius, space } from '@/theme/tokens';

const TRADING_VIEW_URL = 'https://www.tradingview.com/';
/** The library's licence asks for this text and a link to the address above. */
const NOTICE = 'TradingView Lightweight Charts™ Copyright (c) 2025 TradingView, Inc.';

const CHART_THEME = {
  background: color.chartSurface,
  text: color.muted,
  grid: color.border,
  rising: color.positive,
  falling: color.negative,
};
// Constants, so that the chart's element stays the same when only a status changes.
const DOM_OPTIONS = {
  // Stay on @expo/dom-webview. react-native-webview installs the bridge with evaluateJavascript,
  // which on Android can run after the page script. The page then never mounts, and the chart
  // stays on its spinner. Expo's WebView exposes the bridge before the page starts.
  scrollEnabled: false,
  style: { backgroundColor: color.chartSurface },
};

const PERIOD_NAMES: Readonly<Record<HistoryPeriod, string>> = {
  '1D': '1 day',
  '1W': '1 week',
  '1M': '1 month',
  '3M': '3 months',
  '1Y': '1 year',
  '5Y': '5 years',
};

interface StockChartProps {
  readonly symbol: InstrumentSymbol;
  readonly period: HistoryPeriod;
  readonly chart: StockChartData;
}

async function openTradingView(): Promise<void> {
  await openBrowserAsync(TRADING_VIEW_URL);
}

/**
 * The canvas means nothing to a screen reader, so the loaded history is put into words. Live
 * changes are left out: the description would change several times a second.
 */
function describeChart(
  symbol: InstrumentSymbol,
  period: HistoryPeriod,
  bars: readonly Bar[] | undefined,
): string {
  const title = `${symbol} price chart, ${PERIOD_NAMES[period]}.`;
  if (bars === undefined) return title;
  const last = bars.at(-1);
  if (last === undefined) return `${title} No candles.`;
  const lowest = formatPrice(bars.reduce((value, { low }) => Math.min(value, low), Infinity));
  const highest = formatPrice(bars.reduce((value, { high }) => Math.max(value, high), -Infinity));
  return (
    `${title} ${bars.length} candles. ` +
    `Lowest ${lowest}, highest ${highest}, last close ${formatPrice(last.close)}.`
  );
}

/** The chart in its frame, with everything that can be said about it. The frame never resizes. */
export function StockChart({ symbol, period, chart }: StockChartProps) {
  const { bars, olderKey, loadOlder, attach } = chart;
  const dom = useRef<StockChartDomRef>(null);
  /** How often the chart reported ready. It reports again when its page was reloaded. */
  const [readyCount, setReadyCount] = useState(0);
  const [hasFailed, setHasFailed] = useState(false);
  const [edgeTime, setEdgeTime] = useState<number | null>(null);
  const atHistoryStart = edgeTime !== null && edgeTime === bars?.[0]?.time;

  useEffect(() => {
    if (readyCount === 0) return;
    return attach((batch) => dom.current?.apply(batch as never));
  }, [attach, readyCount]);

  async function handleNearHistoryStart(askedKey: string): Promise<boolean> {
    // The question crossed a bridge, so the answer may have changed since.
    if (askedKey !== olderKey) return false;
    loadOlder();
    return true;
  }

  async function handleRendererFailure(): Promise<void> {
    setHasFailed(true);
    setReadyCount(0);
  }

  return (
    <View testID="chart-area" style={styles.frame}>
      <View style={styles.chart}>
        <View
          accessible
          accessibilityRole="image"
          accessibilityLabel={describeChart(symbol, period, bars)}
          style={styles.chart}
        >
          {/* A failed chart is removed, so that trying again starts from a new page. */}
          {hasFailed ? null : (
            <StockChartDom
              ref={dom}
              theme={CHART_THEME}
              olderKey={olderKey}
              firstTime={bars?.[0]?.time ?? null}
              dom={DOM_OPTIONS}
              onReady={async () => setReadyCount((count) => count + 1)}
              onNearHistoryStart={handleNearHistoryStart}
              onHistoryEdge={async (time) => setEdgeTime(time)}
              onOpenAttribution={openTradingView}
              onRendererFailure={handleRendererFailure}
            />
          )}
        </View>
        <MainState
          chart={chart}
          isReady={readyCount > 0}
          onDrawAgain={hasFailed ? () => setHasFailed(false) : null}
        />
        {/* After the main state, which would cover them. */}
        <Statuses chart={chart} atHistoryStart={atHistoryStart} />
      </View>
      <Pressable accessibilityRole="link" onPress={() => void openTradingView()} hitSlop={space.sm}>
        <AppText variant="chartNotice" numberOfLines={1}>
          {NOTICE}
        </AppText>
      </Pressable>
    </View>
  );
}

interface StateProps {
  readonly chart: StockChartData;
}

/** Covers the chart while there is nothing to see on it. */
function MainState({
  chart,
  isReady,
  onDrawAgain,
}: StateProps & {
  readonly isReady: boolean;
  /** Null unless the chart failed to draw. */
  readonly onDrawAgain: (() => void) | null;
}) {
  if (chart.bars === undefined && chart.error !== null) {
    return (
      <Cover>
        <AppText variant="caption">Couldn&apos;t load the chart</AppText>
        <TextButton label="Try again" onPress={chart.reload} />
      </Cover>
    );
  }
  if (onDrawAgain !== null) {
    return (
      <Cover>
        <AppText variant="caption">The chart couldn&apos;t be drawn</AppText>
        <TextButton label="Try again" onPress={onDrawAgain} />
      </Cover>
    );
  }
  if (chart.bars === undefined || !isReady) {
    return (
      <Cover>
        <ActivityIndicator accessibilityLabel="Loading chart" color={color.muted} />
      </Cover>
    );
  }
  if (chart.bars.length > 0) return null;
  return (
    <Cover>
      <AppText variant="caption">
        {chart.hasOlder ? 'No prices in this period' : 'No price history'}
      </AppText>
      {chart.hasOlder && !chart.isLoadingOlder && chart.olderError === null ? (
        <TextButton label="Load older" onPress={chart.loadOlder} />
      ) : null}
    </Cover>
  );
}

/** The one most useful thing to say about live data, or null when all is well. */
function getLiveStatus({ connection, candles, recovery }: StockChartData['live']): string | null {
  if (candles === 'unavailable') return 'No live prices for this symbol';
  if (connection === 'connecting') return 'Connecting to live prices…';
  if (connection === 'interrupted') return 'Live updates paused';
  if (candles === 'refused') return 'Live candles unavailable';
  if (recovery === 'loading') return 'Catching up…';
  if (recovery === 'failed') return 'Some recent candles may be missing';
  return null;
}

/** Short lines over the corner of the chart. Each is about something else, so several can show. */
function Statuses({ chart, atHistoryStart }: StateProps & { atHistoryStart: boolean }) {
  const liveStatus = getLiveStatus(chart.live);
  return (
    <View style={styles.statuses}>
      {liveStatus !== null ? <Status text={liveStatus} /> : null}
      {chart.isLoadingOlder ? <Status text="Loading older prices…" /> : null}
      {chart.olderError !== null ? (
        <Status text="Couldn't load older prices">
          <TextButton label="Try again" onPress={chart.loadOlder} />
        </Status>
      ) : null}
      {atHistoryStart && !chart.hasOlder && !chart.isFetching && !chart.isLoadingOlder &&
      !chart.olderError && !chart.error ? <Status text="No older prices" /> : null}
    </View>
  );
}

function Cover({ children }: PropsWithChildren) {
  return <View style={styles.cover}>{children}</View>;
}

function Status({ text, children }: PropsWithChildren<{ readonly text: string }>) {
  return (
    <View style={styles.status} accessibilityLiveRegion="polite">
      <AppText variant="chartStatus">{text}</AppText>
      {children}
    </View>
  );
}

function TextButton({ label, onPress }: { readonly label: string; readonly onPress: () => void }) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} hitSlop={space.md}>
      <AppText variant="chartAction">{label}</AppText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  frame: {
    height: space.chartHeight,
    borderRadius: radius.card,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.chartSurface,
    // Cuts the web page at the rounded corners.
    overflow: 'hidden',
    paddingVertical: space.sm,
  },
  chart: { flex: 1 },
  cover: {
    ...StyleSheet.absoluteFill,
    alignItems: 'center',
    justifyContent: 'center',
    gap: space.sm,
    backgroundColor: color.chartSurface,
  },
  // Touches pass through to the chart, except on a button.
  statuses: {
    position: 'absolute',
    top: 0,
    left: space.sm,
    alignItems: 'flex-start',
    gap: space.xs,
    pointerEvents: 'box-none',
  },
  status: {
    flexDirection: 'row',
    gap: space.sm,
    paddingHorizontal: space.sm,
    paddingVertical: space.xxs,
    borderRadius: radius.pill,
    backgroundColor: color.card,
  },
});
