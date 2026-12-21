import { getBucket } from '@/domain/chart/bucket';
import { unixSeconds } from '@/domain/time';
import { DAY, OPEN_TIME } from '@test/fixtures/chart';

const seconds = (iso: string) => Date.parse(iso) / 1000;
const bucket = (...[resolution, time, anchor = OPEN_TIME]: [Parameters<typeof getBucket>[0], number, number?]) =>
  getBucket(resolution, unixSeconds(time), unixSeconds(anchor));

describe('intraday', () => {
  it.each([
    ['5Min', 300],
    ['30Min', 1800],
    ['1Hour', 3600],
  ] as const)('%s starts at its first second and ends before the next', (resolution, size) => {
    expect(bucket(resolution, OPEN_TIME)).toBe(OPEN_TIME);
    expect(bucket(resolution, OPEN_TIME + size - 60)).toBe(OPEN_TIME);
    expect(bucket(resolution, OPEN_TIME + size)).toBe(OPEN_TIME + size);
  });

  it('follows the alignment of the bars from the backend, also before them', () => {
    const anchor = OPEN_TIME + 120;
    expect(bucket('5Min', anchor + 299, anchor)).toBe(anchor);
    expect(bucket('5Min', anchor - 1, anchor)).toBe(anchor - 300);
  });
});

it('gives a day to each daily candle', () => {
  const day = seconds('2026-12-18T05:00:00Z');
  expect(bucket('1Day', day)).toBe(day);
});

describe('a week', () => {
  // Monday to Friday, at midnight in New York.
  it.each([
    ['in winter', '2026-12-14T05:00:00Z'],
    ['in summer', '2026-07-06T04:00:00Z'],
    // Clocks change on Sunday 8 March and Sunday 1 November, between two trading weeks.
    ['before clocks go forward', '2026-03-02T05:00:00Z'],
    ['after clocks went forward', '2026-03-09T04:00:00Z'],
    ['before clocks go back', '2026-10-26T04:00:00Z'],
    ['after clocks went back', '2026-11-02T05:00:00Z'],
  ])('starts on Monday at midnight in New York, %s', (_case, iso) => {
    const monday = seconds(iso);
    for (let day = 0; day < 5; day += 1) expect(bucket('1Week', monday + day * DAY)).toBe(monday);
  });
});
