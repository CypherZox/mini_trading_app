import { unixMilliseconds } from '@/domain/time';
import type { ScheduleTimeout } from '@/shared/scheduling/timeout';

/** A timer that moves only when a test advances it. */
export function createManualTimer() {
  let now = 0;
  const pending = new Set<{ readonly dueAt: number; readonly callback: () => void }>();

  const scheduleTimeout: ScheduleTimeout = (callback, delayMs) => {
    const entry = { dueAt: now + delayMs, callback };
    pending.add(entry);
    return () => pending.delete(entry);
  };

  return {
    scheduleTimeout,
    now: () => unixMilliseconds(now),
    pendingCount: () => pending.size,
    advanceBy(durationMs: number) {
      now += durationMs;
      const due = [...pending]
        .filter((entry) => entry.dueAt <= now)
        .sort((a, b) => a.dueAt - b.dueAt);
      for (const entry of due) {
        // An earlier callback may have cancelled this one.
        if (pending.delete(entry)) entry.callback();
      }
    },
  };
}
