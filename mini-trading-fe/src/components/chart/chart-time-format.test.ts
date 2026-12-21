import { createTimeFormat } from '@/components/chart/chart-time-format';

const TIME_TICK = 3;
const DAY_TICK = 2;
const MONTH_TICK = 1;
const YEAR_TICK = 0;
const seconds = (iso: string) => Date.parse(iso) / 1000;

describe('intraday', () => {
  // Friday 18:30 and 19:00 in New York, then Monday 04:00.
  const friday = seconds('2026-12-18T23:30:00Z');
  const fridayLate = seconds('2026-12-19T00:00:00Z');
  const monday = seconds('2026-12-21T09:00:00Z');
  const format = createTimeFormat({ isIntraday: true, getTimes: () => [friday, fridayLate, monday] });

  it('shows New York time, in winter and in summer', () => {
    expect(format.tick(friday, TIME_TICK)).toBe('18:30');
    expect(format.tick(seconds('2026-07-01T13:30:00Z'), TIME_TICK)).toBe('09:30');
    expect(format.crosshair(friday)).toBe('Dec 18, 18:30');
  });

  it('names the trading day that starts at a day mark', () => {
    // The library marks days at midnight UTC, which is Friday evening in New York.
    expect(format.tick(fridayLate, DAY_TICK)).toBe('Dec 21');
    expect(format.tick(monday, DAY_TICK)).toBe('Dec 21');
  });

  it('shows the time when no later day is loaded', () => {
    const lastDay = createTimeFormat({ isIntraday: true, getTimes: () => [friday, fridayLate] });
    expect(lastDay.tick(fridayLate, DAY_TICK)).toBe('19:00');
  });
});

it('keeps the dates of daily and weekly candles', () => {
  const format = createTimeFormat({ isIntraday: false, getTimes: () => [] });
  const stockDay = seconds('2026-12-18T05:00:00Z');
  const cryptoDay = seconds('2026-12-18T00:00:00Z');
  expect(format.crosshair(stockDay)).toBe('Dec 18, 2026');
  expect(format.crosshair(cryptoDay)).toBe('Dec 18, 2026');
  expect(format.tick(stockDay, DAY_TICK)).toBe('18');
  expect(format.tick(stockDay, MONTH_TICK)).toBe('Dec');
  expect(format.tick(stockDay, YEAR_TICK)).toBe('2026');
});
