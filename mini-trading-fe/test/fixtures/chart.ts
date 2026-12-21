import type { Bar } from '@/domain/history/history';
import { unixSeconds } from '@/domain/time';
import { createBar } from '@test/fixtures/domain';

/** 2026-12-18 10:00 in New York (15:00 UTC), a Friday while the market is open. */
export const OPEN_TIME = 1797606000;
export const MINUTE = 60;
export const FIVE_MINUTES = 300;
export const DAY = 86400;

/** A bar whose open, high, low and close are easy to read in an assertion. */
export function ohlc(
  time: number,
  [open, high, low, close]: readonly [number, number, number, number],
  overrides: Partial<Bar> = {},
): Bar {
  return createBar(time, { open, high, low, close, volume: 100, tradeCount: 10, vwap: close, ...overrides });
}

/** The same bar as the chart draws it. */
export function point(
  time: number,
  [open, high, low, close]: readonly [number, number, number, number],
) {
  return { time: unixSeconds(time), open, high, low, close };
}

/** `count` bars, oldest first, the last one starting at `lastTime`. */
export function createBarSeries(count: number, lastTime: number, size = FIVE_MINUTES) {
  return Array.from({ length: count }, (_, index) =>
    ohlc(lastTime - (count - 1 - index) * size, [10, 12, 9, 11]),
  );
}
