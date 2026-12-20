const FIRST_DELAY_MS = 1000;
const MAX_DELAY_MS = 30_000;

/**
 * Doubles from 1 second to 30, then takes off up to half, so that phones don't all return at once.
 * `random` is from 0 to 1.
 */
export function getReconnectDelay(failureCount: number, random: number): number {
  const delay = Math.min(FIRST_DELAY_MS * 2 ** failureCount, MAX_DELAY_MS);
  return delay * (0.5 + random / 2);
}
