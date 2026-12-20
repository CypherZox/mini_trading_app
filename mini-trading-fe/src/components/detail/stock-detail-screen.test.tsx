import { render, userEvent, waitFor } from '@testing-library/react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { useState, type PropsWithChildren } from 'react';
import { Button } from 'react-native';

import { StockDetailScreen, SymbolNotFound } from '@/components/detail/stock-detail-screen';
import { unixMilliseconds } from '@/domain/time';
import { createLiveQuote, symbol } from '@test/fixtures/domain';
import { createTestApplication } from '@test/helpers/application';
import { settlePromises } from '@test/helpers/settle';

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
      <StockDetailScreen symbol={NVDA} onBack={jest.fn()} />,
      { wrapper: wrap(app.wrapper) },
    );

    expect(getByText('NVDA')).toBeTruthy();
    expect(getByText('Open')).toBeTruthy();
    expect(getByText('Day high')).toBeTruthy();
    expect(getByText('Day low')).toBeTruthy();
    expect(getByText('Prev. close')).toBeTruthy();
    expect(getByText('Volume')).toBeTruthy();
    expect(getByText('Market cap')).toBeTruthy();
    expect(getByTestId('chart-area').children).toHaveLength(0);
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
      <StockDetailScreen symbol={BRK} onBack={jest.fn()} />,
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
        <StockDetailScreen symbol={NVDA} onBack={() => setOpen(false)} />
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

  it('selects a period', async () => {
    const app = createTestApplication();
    const user = userEvent.setup();
    const { getAllByRole, getByRole } = await render(
      <StockDetailScreen symbol={NVDA} onBack={jest.fn()} />,
      { wrapper: wrap(app.wrapper) },
    );

    expect(getAllByRole('tab').map((tab) => tab.props.accessibilityLabel ?? '')).toHaveLength(6);
    expect(getByRole('tab', { name: '15m', selected: true })).toBeTruthy();
    await user.press(getByRole('tab', { name: '1H' }));
    expect(getByRole('tab', { name: '1H', selected: true })).toBeTruthy();
    expect(getByRole('tab', { name: '15m', selected: false })).toBeTruthy();
    await settlePromises();
  });

  it('goes back', async () => {
    const app = createTestApplication();
    const onBack = jest.fn();
    const user = userEvent.setup();
    const { getByRole } = await render(<StockDetailScreen symbol={NVDA} onBack={onBack} />, {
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
      <StockDetailScreen symbol={NVDA} onBack={jest.fn()} />,
      { wrapper: wrap(app.wrapper) },
    );

    await user.press(await findByRole('button', { name: 'Add to watchlist' }));
    await waitFor(() => expect(app.backend.count('PUT /v1/watchlist/NVDA')).toBe(1));
    await user.press(await findByRole('button', { name: 'Remove from watchlist' }));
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
