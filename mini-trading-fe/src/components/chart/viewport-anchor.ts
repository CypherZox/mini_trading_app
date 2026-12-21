/** Positions on the chart's index axis. Fractions are parts of a candle. */
export interface LogicalRange {
  readonly from: number;
  readonly to: number;
}

export interface ViewportAnchor {
  readonly logicalRange: LogicalRange;
  /** The first candle in view. */
  readonly anchorIndex: number;
  readonly anchorTime: number;
  readonly lastIndex: number;
  /** The newest candle is in view. */
  readonly isAtLiveEdge: boolean;
}

/** Call it just before the candles are replaced. `times` are the candles drawn now. */
export function captureViewport(
  times: readonly number[],
  logicalRange: LogicalRange | null,
): ViewportAnchor | null {
  const lastIndex = times.length - 1;
  if (logicalRange === null) return null;
  const anchorIndex = Math.min(Math.max(Math.ceil(logicalRange.from), 0), lastIndex);
  const anchorTime = times[anchorIndex];
  if (anchorTime === undefined) return null;
  return {
    logicalRange: { from: logicalRange.from, to: logicalRange.to },
    anchorIndex,
    anchorTime,
    lastIndex,
    isAtLiveEdge: logicalRange.to >= lastIndex,
  };
}

/**
 * The range that shows the same candle in the same place among the new ones. It is absolute, so
 * it is right whatever the library did to the range by itself.
 */
export function restoreViewport(anchor: ViewportAnchor, times: readonly number[]): LogicalRange {
  const { logicalRange, anchorIndex, anchorTime, lastIndex, isAtLiveEdge } = anchor;
  const nextIndex = times.findIndex((time) => time >= anchorTime);
  const shift =
    isAtLiveEdge || nextIndex === -1 ? times.length - 1 - lastIndex : nextIndex - anchorIndex;
  return { from: logicalRange.from + shift, to: logicalRange.to + shift };
}
