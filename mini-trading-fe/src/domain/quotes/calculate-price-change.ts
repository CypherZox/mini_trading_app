export interface PriceChange {
  /** Null when the previous close is unknown. */
  readonly absolute: number | null;
  /** Null when the previous close is unknown or zero. */
  readonly percentage: number | null;
}

/** Returns unrounded values. Rounding is a display decision. */
export function calculatePriceChange(price: number, previousClose: number | null): PriceChange {
  if (previousClose === null) return { absolute: null, percentage: null };
  const absolute = price - previousClose;
  return {
    absolute,
    percentage: previousClose === 0 ? null : (absolute / previousClose) * 100,
  };
}
