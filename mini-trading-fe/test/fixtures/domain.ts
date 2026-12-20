import type { Bar, BarsPage } from '@/domain/history/history';
import type { LiveQuote } from '@/domain/quotes/live-quote';
import { normalizeSymbol, type InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { unixMilliseconds, unixSeconds } from '@/domain/time';

export function symbol(raw: string): InstrumentSymbol {
  const normalized = normalizeSymbol(raw);
  if (normalized === null) throw new Error(`Invalid symbol in a test: ${raw}`);
  return normalized;
}

export function createLiveQuote(overrides: Partial<LiveQuote> = {}): LiveQuote {
  return {
    symbol: symbol('AAPL'),
    price: 331.2,
    basis: 'trade',
    bid: 331.1,
    ask: 331.3,
    previousClose: 330,
    asOf: unixMilliseconds(1797584400000),
    sentAt: unixMilliseconds(1797584400050),
    source: 'ws',
    ...overrides,
  };
}

export function createBar(time: number, overrides: Partial<Bar> = {}): Bar {
  return {
    time: unixSeconds(time),
    open: 331.1,
    high: 331.4,
    low: 330.9,
    close: 331.2,
    volume: 1520,
    tradeCount: 41,
    vwap: 331.15,
    ...overrides,
  };
}

export function createBarsPage(from: number, to: number, points: readonly Bar[]): BarsPage {
  return {
    symbol: symbol('AAPL'),
    period: null,
    resolution: '5Min',
    from: unixSeconds(from),
    to: unixSeconds(to),
    hasMore: points.length > 0,
    points,
  };
}
