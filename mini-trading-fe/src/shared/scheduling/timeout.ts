/** Runs the callback once after the delay. The returned function cancels it. */
export type ScheduleTimeout = (callback: () => void, delayMs: number) => () => void;
