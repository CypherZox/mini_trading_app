import { act, renderHook } from '@testing-library/react-native';
import { StrictMode, type PropsWithChildren } from 'react';

import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { QuoteScopeBoundary } from '@/providers/quote-scope-boundary';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createLiveQuotesHarness } from '@test/helpers/live-quotes';
import { settlePromises } from '@test/helpers/settle';

const AAPL = symbol('AAPL');
const settle = () => act(() => settlePromises());

describe('QuoteScopeBoundary', () => {
  it('keeps the price of a released symbol until the page unmounts', async () => {
    const harness = createLiveQuotesHarness();
    await harness.connect();
    const wrapper = ({ children }: PropsWithChildren) => (
      <harness.wrapper>
        <QuoteScopeBoundary>{children}</QuoteScopeBoundary>
      </harness.wrapper>
    );
    const { rerender, unmount } = await renderHook(
      ({ symbols }: { symbols: readonly string[] }) =>
        useQuoteSubscriptions(symbols.map(symbol), true),
      { wrapper, initialProps: { symbols: ['AAPL'] } },
    );
    await settle();
    await harness.deliver({ type: 'quotes', data: [createLiveQuote()] });

    await rerender({ symbols: [] });
    await settle();
    expect(harness.store.read(AAPL).status).toBe('success');

    await unmount();
    await settle();
    expect(harness.store.read(AAPL).status).toBe('idle');
  });

  it('works under StrictMode, which runs every effect twice', async () => {
    const harness = createLiveQuotesHarness();
    await harness.connect();
    const wrapper = ({ children }: PropsWithChildren) => (
      <StrictMode>
        <harness.wrapper>
          <QuoteScopeBoundary>{children}</QuoteScopeBoundary>
        </harness.wrapper>
      </StrictMode>
    );
    const { rerender, unmount } = await renderHook(
      ({ symbols }: { symbols: readonly string[] }) =>
        useQuoteSubscriptions(symbols.map(symbol), true),
      { wrapper, initialProps: { symbols: ['AAPL'] } },
    );
    await settle();
    await harness.deliver({ type: 'quotes', data: [createLiveQuote()] });
    await rerender({ symbols: [] });
    await settle();
    expect(harness.store.read(AAPL).status).toBe('success');

    await unmount();
    await settle();
    expect(harness.store.read(AAPL).status).toBe('idle');
  });
});
