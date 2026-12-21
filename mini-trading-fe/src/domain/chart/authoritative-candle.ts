import type { Bar } from '@/domain/history/history';

/**
 * Adds candles by time. A later version takes the place of an earlier one completely, so two
 * versions of one minute are never added together. Corrections need nothing else.
 */
export function mergeCandles(
  held: ReadonlyMap<number, Bar>,
  incoming: readonly Bar[],
): ReadonlyMap<number, Bar> {
  return new Map([...held, ...incoming.map((bar) => [bar.time, bar] as const)]);
}
