import { createLiveQuotesStore, IDLE_QUOTE } from '@/stores/live-quotes/live-quotes-store';
import { AppError } from '@/shared/errors/app-error';
import { createLiveQuote, symbol } from '@test/fixtures/domain';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const quote = createLiveQuote();
const failure = new AppError({ kind: 'protocol', code: 'symbol_limit', message: 'Full' });

function setUp() {
  const store = createLiveQuotesStore();
  const listener = jest.fn();
  store.subscribe(listener);
  return { store, listener, read: store.read };
}

describe('createLiveQuotesStore', () => {
  it('is idle for a symbol nobody asked for', () => {
    expect(setUp().read(AAPL)).toBe(IDLE_QUOTE);
  });

  it('loads, succeeds and fails', () => {
    const { store, read } = setUp();
    store.startLoading([AAPL, MSFT]);
    expect(read(AAPL)).toEqual({ status: 'loading', quote: null, error: null });

    store.applyQuotes([quote]);
    expect(read(AAPL)).toEqual({ status: 'success', quote, error: null });

    store.markFailed([AAPL, MSFT], failure);
    expect(read(AAPL)).toEqual({ status: 'error', quote, error: failure });
    expect(read(MSFT)).toEqual({ status: 'error', quote: null, error: failure });

    store.applyQuotes([createLiveQuote()]);
    expect(read(AAPL)).toEqual({ status: 'success', quote, error: null });
  });

  it('keeps a price that is already there when a symbol starts loading again', () => {
    const { store, read } = setUp();
    store.startLoading([AAPL]);
    store.applyQuotes([quote]);
    store.startLoading([AAPL]);
    expect(read(AAPL)).toEqual({ status: 'success', quote, error: null });

    // A failure with no price to keep does start over.
    store.startLoading([MSFT]);
    store.markFailed([MSFT], failure);
    store.startLoading([MSFT]);
    expect(read(MSFT)).toEqual({ status: 'loading', quote: null, error: null });
  });

  it('updates once for a whole batch, and leaves other symbols alone', () => {
    const { store, listener, read } = setUp();
    const symbols = Array.from({ length: 24 }, (_, index) => symbol(`S${index}`));
    store.startLoading([...symbols, MSFT]);
    const untouched = read(MSFT);
    listener.mockClear();

    store.applyQuotes(symbols.map((item) => createLiveQuote({ symbol: item })));

    expect(listener).toHaveBeenCalledTimes(1);
    expect(read(MSFT)).toBe(untouched);
  });

  it('does not update for a quote that changes nothing', () => {
    const { store, listener, read } = setUp();
    store.startLoading([AAPL]);
    store.applyQuotes([quote]);
    const before = read(AAPL);
    listener.mockClear();

    store.applyQuotes([createLiveQuote()]);

    expect(read(AAPL)).toBe(before);
    expect(listener).not.toHaveBeenCalled();
  });

  it('holds only symbols that were asked for', () => {
    const { store, listener, read } = setUp();
    store.applyQuotes([quote]);
    store.markFailed([AAPL], failure);
    store.remove([AAPL]);
    expect(listener).not.toHaveBeenCalled();

    store.startLoading([AAPL]);
    store.remove([AAPL]);
    expect(read(AAPL)).toBe(IDLE_QUOTE);
    expect(store.getState().quotes.size).toBe(0);
  });
});
