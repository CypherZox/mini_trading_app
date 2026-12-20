import type { LiveQuote } from '@/domain/quotes/live-quote';

/** Ignores `sentAt` and `source`, which describe the delivery and not the price. */
export function isSameQuote(left: LiveQuote, right: LiveQuote): boolean {
  return (
    left.symbol === right.symbol &&
    left.price === right.price &&
    left.basis === right.basis &&
    left.bid === right.bid &&
    left.ask === right.ask &&
    left.previousClose === right.previousClose &&
    left.asOf === right.asOf
  );
}
