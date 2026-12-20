const MINUS = '−';

/** Signed percent with two decimals. Negative values use the design's minus sign. */
export function formatPercent(percentage: number): string {
  const rounded = Math.abs(percentage).toFixed(2);
  if (percentage > 0) return `+${rounded}%`;
  if (percentage < 0) return `${MINUS}${rounded}%`;
  return `${rounded}%`;
}
