import { act, render, userEvent, waitFor } from '@testing-library/react-native';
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

type Rendered = Awaited<ReturnType<typeof render>>;

async function showVisibleRows(rendered: Rendered, names: readonly string[]) {
  const list = rendered.getByTestId('trade-list');
  await act(() =>
    list.props.onViewableItemsChanged({
      viewableItems: names.map((name) => ({ item: { symbol: symbol(name) } })),
    }),
  );
  await settlePromises();
}

describe('TradeScreen', () => {
  it('shows the ranked list, live price and watchlist mark', async () => {
    const app = createTestApplication();
    app.backend.reply('GET /v1/watchlist', 200, {
      items: [{ symbol: 'NVDA', addedAt: 1797469140059 }],
    });
    const rendered = await render(<TradeScreen />, {
      wrapper: wrap(app.wrapper),
    });
    const { getByText, getByLabelText, queryByText } = rendered;

    await waitFor(() => expect(getByText('NVDA')).toBeTruthy());
    expect(getByText('Most active today')).toBeTruthy();
    expect(getByText('By volume')).toBeTruthy();
    expect(getByText('182M')).toBeTruthy();
    expect(queryByText('BRK.B')).toBeNull();

    await app.becomeReady();
    await showVisibleRows(rendered, ['NVDA']);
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

    it('prefills rows without subscribing until they are visible', async () => {
      const { app, held } = setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      await waitFor(() => expect(rendered.getByText('S10')).toBeTruthy());
      await app.becomeReady();
      expect(rendered.getByTestId('trade-list').props.windowSize).toBe(2);
      expect(held()).toEqual([]);

      await showVisibleRows(rendered, names('S', 10));
      expect(held()).toEqual(names('S', 10));
    });

    it('moves subscriptions when visible rows change', async () => {
      const { app, held } = setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      await waitFor(() => expect(rendered.getByText('S10')).toBeTruthy());
      await app.becomeReady();
      await showVisibleRows(rendered, ['S01', 'S05']);
      expect(held()).toEqual(['S01', 'S05']);

      await showVisibleRows(rendered, ['S08', 'S09']);
      expect(held()).toEqual(['S08', 'S09']);
    });

    it('keeps the last price when a row leaves and becomes visible again', async () => {
      const { app } = setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      await waitFor(() => expect(rendered.getByText('S05')).toBeTruthy());
      await app.becomeReady();
      await showVisibleRows(rendered, ['S05']);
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

      await showVisibleRows(rendered, ['S08']);
      await showVisibleRows(rendered, ['S05']);
      expect(rendered.getByText('$55.55')).toBeTruthy();
    });

    it('shows only the watchlist rows after a tab switch', async () => {
      const { app, held } = setup();
      const user = userEvent.setup();
      const rendered = await render(<TradeScreen />, { wrapper: wrap(app.wrapper) });
      const { getByRole, getByText } = rendered;
      await waitFor(() => expect(getByText('S01')).toBeTruthy());
      await app.becomeReady();
      await showVisibleRows(rendered, ['S01']);

      await user.press(getByRole('tab', { name: 'Watchlist' }));
      await waitFor(() => expect(getByText('W01')).toBeTruthy());
      await showVisibleRows(rendered, names('W', 3));
      expect(held()).toEqual(names('W', 3));
    });

    it('asks for nothing while another page covers it', async () => {
      const { app, held } = setup();
      const rendered = await render(<TradeScreen isFocused={false} />, {
        wrapper: wrap(app.wrapper),
      });
      const { getByText, rerender } = rendered;
      await waitFor(() => expect(getByText('S01')).toBeTruthy());
      await app.becomeReady();
      await showVisibleRows(rendered, ['S01']);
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
