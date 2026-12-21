import type { Bar } from '@/domain/history/history';
import { unixSeconds } from '@/domain/time';
import { isInteger } from '@/shared/validation/is-integer';
import { isRecord } from '@/shared/validation/is-record';

/** Reads one bar. The history endpoint and the stream send the same fields. */
export function decodeBar(value: unknown): Bar {
  if (!isRecord(value)) throw new Error('Expected a bar');
  const { time, open, high, low, close, volume, tradeCount, vwap } = value;
  if (
    !isInteger(time) ||
    typeof open !== 'number' ||
    typeof high !== 'number' ||
    typeof low !== 'number' ||
    typeof close !== 'number' ||
    // Crypto volume can be a fraction.
    typeof volume !== 'number' ||
    !isInteger(tradeCount) ||
    typeof vwap !== 'number'
  ) {
    throw new Error('Expected a bar');
  }
  return { time: unixSeconds(time), open, high, low, close, volume, tradeCount, vwap };
}
