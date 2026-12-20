import { getSubscriptionDiff } from '@/domain/symbols/get-subscription-diff';
import { symbol } from '@test/fixtures/domain';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const NVDA = symbol('NVDA');

describe('getSubscriptionDiff', () => {
  it('returns only the changes', () => {
    expect(getSubscriptionDiff(new Set([AAPL, MSFT]), new Set([MSFT, NVDA]))).toEqual({
      added: [NVDA],
      removed: [AAPL],
    });
  });

  it('returns nothing when the sets hold the same symbols in another order', () => {
    expect(getSubscriptionDiff(new Set([AAPL, MSFT]), new Set([MSFT, AAPL]))).toEqual({
      added: [],
      removed: [],
    });
  });

  it('adds everything to an empty set, in the wanted order', () => {
    expect(getSubscriptionDiff(new Set(), new Set([NVDA, AAPL]))).toEqual({
      added: [NVDA, AAPL],
      removed: [],
    });
  });

  it('removes everything when nothing is wanted', () => {
    expect(getSubscriptionDiff(new Set([AAPL, MSFT]), new Set())).toEqual({
      added: [],
      removed: [AAPL, MSFT],
    });
  });
});
