// The library's TickMarkType, whose values are 0 to 4. Copied, because importing it would load the
// whole library where only text is made.
const YEAR_TICK = 0;
const MONTH_TICK = 1;
const DAY_TICK = 2;

export interface TimeFormat {
  /** The text on the time axis. `tickMarkType` is the library's. */
  tick(time: number, tickMarkType: number): string;
  /** The text beside the crosshair. */
  crosshair(time: number): string;
}

export interface TimeFormatOptions {
  readonly isIntraday: boolean;
  /** The times of the candles that are drawn, oldest first. */
  readonly getTimes: () => readonly number[];
}

/**
 * Formats Unix seconds without changing them. Intraday times are shown as New York time. Daily and
 * weekly candles start at midnight in New York, or in UTC for crypto, and both are the same date
 * in UTC.
 */
export function createTimeFormat({ isIntraday, getTimes }: TimeFormatOptions): TimeFormat {
  const timeZone = isIntraday ? 'America/New_York' : 'UTC';
  const createFormatter = (options: Intl.DateTimeFormatOptions) => {
    const formatter = new Intl.DateTimeFormat('en-US', { ...options, timeZone });
    return (time: number) => formatter.format(time * 1000);
  };
  const formatClock = createFormatter({ hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
  const formatDay = createFormatter({ month: 'short', day: 'numeric' });
  const formatDate = createFormatter({ month: 'short', day: 'numeric', year: 'numeric' });
  const formatters = {
    [YEAR_TICK]: createFormatter({ year: 'numeric' }),
    [MONTH_TICK]: createFormatter({ month: 'short' }),
    [DAY_TICK]: createFormatter({ day: 'numeric' }),
  };

  /**
   * The library marks a new day at midnight UTC, which in winter is an hour before trading ends in
   * New York. The mark then names the next day that has candles.
   */
  function formatDayMark(time: number): string {
    const times = getTimes();
    const index = times.indexOf(time);
    const previous = times[index - 1];
    const day = formatDay(time);
    if (previous === undefined || formatDay(previous) !== day) return day;
    const nextDay = times.slice(index).find((later) => formatDay(later) !== day);
    return nextDay === undefined ? formatClock(time) : formatDay(nextDay);
  }

  return {
    tick(time, tickMarkType) {
      if (isIntraday) return tickMarkType <= DAY_TICK ? formatDayMark(time) : formatClock(time);
      return (formatters[tickMarkType as keyof typeof formatters] ?? formatDay)(time);
    },
    crosshair: (time) =>
      isIntraday ? `${formatDay(time)}, ${formatClock(time)}` : formatDate(time),
  };
}
