import { formatPrice } from '@/domain/format/format-price';

const MINUS = '−';

/** The detail page's move text: `+$3.95 (1.62%)`. The percent has no sign, as in the design. */
export function formatChange(absolute: number, percentage: number | null): string {
  const amount = formatPrice(Math.abs(absolute));
  // Signed by the rounded amount, so a move that rounds to $0.00 isn't shown as "−$0.00".
  const cents = Math.round(Math.abs(absolute) * 100);
  const sign = cents === 0 ? '' : absolute > 0 ? '+' : MINUS;
  const text = `${sign}${amount}`;
  return percentage === null ? text : `${text} (${Math.abs(percentage).toFixed(2)}%)`;
}
