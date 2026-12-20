import { act, renderHook } from '@testing-library/react-native';
import { StrictMode, type PropsWithChildren } from 'react';

import { unixMilliseconds } from '@/domain/time';
import { useConnectionStatus } from '@/hooks/streaming/use-connection-status';
import { useLiveQuote } from '@/hooks/streaming/use-live-quote';
import { usePriceChange } from '@/hooks/streaming/use-price-change';
import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { useUpstreamStatus } from '@/hooks/streaming/use-upstream-status';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createLiveQuotesHarness } from '@test/helpers/live-quotes';
import { settlePromises } from '@test/helpers/settle';

const AAPL = symbol('AAPL');
const MSFT = symbol('MSFT');
const quotes = (...data: readonly unknown[]) => ({ type: 'quotes', data });
const later = (asOf: number, overrides = {}) =>
  createLiveQuote({ asOf: unixMilliseconds(1797584400000 + asOf), ...overrides });

async function setUp() {
  const harness = createLiveQuotesHarness();
  await harness.connect();
  return harness;
}
const settle = () => act(() => settlePromises());

describe('useQuoteSubscriptions', () => {
  it('follows the visible symbols, the active flag and unmounting', async () => {
    const { wrapper, subscriptions } = await setUp();
    const { rerender, unmount } = await renderHook(
      // A new array on every render, as a screen would pass it.
      ({ raw, active }: { raw: string; active: boolean }) =>
        useQuoteSubscriptions(raw.split(',').map(symbol), active),
      { wrapper, initialProps: { raw: 'AAPL,MSFT', active: true } },
    );
    await settle();
    await rerender({ raw: 'AAPL,MSFT', active: true });
    await settle();
    expect(subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL', 'MSFT'] }]);

    await rerender({ raw: 'MSFT,NVDA', active: true });
    await settle();
    await rerender({ raw: 'MSFT,NVDA', active: false });
    await settle();
    await rerender({ raw: 'MSFT', active: true });
    await settle();
    await unmount();
    await settle();

    expect(subscriptions().slice(1)).toEqual([
      { type: 'unsubscribe', symbols: ['AAPL'] },
      { type: 'subscribe', symbols: ['NVDA'] },
      { type: 'unsubscribe', symbols: ['MSFT', 'NVDA'] },
      { type: 'subscribe', symbols: ['MSFT'] },
      { type: 'unsubscribe', symbols: ['MSFT'] },
    ]);
  });

  it('subscribes once under StrictMode, which runs every effect twice', async () => {
    const { wrapper: Providers, subscriptions } = await setUp();
    const wrapper = ({ children }: PropsWithChildren) => (
      <StrictMode>
        <Providers>{children}</Providers>
      </StrictMode>
    );
    const { unmount } = await renderHook(() => useQuoteSubscriptions([AAPL], true), { wrapper });
    await settle();
    expect(subscriptions()).toEqual([{ type: 'subscribe', symbols: ['AAPL'] }]);

    await unmount();
    await settle();
    expect(subscriptions().slice(1)).toEqual([{ type: 'unsubscribe', symbols: ['AAPL'] }]);
  });
});

describe('useLiveQuote', () => {
  it('does not subscribe by itself', async () => {
    const { wrapper, subscriptions } = await setUp();
    const { result } = await renderHook(() => useLiveQuote(AAPL), { wrapper });
    await settle();
    expect(result.current).toEqual({ status: 'idle', quote: null, error: null });
    expect(subscriptions()).toEqual([]);
  });

  it('renders only for its own symbol', async () => {
    const { wrapper, deliver, liveQuotes } = await setUp();
    liveQuotes.acquire([AAPL, MSFT]);
    await settle();
    const renders = { AAPL: 0, MSFT: 0 };
    const aapl = await renderHook(
      () => {
        renders.AAPL += 1;
        return useLiveQuote(AAPL);
      },
      { wrapper },
    );
    await renderHook(
      () => {
        renders.MSFT += 1;
        return useLiveQuote(MSFT);
      },
      { wrapper },
    );
    expect(aapl.result.current.status).toBe('loading');
    const before = { ...renders };

    await deliver(quotes(later(1, { price: 1 })));
    await deliver(quotes(later(2, { price: 2 })));
    await deliver(quotes(later(2, { price: 2 })));

    expect(aapl.result.current.quote?.price).toBe(2);
    expect(renders).toEqual({ AAPL: before.AAPL + 2, MSFT: before.MSFT });
  });
});

describe('usePriceChange', () => {
  it('follows the price, and ignores a new bid', async () => {
    const { wrapper, deliver, liveQuotes } = await setUp();
    liveQuotes.acquire([AAPL]);
    await settle();
    let renders = 0;
    const { result } = await renderHook(
      () => {
        renders += 1;
        return usePriceChange(AAPL);
      },
      { wrapper },
    );
    expect(result.current).toEqual({ absolute: null, percentage: null });

    await deliver(quotes(later(1, { price: 110, previousClose: 100 })));
    expect(result.current).toEqual({ absolute: 10, percentage: 10 });

    const before = renders;
    await deliver(quotes(later(2, { price: 110, previousClose: 100, bid: 1 })));
    expect(renders).toBe(before);
  });
});

describe('connection hooks', () => {
  it('tell the app connection and the market data source apart', async () => {
    const { wrapper, deliver, latest } = await setUp();
    const { result } = await renderHook(
      () => ({ connection: useConnectionStatus(), upstream: useUpstreamStatus() }),
      { wrapper },
    );
    expect(result.current).toEqual({
      connection: { status: 'ready', error: null },
      upstream: 'live',
    });

    await deliver({ type: 'status', upstream: 'unavailable' });
    expect(result.current).toEqual({
      connection: { status: 'ready', error: null },
      upstream: 'unavailable',
    });

    await act(async () => latest().drop());
    expect(result.current).toMatchObject({
      connection: { status: 'reconnecting', error: { code: 'connection_lost' } },
      upstream: 'unknown',
    });
  });
});

describe('outside the provider', () => {
  it.each<[string, () => unknown]>([
    ['useQuoteSubscriptions', () => useQuoteSubscriptions([AAPL], true)],
    ['useLiveQuote', () => useLiveQuote(AAPL)],
    ['usePriceChange', () => usePriceChange(AAPL)],
    ['useConnectionStatus', () => useConnectionStatus()],
    ['useUpstreamStatus', () => useUpstreamStatus()],
  ])('%s names the missing provider', async (name, useHook) => {
    const logged = jest.spyOn(console, 'error').mockImplementation(() => {});
    await expect((async () => renderHook(useHook))()).rejects.toThrow(
      `${name} must be used inside ApplicationProvider`,
    );
    logged.mockRestore();
  });
});
