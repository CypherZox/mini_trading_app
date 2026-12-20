/** Runs the callback once, before the next screen update. The returned function cancels it. */
export type ScheduleFrame = (callback: () => void) => () => void;
