import { isSameQuote } from '@/domain/quotes/is-same-quote';
import type { LiveQuote } from '@/domain/quotes/live-quote';
import { unixMilliseconds } from '@/domain/time';
import { createLiveQuote, symbol } from '@test/fixtures/domain';

describe('isSameQuote', () => {
  it('ignores how and when the quote was delivered', () => {
    const redelivered = createLiveQuote({ sentAt: unixMilliseconds(1), source: 'api' });
    expect(isSameQuote(createLiveQuote(), redelivered)).toBe(true);
  });

  it.each<[string, Partial<LiveQuote>]>([
    ['symbol', { symbol: symbol('MSFT') }],
    ['price', { price: 1 }],
    ['basis', { basis: 'quote' }],
    ['bid', { bid: null }],
    ['ask', { ask: null }],
    ['previous close', { previousClose: null }],
    ['time', { asOf: unixMilliseconds(1) }],
  ])('notices a different %s', (_field, change) => {
    expect(isSameQuote(createLiveQuote(), createLiveQuote(change))).toBe(false);
  });
});
