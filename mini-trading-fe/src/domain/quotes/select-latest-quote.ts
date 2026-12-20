import type { LiveQuote } from '@/domain/quotes/live-quote';

/**
 * Picks between two quotes for the same symbol. On equal times the incoming quote wins, because it
 * can carry a newer bid, ask or previous close.
 */
export function selectLatestQuote(current: LiveQuote | null, incoming: LiveQuote): LiveQuote {
  return current !== null && incoming.asOf < current.asOf ? current : incoming;
}
