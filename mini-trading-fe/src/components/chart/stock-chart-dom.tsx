'use dom';

import type { DOMImperativeFactory, DOMProps } from 'expo/dom';
import { IS_DOM, useDOMImperativeHandle } from 'expo/dom';
import { CandlestickSeries, createChart } from 'lightweight-charts';
import { useEffect, useEffectEvent, useRef, type Ref } from 'react';

import { createChartRenderer, type ChartRenderer } from '@/components/chart/chart-renderer';
import type { ChartBatch } from '@/domain/chart/chart-batch';

export interface StockChartDomRef extends DOMImperativeFactory {
  /** Takes a `ChartBatch`. Expo types what crosses to the page only as JSON. */
  apply: (batch: Parameters<DOMImperativeFactory[string]>[0]) => void;
}

export type ChartTheme = {
  readonly background: string;
  readonly text: string;
  readonly grid: string;
  readonly rising: string;
  readonly falling: string;
};

export interface StockChartDomProps {
  readonly ref: Ref<StockChartDomRef>;
  readonly theme: ChartTheme;
  /** Names the older page that the chart may ask for. Null when there is none. */
  readonly olderKey: string | null;
  /** The oldest candle that this page comes before. */
  readonly firstTime: number | null;
  /**
   * The chart exists and is empty. It happens again when the page was reloaded, so the receiver
   * sends everything from the beginning.
   */
  readonly onReady: () => Promise<void>;
  readonly onNearHistoryStart: (olderKey: string) => Promise<boolean>;
  readonly onHistoryEdge: (firstTime: number | null) => Promise<void>;
  readonly onOpenAttribution: () => Promise<void>;
  readonly onRendererFailure: () => Promise<void>;
  readonly dom?: DOMProps;
}

function openChart(container: HTMLElement, theme: ChartTheme) {
  const chart = createChart(container, {
    autoSize: true,
    layout: {
      background: { color: theme.background },
      textColor: theme.text,
      fontSize: 11,
      attributionLogo: true,
    },
    grid: { vertLines: { color: theme.grid }, horzLines: { color: theme.grid } },
    rightPriceScale: { borderVisible: false },
    timeScale: { borderVisible: false, secondsVisible: false },
    // Vertical drags scroll the page around the chart.
    handleScroll: { vertTouchDrag: false },
  });
  const series = chart.addSeries(CandlestickSeries, {
    upColor: theme.rising,
    borderUpColor: theme.rising,
    wickUpColor: theme.rising,
    downColor: theme.falling,
    borderDownColor: theme.falling,
    wickDownColor: theme.falling,
  });
  return { chart, series };
}

/** Calls back once, when the element has a size. The returned function stops waiting. */
function whenSized(element: HTMLElement, callback: () => void): () => void {
  const hasSize = () => element.clientWidth > 0 && element.clientHeight > 0;
  if (hasSize()) {
    callback();
    return () => {};
  }
  const observer = new ResizeObserver(() => {
    if (!hasSize()) return;
    observer.disconnect();
    callback();
  });
  observer.observe(element);
  return () => observer.disconnect();
}

/**
 * The page that holds the chart: a WebView on iOS and Android, and a normal component on web.
 * Candles arrive only through `apply`, in order. Props would take another path across the bridge
 * and could overtake them.
 */
export default function StockChartDom({
  ref,
  theme,
  olderKey,
  firstTime,
  onReady,
  onNearHistoryStart,
  onHistoryEdge,
  onOpenAttribution,
  onRendererFailure,
}: StockChartDomProps) {
  const container = useRef<HTMLDivElement>(null);
  const renderer = useRef<ChartRenderer | null>(null);

  // Must come before the effect that reports ready, because the receiver answers through it.
  useDOMImperativeHandle(
    ref,
    (): StockChartDomRef => ({
      apply(batch) {
        try {
          renderer.current?.apply(batch as unknown as ChartBatch);
        } catch {
          void onRendererFailure();
        }
      },
    }),
    [onRendererFailure],
  );

  const reportNearStart = useEffectEvent((key: string) => onNearHistoryStart(key));
  const reportEdge = useEffectEvent((time: number | null) => void onHistoryEdge(time));
  const openAttribution = useEffectEvent(() => void onOpenAttribution());
  const open = useEffectEvent((element: HTMLElement) => {
    // A WebView's page is white, which shows as a thin line where its height isn't a whole number
    // of pixels. On web the page belongs to the app, so it is left alone.
    if (IS_DOM) document.documentElement.style.backgroundColor = theme.background;
    try {
      renderer.current = createChartRenderer({
        ...openChart(element, theme),
        container: element,
        onNearHistoryStart: (key) => reportNearStart(key),
        onHistoryEdge: (time) => reportEdge(time),
        onOpenAttribution: () => openAttribution(),
      });
      renderer.current.setOlderKey(olderKey, firstTime);
      void onReady();
    } catch {
      void onRendererFailure();
    }
  });

  useEffect(() => {
    const element = container.current;
    if (element === null) return;
    const stopWaiting = whenSized(element, () => open(element));
    return () => {
      stopWaiting();
      renderer.current?.dispose();
      renderer.current = null;
    };
  }, []);

  useEffect(() => {
    renderer.current?.setOlderKey(olderKey, firstTime);
  }, [olderKey, firstTime]);

  return (
    <div
      ref={container}
      // Isolated, because the library's canvases have a z-index. On web they would otherwise cover
      // the states that the app draws over the chart.
      style={{ position: 'absolute', inset: 0, touchAction: 'pan-y', isolation: 'isolate' }}
    />
  );
}
