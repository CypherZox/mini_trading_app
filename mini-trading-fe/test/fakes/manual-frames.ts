import type { ScheduleFrame } from '@/shared/scheduling/frame';

/** Frames that run only when a test says so. */
export function createManualFrames() {
  const waiting = new Set<() => void>();
  const scheduleFrame: ScheduleFrame = (callback) => {
    const entry = () => callback();
    waiting.add(entry);
    return () => waiting.delete(entry);
  };
  return {
    scheduleFrame,
    pendingCount: () => waiting.size,
    runFrame() {
      const due = [...waiting];
      waiting.clear();
      for (const callback of due) callback();
    },
  };
}
