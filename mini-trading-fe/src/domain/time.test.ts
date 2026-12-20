import { unixMilliseconds, unixSeconds, type UnixMilliseconds } from '@/domain/time';

describe('time units', () => {
  it('labels a value without converting it', () => {
    expect(unixSeconds(1797584400)).toBe(1797584400);
    expect(unixMilliseconds(1797584400000)).toBe(1797584400000);
  });

  it('does not allow seconds where milliseconds are expected', () => {
    // @ts-expect-error The units are distinct types.
    const value: UnixMilliseconds = unixSeconds(1);

    expect(value).toBe(1);
  });
});
