import { getReconnectDelay } from '@/streaming/connection/reconnect-delay';

const delays = (random: number) =>
  [0, 1, 2, 3, 4, 5, 6, 1000].map((failureCount) => getReconnectDelay(failureCount, random));

describe('getReconnectDelay', () => {
  it('doubles from 1 second up to 30', () => {
    expect(delays(1)).toEqual([1000, 2000, 4000, 8000, 16_000, 30_000, 30_000, 30_000]);
  });

  it('can be shortened by at most half', () => {
    expect(delays(0)).toEqual([500, 1000, 2000, 4000, 8000, 15_000, 15_000, 15_000]);
    expect(getReconnectDelay(0, 0.5)).toBe(750);
  });
});
