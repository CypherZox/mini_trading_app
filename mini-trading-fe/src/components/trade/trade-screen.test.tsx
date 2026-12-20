import { act, fireEvent, render, userEvent, waitFor } from '@testing-library/react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import type { PropsWithChildren } from 'react';

import { TradeScreen } from '@/components/trade/trade-screen';
import { unixMilliseconds } from '@/domain/time';
import { degradedInstrumentsResponse } from '@test/fixtures/api-responses';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createTestApplication } from '@test/helpers/application';
import { settlePromises } from '@test/helpers/settle';

const NVDA = symbol('NVDA');

function wrap(wrapper: ReturnType<typeof createTestApplication>['wrapper']) {
  return function Wrapper({ children }: PropsWithChildren) {
    const Inner = wrapper;
    return (
      <SafeAreaProvider
        initialMetrics={{
          frame: { x: 0, y: 0, width: 390, height: 844 },
          insets: { top: 0, left: 0, right: 0, bottom: 0 },
        }}
      >
        <Inner>{children}</Inner>
      </SafeAreaProvider>
    );
  };
}

describe('TradeScreen', () => {
  it('shows the ranked list, live price and watchlist mark', async () => {
    const app = createTestApplication();
    app.backend.reply('GET /v1/watchlist', 200, {
      items: [{ symbol: 'NVDA', addedAt: 1797469140059 }],
    });
    const { getByText, getByLabelText, queryByText } = await render(<TradeScreen />, {
      wrapper: wrap(app.wrapper),
    });

    await waitFor(() => expect(getByText('NVDA')).toBeTruthy());
    expect(getByText('Most active today')).toBeTruthy();
    expect(getByText('By volume')).toBeTruthy();
    expect(getByText('182M')).toBeTruthy();
    expect(queryByText('BRK.B')).toBeNull();

    await app.becomeReady();
    await app.deliver({
      type: 'quotes',
      data: [
        createLiveQuote({
          symbol: NVDA,
          price: 131.42,
          previousClose: 134.56,
          asOf: unixMilliseconds(1797584400000),
        }),
      ],
    });

    await waitFor(() => expect(getByText('$131.42')).toBeTruthy());
    expect(getByText('−2.33%')).toBeTruthy();
    expect(getByLabelText('On watchlist')).toBeTruthy();
  });

  it('switches to the watchlist', async () => {
    const app = createTestApplication();
    app.backend.reply('GET /v1/watchlist', 200, {
      items: [{ symbol: 'BRK.B', addedAt: 1797382740059 }],
    });
    const user = userEvent.setup();
    const { getByRole, getByText, queryByText } = await render(<TradeScreen />, {
      wrapper: wrap(app.wrapper),
    });

    await waitFor(() => expect(getByText('NVDA')).toBeTruthy());
    await user.press(getByRole('tab', { name: 'Watchlist' }));
    await waitFor(() => expect(getByText('BRK.B')).toBeTruthy());
    expect(getByText('My watchlist · 1')).toBeTruthy();
    expect(queryByText('182M')).toBeNull();
  });

  it('opens a symbol when its row is tapped', async () => {
    const app = createTestApplication();
    const onOpen = jest.fn();
    const user = userEvent.setup();
    const { getByText } = await render(<TradeScreen onOpen={onOpen} />, {
      wrapper: wrap(app.wrapper),
    });
    await waitFor(() => expect(getByText('NVDA')).toBeTruthy());
    await user.press(getByText('NVDA'));
    expect(onOpen).toHaveBeenCalledWith(NVDA);
    await settlePromises();
  });

  describe('row subscriptions', () => {
    const names = (prefix: string, count: number) =>
      Array.from({ length: count }, (_, index) => `${prefix}${String(index + 1).padStart(2, '0')}`);

    function setup() {
      const app = createTestApplication();
      app.backend.reply('GET /v1/instruments', 200, {
        items: names('S', 24).map((name, index) => ({
          symbol: name,
          section: 'most_active',
          mostActive: { rank: index + 1, volume: 1_000_000 - index, tradeCount: 10 },
        })),
        mostActiveAsOf: 1797584400000,
        warnings: [],
      });
      app.backend.reply('GET /v1/watchlist', 200, {
        items: names('W', 3).map((name) => ({ symbol: name, addedAt: 1797469140059 })),
      });
      // What the backend holds after every message so far.
      const held = () => {
        const symbols = new Set<string>();
        for (const message of app.subscriptions() as { type: string; symbols: string[] }[]) {
          for (const name of message.symbols) {
            if (message.type === 'subscribe') symbols.add(name);
            else symbols.delete(name);
          }
        }
        return [...symbols].sort();
      };
      return { app, held };
    }

    type Rendered = Awaited<ReturnType<typeof render>>;

    /**
     * Jest has no layout, so a list can't tell what is on screen. This reports what a device
     * would: the list's size, the header, then every mounted row at 61 px.
     */
    async function reportLayout(rendered: Rendered, rowNames: readonly string[]) {
      const { getByText, getByTestId } = rendered;
      const list = getByTestId('trade-list');
      const report = async (element: ReturnType<typeof getByText>, y: number, height: number) => {
        let target: ReturnType<typeof getByText> | null = element;
        while (target !== null && typeof target.props.onLayout !== 'function') target = target.parent;
        if (target === null) throw new Error('No layout handler above this element');
        await fireEvent(target, 'layout', {
          nativeEvent: { layout: { x: 0, y, width: 390, height } },
        });
      };
      await fireEvent(list, 'layout', {
        nativeEvent: { layout: { x: 0, y: 0, width: 390, height: 844 } },
      });
      await fireEvent(list, 'contentSizeChange', 390, 1900);
      await report(getByText('Trade'), 0, 300);
      for (const [index, name] of rowNames.entries()) {
        await report(getByText(name), 300 + index * 61, 61);
      }
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 200));
      });
      await settlePromises();
    }

    async function scrollTo(rendered: Rendered, offset: number) {
      const list = rendered.getByTestId('trade-list');
      await fireEvent(list, 'contentSizeChange', 390, 1900);
      await fireEvent(list, 'scrollBeginDrag', { nativeEvent: { contentOffset: { x: 0, y: 0 } } });
      await fireEvent.scroll(list, {
        nativeEvent: {
          contentOffset: { x: 0, y: offset },
          contentSize: { width: 390, height: 1900 },
          layoutMeasurement: { width: 390, height: 844 },
        },
      });
      // The list renders in batches of 10, 50 ms apart.
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 300));
      });
      await settlePromises();
    }

    it('subscribes the rows that are mounted, never more than the backend streams', async () => {
      const { app, held } = setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      await waitFor(() => expect(rendered.getByText('S01')).toBeTruthy());
      await app.becomeReady();
      await reportLayout(rendered, ['S01']);

      expect(rendered.queryByText('S24')).toBeNull();
      expect(held().length).toBeGreaterThan(1);
      expect(held().length).toBeLessThanOrEqual(15);
      expect(held()[0]).toBe('S01');
    });

    it('subscribes a row when scrolling mounts it, and drops rows that leave', async () => {
      const { app, held } = setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      await waitFor(() => expect(rendered.getByText('S01')).toBeTruthy());
      await app.becomeReady();
      await reportLayout(rendered, ['S01']);
      const mounted = rendered.queryAllByText(/^S\d\d$/).map((node) => String(node.props.children));
      await reportLayout(rendered, mounted);
      expect(held()).not.toContain('S24');
      expect(held()).toContain('S05');

      await scrollTo(rendered, 1100);

      await waitFor(() => expect(held()).toContain('S24'));
      expect(held()).not.toContain('S05');
      expect(held().length).toBeLessThanOrEqual(15);
    });

    it('keeps the price of a row that scrolled away and shows it again on return', async () => {
      const { app } = setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      await waitFor(() => expect(rendered.getByText('S01')).toBeTruthy());
      await app.becomeReady();
      await reportLayout(rendered, ['S01']);
      const mounted = rendered.queryAllByText(/^S\d\d$/).map((node) => String(node.props.children));
      await reportLayout(rendered, mounted);
      await app.deliver({
        type: 'quotes',
        data: [
          createLiveQuote({
            symbol: symbol('S05'),
            price: 55.55,
            asOf: unixMilliseconds(1797584400000),
          }),
        ],
      });
      await waitFor(() => expect(rendered.getByText('$55.55')).toBeTruthy());

      await scrollTo(rendered, 1100);
      await waitFor(() => expect(rendered.queryByText('S05')).toBeNull());
      expect(rendered.queryByText('$55.55')).toBeNull();

      await scrollTo(rendered, 0);
      await waitFor(() => expect(rendered.getByText('S05')).toBeTruthy());
      // The backend hasn't answered the new subscription yet. The price is the kept one.
      expect(rendered.getByText('$55.55')).toBeTruthy();
    });

    it('shows only the watchlist rows after a tab switch', async () => {
      const { app, held } = setup();
      const user = userEvent.setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      const { getByRole, getByText } = rendered;
      await waitFor(() => expect(getByText('S01')).toBeTruthy());
      await app.becomeReady();
      await settlePromises();

      await user.press(getByRole('tab', { name: 'Watchlist' }));
      await waitFor(() => expect(getByText('W01')).toBeTruthy());
      await reportLayout(rendered, ['W01']);
      expect(held()).toEqual(names('W', 3));
    });

    it('asks for nothing while another page covers it', async () => {
      const { app, held } = setup();
      const { getByText, rerender } = await render(<TradeScreen isFocused={false} />, {
        wrapper: wrap(app.wrapper),
      });
      await waitFor(() => expect(getByText('S01')).toBeTruthy());
      await app.becomeReady();
      await settlePromises();
      expect(held()).toEqual([]);

      await rerender(<TradeScreen isFocused />);
      await settlePromises();
      expect(held().length).toBeGreaterThan(0);
    });
  });

  it('says when the ranking is unavailable', async () => {
    const app = createTestApplication();
    app.backend.reply('GET /v1/instruments', 200, degradedInstrumentsResponse);
    const { getByText } = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
    await waitFor(() => expect(getByText('Most active is unavailable.')).toBeTruthy());
  });

  it('shows a dash until a price arrives', async () => {
    const app = createTestApplication();
    const { getByText } = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
    await waitFor(() => expect(getByText('NVDA')).toBeTruthy());
    expect(getByText('–')).toBeTruthy();
    await settlePromises();
  });
});
