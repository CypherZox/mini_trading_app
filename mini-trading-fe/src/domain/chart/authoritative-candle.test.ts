import { mergeCandles } from '@/domain/chart/authoritative-candle';
import { OPEN_TIME, ohlc } from '@test/fixtures/chart';

const first = ohlc(OPEN_TIME, [10, 15, 9, 11]);
const second = ohlc(OPEN_TIME + 60, [11, 12, 10, 12]);
const held = mergeCandles(new Map(), [first, second]);

it('keeps every distinct minute of one delivery', () => {
  expect([...held.values()]).toEqual([first, second]);
});

it('replaces a minute completely, also when that lowers the high and the volume', () => {
  const corrected = ohlc(OPEN_TIME, [10, 12, 9, 11], { volume: 5, tradeCount: 1, vwap: 10 });
  expect(mergeCandles(held, [corrected]).get(OPEN_TIME)).toEqual(corrected);
  expect(mergeCandles(held, [corrected]).size).toBe(2);
});

it('uses the latest of two versions that arrive together', () => {
  const versions = [1, 2].map((volume) => ohlc(OPEN_TIME, [1, 1, 1, 1], { volume }));
  expect(mergeCandles(held, versions).get(OPEN_TIME)?.volume).toBe(2);
});

it('adds a missing minute, whatever the order', () => {
  const missing = ohlc(OPEN_TIME - 60, [1, 2, 1, 2]);
  expect(mergeCandles(held, [missing]).get(OPEN_TIME - 60)).toEqual(missing);
});

it('leaves the candles it was given alone', () => {
  mergeCandles(held, [ohlc(OPEN_TIME, [0, 0, 0, 0])]);
  expect(held.get(OPEN_TIME)).toEqual(first);
});
