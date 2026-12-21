import { minuteOf, toUnixSeconds } from '@/domain/chart/quote-time';
import { unixMilliseconds } from '@/domain/time';
import { OPEN_TIME } from '@test/fixtures/chart';

it('turns milliseconds into whole seconds', () => {
  expect(toUnixSeconds(unixMilliseconds(OPEN_TIME * 1000 + 999))).toBe(OPEN_TIME);
});

it.each([
  [0, OPEN_TIME],
  [59_999, OPEN_TIME],
  [60_000, OPEN_TIME + 60],
])('finds the minute of a price %s ms after it started', (offset, minute) => {
  expect(minuteOf(unixMilliseconds(OPEN_TIME * 1000 + offset))).toBe(minute);
});
