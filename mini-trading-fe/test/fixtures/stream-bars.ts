import type { LiveCandle } from '@/domain/chart/live-candle';
import { OPEN_TIME } from '@test/fixtures/chart';
import { createBar, symbol } from '@test/fixtures/domain';

export function createLiveCandle(overrides: Partial<LiveCandle> = {}): LiveCandle {
  return {
    ...createBar(OPEN_TIME),
    symbol: symbol('AAPL'),
    kind: 'minute',
    revised: false,
    ...overrides,
  };
}

export const LIVE_CANDLE_FIELDS = Object.keys(createLiveCandle()) as (keyof LiveCandle)[];

export const MALFORMED_CANDLES: readonly (readonly [string, Record<string, unknown>])[] = [
  ['an unknown kind', { kind: 'secret' }],
  ['an invalid symbol', { symbol: '$' }],
  ['a time with a fraction', { time: 1.5 }],
  ['text for a price', { close: 'secret' }],
  ['a trade count with a fraction', { tradeCount: 1.5 }],
  ['text for revised', { revised: 'secret' }],
];

/** A message as the stream sends it. */
export const barsMessage = (...data: readonly LiveCandle[]) => ({ type: 'bars', data });
