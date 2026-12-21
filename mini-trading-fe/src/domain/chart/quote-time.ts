import { unixSeconds, type UnixMilliseconds, type UnixSeconds } from '@/domain/time';

export const MINUTE_SECONDS = 60;

/** Prices are timed in milliseconds and candles in seconds. This is the only conversion. */
export const toUnixSeconds = (time: UnixMilliseconds): UnixSeconds =>
  unixSeconds(Math.floor(time / 1000));

export const startOfMinute = (time: UnixSeconds): UnixSeconds =>
  unixSeconds(Math.floor(time / MINUTE_SECONDS) * MINUTE_SECONDS);

/** The minute that a price belongs to. Pass the quote's `asOf`, never `sentAt`. */
export const minuteOf = (asOf: UnixMilliseconds): UnixSeconds =>
  startOfMinute(toUnixSeconds(asOf));
