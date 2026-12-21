import { unixMilliseconds } from '@/domain/time';

/** A clock in Unix seconds that moves only when a test moves it. */
export function createChartClock(seconds: number) {
  let current = seconds;
  return {
    now: () => unixMilliseconds(current * 1000),
    set: (next: number) => {
      current = next;
    },
  };
}
