import { selectLatestQuote } from '@/domain/quotes/select-latest-quote';
import { unixMilliseconds } from '@/domain/time';
import { createLiveQuote } from '@test/fixtures/domain';

const current = createLiveQuote({ asOf: unixMilliseconds(2000), price: 100 });

describe('selectLatestQuote', () => {
  it('accepts the first quote', () => {
    expect(selectLatestQuote(null, current)).toBe(current);
  });

  it('accepts a newer quote', () => {
    const newer = createLiveQuote({ asOf: unixMilliseconds(2001) });
    expect(selectLatestQuote(current, newer)).toBe(newer);
  });

  it('rejects an older quote, even when it was sent later', () => {
    const older = createLiveQuote({
      asOf: unixMilliseconds(1999),
      sentAt: unixMilliseconds(9000),
    });
    expect(selectLatestQuote(current, older)).toBe(current);
  });

  it('accepts a later arrival with the same time, so a new bid or ask is kept', () => {
    const update = createLiveQuote({ asOf: unixMilliseconds(2000), bid: 99.5 });
    expect(selectLatestQuote(current, update)).toBe(update);
  });
});
