import { aggregateCandles, buildCandle } from '@/domain/chart/aggregate-candles';
import { unixMilliseconds, unixSeconds } from '@/domain/time';
import { DAY, OPEN_TIME, ohlc, point } from '@test/fixtures/chart';

const START = unixSeconds(OPEN_TIME);
const minutes = [
  ohlc(OPEN_TIME + 120, [12, 13, 11, 12.5], { volume: 300, tradeCount: 3, vwap: 12 }),
  ohlc(OPEN_TIME, [10, 12, 9, 11], { volume: 100, tradeCount: 1, vwap: 10 }),
];

describe('aggregateCandles', () => {
  it('combines candles in time order, with a gap between them', () => {
    expect(aggregateCandles(START, minutes)).toEqual({
      time: OPEN_TIME,
      open: 10,
      high: 13,
      low: 9,
      close: 12.5,
      volume: 400,
      tradeCount: 4,
      vwap: 11.5,
    });
  });

  it('uses the latest average price when nothing was traded', () => {
    const quiet = minutes.map((bar) => ({ ...bar, volume: 0 }));
    expect(aggregateCandles(START, quiet)).toMatchObject({ volume: 0, vwap: 12 });
  });

  it('gives no candle for no constituents', () => {
    expect(aggregateCandles(START, [])).toBeNull();
  });

  it('replaces a day, and a week follows', () => {
    const days = [ohlc(OPEN_TIME, [10, 20, 9, 11]), ohlc(OPEN_TIME + DAY, [11, 12, 8, 9])];
    expect(aggregateCandles(START, days)).toMatchObject({ high: 20, low: 8, close: 9, volume: 200 });
    const corrected = [ohlc(OPEN_TIME, [10, 15, 9, 11]), ...days.slice(1)];
    expect(aggregateCandles(START, corrected)).toMatchObject({ high: 15, volume: 200 });
  });
});

describe('buildCandle', () => {
  const provisional = {
    time: unixSeconds(OPEN_TIME + 180),
    open: 12.5,
    high: 14,
    low: 12,
    close: 13,
    asOf: unixMilliseconds(0),
  };

  it('draws the open minute on top of the finished ones', () => {
    expect(buildCandle(START, minutes, [provisional])).toEqual({
      point: point(OPEN_TIME, [10, 14, 9, 13]),
      isProvisional: true,
    });
  });

  it('is final without an open minute, and nothing without either', () => {
    expect(buildCandle(START, minutes, [])).toEqual({
      point: point(OPEN_TIME, [10, 13, 9, 12.5]),
      isProvisional: false,
    });
    expect(buildCandle(START, [], [])).toBeNull();
  });
});
