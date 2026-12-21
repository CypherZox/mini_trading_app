import type { LiveQuote } from '@/domain/quotes/live-quote';
import { MINUTE_SECONDS, minuteOf, startOfMinute } from '@/domain/chart/quote-time';
import type { UnixMilliseconds, UnixSeconds } from '@/domain/time';

/** A minute known only from live prices. It has no volume, because prices don't tell it. */
export interface ProvisionalMinute {
  readonly time: UnixSeconds;
  readonly open: number;
  readonly high: number;
  readonly low: number;
  readonly close: number;
  /** The time of its newest price. */
  readonly asOf: UnixMilliseconds;
}

export interface FoldContext {
  readonly now: UnixSeconds;
  /** The newest minute that has its candle. It closes every minute up to itself. */
  readonly lastCandleTime: UnixSeconds | null;
}

/**
 * Adds a price to its minute, whose prices so far are `minute`. Returns null when the price must
 * not be drawn.
 */
export function foldQuote(
  minute: ProvisionalMinute | null,
  { price, asOf, basis }: LiveQuote,
  { now, lastCandleTime }: FoldContext,
): ProvisionalMinute | null {
  // A midpoint means that nothing was traded, and a minute without a trade has no candle.
  if (basis === 'quote') return null;
  const time = minuteOf(asOf);
  if (lastCandleTime !== null && time <= lastCandleTime) return null;
  // One minute either way: a price can arrive just after its minute ended. Anything older is the
  // last price of an earlier minute or session.
  if (Math.abs(time - startOfMinute(now)) > MINUTE_SECONDS) return null;
  if (minute === null) return { time, open: price, high: price, low: price, close: price, asOf };
  if (asOf < minute.asOf) return null;
  return {
    time,
    open: minute.open,
    high: Math.max(minute.high, price),
    low: Math.min(minute.low, price),
    close: price,
    asOf,
  };
}
