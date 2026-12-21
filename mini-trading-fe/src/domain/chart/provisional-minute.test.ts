import { foldQuote, type ProvisionalMinute } from '@/domain/chart/provisional-minute';
import { unixMilliseconds, unixSeconds } from '@/domain/time';
import { OPEN_TIME } from '@test/fixtures/chart';
import { createLiveQuote } from '@test/fixtures/domain';

const quoteAt = (offsetMs: number, price: number, overrides = {}) =>
  createLiveQuote({ price, asOf: unixMilliseconds(OPEN_TIME * 1000 + offsetMs), ...overrides });
const fold = (
  minute: ProvisionalMinute | null,
  quote: ReturnType<typeof quoteAt>,
  { now = OPEN_TIME + 30, lastCandle = OPEN_TIME - 60 as number | null } = {},
) =>
  foldQuote(minute, quote, {
    now: unixSeconds(now),
    lastCandleTime: lastCandle === null ? null : unixSeconds(lastCandle),
  });

it('starts a minute with its first price', () => {
  expect(fold(null, quoteAt(1000, 10))).toEqual({
    time: OPEN_TIME,
    open: 10,
    high: 10,
    low: 10,
    close: 10,
    asOf: OPEN_TIME * 1000 + 1000,
  });
});

it('moves the close and extends the high and the low', () => {
  const minute = [10, 13, 8, 9].reduce<ProvisionalMinute | null>(
    (current, price, index) => fold(current, quoteAt(index * 1000, price)),
    null,
  );
  expect(minute).toMatchObject({ open: 10, high: 13, low: 8, close: 9 });
  expect(Object.keys(minute ?? {})).not.toEqual(expect.arrayContaining(['volume']));
});

it('accepts an equal time, and refuses an older one', () => {
  const minute = fold(null, quoteAt(5000, 10));
  expect(fold(minute, quoteAt(5000, 11))).toMatchObject({ close: 11 });
  expect(fold(minute, quoteAt(4999, 99))).toBeNull();
});

it('refuses a minute that has its candle, or that a later candle has closed', () => {
  expect(fold(null, quoteAt(1000, 10), { lastCandle: OPEN_TIME })).toBeNull();
  expect(fold(null, quoteAt(1000, 10), { lastCandle: OPEN_TIME + 60 })).toBeNull();
});

it('refuses the last price of an earlier session', () => {
  expect(fold(null, quoteAt(0, 10), { now: OPEN_TIME + 86400, lastCandle: null })).toBeNull();
});

it('accepts a price that arrives just after its minute ended, before the candle', () => {
  expect(fold(null, quoteAt(59_900, 10), { now: OPEN_TIME + 61 })).toMatchObject({ time: OPEN_TIME });
  expect(fold(null, quoteAt(59_900, 10), { now: OPEN_TIME + 120 })).toBeNull();
});

it('refuses a time far ahead of now, which would hide every later candle', () => {
  expect(fold(null, quoteAt(0, 10), { now: OPEN_TIME - 61 })).toBeNull();
});

it('refuses a midpoint, because a minute without a trade has no candle', () => {
  expect(fold(null, quoteAt(1000, 10, { basis: 'quote' }))).toBeNull();
});
