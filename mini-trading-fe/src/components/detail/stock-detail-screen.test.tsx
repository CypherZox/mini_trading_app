import { act, render, userEvent, waitFor } from '@testing-library/react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { useState, type PropsWithChildren } from 'react';
import { Button } from 'react-native';

import type { FetchResponse } from '@/api/http/http-transport';
import { StockDetailScreen, SymbolNotFound } from '@/components/detail/stock-detail-screen';
import { unixMilliseconds } from '@/domain/time';
import { chartDom } from '@test/fakes/fake-chart-dom';
import { jsonResponse } from '@test/fakes/fake-fetch';
import { periodBarsResponse } from '@test/fixtures/api-responses';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createTestApplication } from '@test/helpers/application';
import { createDeferred } from '@test/helpers/deferred';
import { settlePromises } from '@test/helpers/settle';

jest.mock('@/components/chart/stock-chart-dom', () =>
  jest.requireActual('@test/fakes/fake-chart-dom'),
);
afterEach(() => chartDom.reset());

const NVDA = symbol('NVDA');
const BRK = symbol('BRK.B');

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

describe('StockDetailScreen', () => {
  it('shows the live price, the move and the stats for a ranked symbol', async () => {
    const app = createTestApplication();
    const { getByText, getAllByText, getByTestId, queryByText } = await render(
      <StockDetailScreen symbol={NVDA} onBack={jest.fn()} isFocused />,
      { wrapper: wrap(app.wrapper) },
    );

    expect(getByText('NVDA')).toBeTruthy();
    expect(getByText('Open')).toBeTruthy();
    expect(getByText('Day high')).toBeTruthy();
    expect(getByText('Day low')).toBeTruthy();
    expect(getByText('Prev. close')).toBeTruthy();
    expect(getByText('Volume')).toBeTruthy();
    expect(getByText('Market cap')).toBeTruthy();
    expect(getByTestId('chart-area')).toBeTruthy();
    expect(getByTestId('chart-dom')).toBeTruthy();
    expect(queryByText('Buy')).toBeNull();
    expect(queryByText('Sell')).toBeNull();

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
    expect(getByText('−$3.14 (2.33%)')).toBeTruthy();
    expect(getByText('Today')).toBeTruthy();
    expect(getByText('$134.56')).toBeTruthy();
    await waitFor(() => expect(getByText('182M')).toBeTruthy());
    // Open, Day high, Day low and Market cap have no backend source yet.
    expect(getAllByText('–')).toHaveLength(4);
  });

  it('shows dashes until a price arrives and the volume of an unranked symbol', async () => {
    const app = createTestApplication();
    const { getAllByText, queryByText } = await render(
      <StockDetailScreen symbol={BRK} onBack={jest.fn()} isFocused />,
      { wrapper: wrap(app.wrapper) },
    );
    await settlePromises();

    // Price, Open, Day high, Day low, Prev. close, Volume, Market cap.
    expect(getAllByText('–')).toHaveLength(7);
    expect(queryByText('Today')).toBeNull();
  });

  it('subscribes to the symbol while it is open and releases it on leaving', async () => {
    function Host() {
      const [open, setOpen] = useState(true);
      return open ? (
        <StockDetailScreen symbol={NVDA} onBack={() => setOpen(false)} isFocused />
      ) : (
        <Button title="Left" onPress={() => undefined} />
      );
    }
    const app = createTestApplication();
    const user = userEvent.setup();
    const { getByRole, getByText } = await render(<Host />, { wrapper: wrap(app.wrapper) });
    await app.becomeReady();

    const sent = () => app.subscriptions() as { type: string; symbols: string[] }[];
    const symbolsOf = (type: string) =>
      sent()
        .filter((message) => message.type === type)
        .flatMap((message) => message.symbols);
    expect(symbolsOf('subscribe')).toEqual(['NVDA']);

    await user.press(getByRole('button', { name: 'Back' }));
    await settlePromises();
    expect(getByText('Left')).toBeTruthy();
    expect(symbolsOf('unsubscribe')).toEqual(['NVDA']);
  });

  describe('the chart', () => {
    const BARS = 'GET /v1/instruments/NVDA/bars';
    const requested = (app: ReturnType<typeof createTestApplication>) =>
      app.backend.urls.filter((url) => url.includes('/bars')).map((url) => url.split('?')[1]);

    async function open() {
      const app = createTestApplication();
      const user = userEvent.setup();
      const screen = await render(<StockDetailScreen symbol={NVDA} onBack={jest.fn()} isFocused />, {
        wrapper: wrap(app.wrapper),
      });
      await app.becomeReady();
      await act(async () => chartDom.props?.onReady());
      const frame = () => act(async () => app.frames.runFrame());
      const select = (name: string) => user.press(screen.getByRole('tab', { name }));
      await waitFor(() => expect(chartDom.props?.olderKey).not.toBeNull());
      await frame();
      return { app, user, frame, select, ...screen };
    }

    it('opens on 1D and draws the history of the selected period', async () => {
      const { app, getAllByRole, getByRole, select, frame } = await open();
      expect(getAllByRole('tab')).toHaveLength(6);
      for (const name of ['1D', '1W', '1M', '3M', '1Y', '5Y']) {
        expect(getByRole('tab', { name, selected: name === '1D' })).toBeTruthy();
      }
      expect(requested(app)[0]).toBe('period=1D');
      expect(chartDom.points()).toHaveLength(1);

      for (const name of ['1W', '1M', '3M', '1Y', '5Y']) {
        await select(name);
        await waitFor(() => expect(requested(app)).toContain(`period=${name}`));
        await waitFor(() => expect(chartDom.props?.olderKey).toBe(`NVDA|${name}|${periodBarsResponse.from}`));
        await frame();
        expect(chartDom.batches.at(-1)).toMatchObject({ selection: `NVDA|${name}` });
        expect(getByRole('tab', { name, selected: true })).toBeTruthy();
      }
    });

    it('ignores a late answer for a period that is no longer selected', async () => {
      const { app, select, frame } = await open();
      const late = createDeferred<FetchResponse>();
      app.backend.replyLater(BARS, late.promise);
      await select('5Y');
      app.backend.reply(BARS, 200, periodBarsResponse);
      await select('1W');
      await waitFor(() => expect(chartDom.props?.olderKey).toBe(`NVDA|1W|${periodBarsResponse.from}`));
      await act(async () => {
        late.resolve(jsonResponse(200, { ...periodBarsResponse, period: '5Y', points: [] }));
        await settlePromises();
      });
      await frame();
      expect(chartDom.batches.at(-1)).toMatchObject({ selection: 'NVDA|1W', points: { length: 1 } });
    });

    it('reuses loaded history, the socket and the subscription when the period changes', async () => {
      const { app, select, frame } = await open();
      const subscribed = app.subscriptions().length;
      await select('1W');
      await waitFor(() => expect(chartDom.props?.olderKey).toBe(`NVDA|1W|${periodBarsResponse.from}`));
      await select('1D');
      await waitFor(() => expect(chartDom.props?.olderKey).toBe(`NVDA|1D|${periodBarsResponse.from}`));
      await frame();
      expect(requested(app).filter((query) => query === 'period=1D')).toHaveLength(1);
      expect(app.sockets.sockets).toHaveLength(1);
      expect(app.subscriptions()).toHaveLength(subscribed);
    });

    it('is not touched by a new header price, which keeps coming while a period loads', async () => {
      const { app, select, findByText } = await open();
      app.backend.replyLater(BARS, new Promise(() => {}));
      await select('5Y');
      const renders = chartDom.renders;
      const deliver = (price: number) =>
        app.deliver({
          type: 'quotes',
          data: [createLiveQuote({ symbol: NVDA, price, asOf: unixMilliseconds(price) })],
        });
      await deliver(131);
      expect(await findByText('$131.00')).toBeTruthy();
      await deliver(132);
      expect(await findByText('$132.00')).toBeTruthy();
      expect(chartDom.renders).toBe(renders);
    });
  });

  it('goes back', async () => {
    const app = createTestApplication();
    const onBack = jest.fn();
    const user = userEvent.setup();
    const { getByRole } = await render(<StockDetailScreen symbol={NVDA} onBack={onBack} isFocused />, {
      wrapper: wrap(app.wrapper),
    });
    await user.press(getByRole('button', { name: 'Back' }));
    expect(onBack).toHaveBeenCalledTimes(1);
    await settlePromises();
  });

  it('adds and removes the symbol from the watchlist', async () => {
    const app = createTestApplication();
    app.backend.reply('GET /v1/watchlist', 200, { items: [] });
    const user = userEvent.setup();
    const { getByRole, findByRole } = await render(
      <StockDetailScreen symbol={NVDA} onBack={jest.fn()} isFocused />,
      { wrapper: wrap(app.wrapper) },
    );

    await user.press(await findByRole('button', { name: 'Add to watchlist', disabled: false }));
    await waitFor(() => expect(app.backend.count('PUT /v1/watchlist/NVDA')).toBe(1));
    await user.press(await findByRole('button', { name: 'Remove from watchlist', disabled: false }));
    await waitFor(() => expect(app.backend.count('DELETE /v1/watchlist/NVDA')).toBe(1));
    expect(getByRole('button', { name: 'Add to watchlist' })).toBeTruthy();
  });
});

describe('SymbolNotFound', () => {
  it('says so and goes back', async () => {
    const onBack = jest.fn();
    const user = userEvent.setup();
    const app = createTestApplication();
    const { getByText, getByRole } = await render(<SymbolNotFound onBack={onBack} />, {
      wrapper: wrap(app.wrapper),
    });
    expect(getByText('Symbol not found')).toBeTruthy();
    await user.press(getByRole('button', { name: 'Back' }));
    expect(onBack).toHaveBeenCalledTimes(1);
  });
});
