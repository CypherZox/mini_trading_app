/** Compact volume, matching the Trade page: 98_400_000 → 98.4M. */
export function formatVolume(volume: number): string {
  if (volume >= 1_000_000_000) return `${trim(volume / 1_000_000_000)}B`;
  if (volume >= 1_000_000) return `${trim(volume / 1_000_000)}M`;
  if (volume >= 1_000) return `${trim(volume / 1_000)}K`;
  return String(volume);
}

function trim(value: number): string {
  return value.toFixed(1).replace(/\.0$/, '');
}
