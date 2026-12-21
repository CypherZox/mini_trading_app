import type { UnixSeconds } from '@/domain/time';

/** One drawn candle. A type alias, because it crosses Expo's JSON bridge. */
export type ChartPoint = {
  readonly time: UnixSeconds;
  readonly open: number;
  readonly high: number;
  readonly low: number;
  readonly close: number;
};
