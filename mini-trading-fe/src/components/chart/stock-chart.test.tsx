import { act, render, userEvent } from '@testing-library/react-native';
import { openBrowserAsync } from 'expo-web-browser';

import { StockChart } from '@/components/chart/stock-chart';
import type { StockChartData } from '@/hooks/chart/use-stock-chart';
import { AppError } from '@/shared/errors/app-error';
import { color, radius, space } from '@/theme/tokens';
import { chartDom } from '@test/fakes/fake-chart-dom';
import { createBarSeries, OPEN_TIME } from '@test/fixtures/chart';
import { symbol } from '@test/fixtures/domain';

jest.mock('@/components/chart/stock-chart-dom', () =>
  jest.requireActual('@test/fakes/fake-chart-dom'),
);
jest.mock('expo-web-browser', () => ({ openBrowserAsync: jest.fn(async () => {}) }));

const LIVE = { connection: 'live', candles: 'available', recovery: 'none' } as const;
const failure = new AppError({ kind: 'network', code: 'offline', message: 'No' });

afterEach(() => chartDom.reset());

async function setUp(overrides: Partial<StockChartData> = {}) {
  const chart: StockChartData = {
    bars: createBarSeries(3, OPEN_TIME),
    isLoading: false,
    error: null,
    hasOlder: true,
    isLoadingOlder: false,
    olderError: null,
    isFetching: false,
    olderKey: 'AAPL|1D|1',
    attach: jest.fn(() => () => {}),
    loadOlder: jest.fn(),
    reload: jest.fn(),
    live: LIVE,
    ...overrides,
  };
  const show = (next: StockChartData) => (
    <StockChart symbol={symbol('AAPL')} period="1D" chart={next} />
  );
  const screen = await render(show(chart));
  const user = userEvent.setup();
  return {
    ...screen,
    chart,
    press: (name: string) => user.press(screen.getByRole('button', { name })),
    update: (next: Partial<StockChartData>) => screen.rerender(show({ ...chart, ...next })),
    becomeReady: () => act(async () => chartDom.props?.onReady()),
  };
}

describe('states', () => {
  it('shows loading until there is history and a chart to draw on', async () => {
    const { getByLabelText, queryByLabelText, update, becomeReady } = await setUp({
      bars: undefined,
      isLoading: true,
      olderKey: null,
    });
    expect(getByLabelText('Loading chart')).toBeTruthy();
    await update({ bars: createBarSeries(3, OPEN_TIME), isLoading: false });
    expect(getByLabelText('Loading chart')).toBeTruthy();
    await becomeReady();
    expect(queryByLabelText('Loading chart')).toBeNull();
  });

  it('says when there is no history at all', async () => {
    const { getByText, queryByRole, becomeReady, queryByText } = await setUp({
      bars: [],
      hasOlder: false,
      olderKey: null,
    });
    await becomeReady();
    expect(getByText('No price history')).toBeTruthy();
    expect(queryByRole('button', { name: 'Load older' })).toBeNull();
    expect(queryByText('No older prices')).toBeNull();
  });

  it('offers older history when only the first window is empty', async () => {
    const { getByText, press, chart, becomeReady } = await setUp({ bars: [], olderKey: null });
    await becomeReady();
    expect(getByText('No prices in this period')).toBeTruthy();
    await press('Load older');
    expect(chart.loadOlder).toHaveBeenCalledTimes(1);
  });

  it('offers to try again when history fails', async () => {
    const { getByText, press, chart, becomeReady } = await setUp({
      bars: undefined,
      error: failure,
      olderKey: null,
    });
    await becomeReady();
    expect(getByText("Couldn't load the chart")).toBeTruthy();
    await press('Try again');
    expect(chart.reload).toHaveBeenCalledTimes(1);
  });

  it('keeps the candles when loading them again fails', async () => {
    const { queryByText, becomeReady } = await setUp({ error: failure });
    await becomeReady();
    expect(queryByText("Couldn't load the chart")).toBeNull();
  });

  it('keeps the frame of the design in every state', async () => {
    const { getByTestId, update } = await setUp({ bars: undefined, isLoading: true });
    const frame = {
      height: space.chartHeight,
      borderRadius: radius.card,
      borderWidth: 1,
      borderColor: color.border,
      backgroundColor: color.chartSurface,
    };
    expect(getByTestId('chart-area')).toHaveStyle(frame);
    for (const next of [{}, { bars: [] }, { bars: undefined, error: failure }]) {
      await update(next);
      expect(getByTestId('chart-area')).toHaveStyle(frame);
    }
  });
});

describe('live states', () => {
  it.each([
    ['Connecting to live prices…', { connection: 'connecting' }],
    ['Live updates paused', { connection: 'interrupted' }],
    ['Catching up…', { recovery: 'loading' }],
    ['Some recent candles may be missing', { recovery: 'failed' }],
    ['Live candles unavailable', { candles: 'refused' }],
    ['No live prices for this symbol', { candles: 'unavailable' }],
  ] as const)('says "%s" over the candles', async (text, live) => {
    const { getByText, queryByText, queryByLabelText, update, becomeReady } = await setUp();
    await becomeReady();
    expect(queryByText(text)).toBeNull();
    await update({ live: { ...LIVE, ...live } });
    expect(getByText(text)).toBeTruthy();
    expect(queryByLabelText('Loading chart')).toBeNull();
  });

  it('does not promise to catch up while the connection is away', async () => {
    const { getByText, queryByText } = await setUp({
      live: { connection: 'interrupted', candles: 'available', recovery: 'loading' },
    });
    expect(getByText('Live updates paused')).toBeTruthy();
    expect(queryByText('Catching up…')).toBeNull();
  });

  it('shows a refusal together with a failed older page', async () => {
    const { getByText } = await setUp({ live: { ...LIVE, candles: 'refused' }, olderError: failure });
    expect(getByText('Live candles unavailable')).toBeTruthy();
    expect(getByText("Couldn't load older prices")).toBeTruthy();
  });

  it('says nothing about the connection for a symbol without live prices', async () => {
    const { queryByText } = await setUp({
      live: { connection: 'interrupted', candles: 'unavailable', recovery: 'none' },
    });
    expect(queryByText('Live updates paused')).toBeNull();
  });
});

describe('a chart that cannot be drawn', () => {
  it('says so, stops sending to it, and makes a new one on request', async () => {
    const detach = jest.fn();
    const attach = jest.fn(() => detach);
    const { getByText, queryByText, queryByTestId, getByTestId, press, becomeReady } = await setUp({
      attach,
    });
    await becomeReady();
    await act(async () => chartDom.props?.onRendererFailure());
    expect(getByText("The chart couldn't be drawn")).toBeTruthy();
    expect(detach).toHaveBeenCalledTimes(1);
    expect(queryByTestId('chart-dom')).toBeNull();
    expect(getByTestId('chart-area')).toHaveStyle({ height: space.chartHeight });

    await press('Try again');
    expect(queryByText("The chart couldn't be drawn")).toBeNull();
    expect(getByTestId('chart-dom')).toBeTruthy();
    await becomeReady();
    expect(attach).toHaveBeenCalledTimes(2);
  });
});

describe('accessibility', () => {
  it('describes the loaded history in words, and not each live price', async () => {
    const { getByRole, update } = await setUp();
    const image = getByRole('image', {
      name: 'AAPL price chart, 1 day. 3 candles. Lowest $9.00, highest $12.00, last close $11.00.',
    });
    expect(image.props.accessibilityLiveRegion).toBeUndefined();
    await update({ bars: [] });
    expect(getByRole('image', { name: 'AAPL price chart, 1 day. No candles.' })).toBeTruthy();
  });

  it('announces a status when it appears', async () => {
    const { getByText } = await setUp({ live: { ...LIVE, connection: 'interrupted' } });
    expect(getByText('Live updates paused').parent).toHaveProp('accessibilityLiveRegion', 'polite');
  });
});

describe('the chart', () => {
  it('receives candles only once it is ready, and again after it was reloaded', async () => {
    const detach = jest.fn();
    const attach = jest.fn((_listener: unknown) => detach);
    const { becomeReady, unmount } = await setUp({ attach });
    expect(attach).not.toHaveBeenCalled();
    await becomeReady();
    expect(attach).toHaveBeenCalledTimes(1);
    const send = attach.mock.lastCall?.[0] as (batch: unknown) => void;
    send({ kind: 'update', datasetId: 'a', operations: [] });
    expect(chartDom.batches).toHaveLength(1);

    await becomeReady();
    expect(detach).toHaveBeenCalledTimes(1);
    expect(attach).toHaveBeenCalledTimes(2);
    await unmount();
    expect(detach).toHaveBeenCalledTimes(2);
  });

  it('shows the notice and opens TradingView from it and from the logo', async () => {
    const { getByRole } = await setUp();
    const link = getByRole('link', { name: /TradingView Lightweight Charts™ Copyright \(c\) 2025/ });
    await userEvent.setup().press(link);
    await act(async () => chartDom.props?.onOpenAttribution());
    expect(openBrowserAsync).toHaveBeenCalledTimes(2);
    expect(openBrowserAsync).toHaveBeenLastCalledWith('https://www.tradingview.com/');
  });

  it('leaves vertical scrolling to the page', async () => {
    await setUp();
    expect(chartDom.props?.dom).toMatchObject({ scrollEnabled: false });
  });

  it('keeps Expo’s WebView, which has the bridge before the page starts on Android', async () => {
    await setUp();
    expect(chartDom.props?.dom).not.toHaveProperty('useExpoDOMWebView');
  });
});

describe('older history', () => {
  it('is loaded when the chart asks for the page that is next now', async () => {
    const { chart } = await setUp();
    await act(async () => chartDom.props?.onNearHistoryStart('AAPL|1D|1'));
    expect(chart.loadOlder).toHaveBeenCalledTimes(1);
  });

  it('is not loaded for a question that is out of date', async () => {
    const { chart, update } = await setUp();
    await act(async () => chartDom.props?.onNearHistoryStart('MSFT|1D|1'));
    await update({ olderKey: null, isLoadingOlder: true });
    await act(async () => chartDom.props?.onNearHistoryStart('AAPL|1D|1'));
    expect(chart.loadOlder).not.toHaveBeenCalled();
  });

  it('shows loading, a failure with another try, and the end', async () => {
    const { getByText, queryByText, update, press, chart, becomeReady } = await setUp();
    await becomeReady();
    await update({ isLoadingOlder: true, olderKey: null });
    expect(getByText('Loading older prices…')).toBeTruthy();

    await update({ olderError: failure, olderKey: null });
    expect(queryByText('Loading older prices…')).toBeNull();
    expect(getByText("Couldn't load older prices")).toBeTruthy();
    await press('Try again');
    expect(chart.loadOlder).toHaveBeenCalledTimes(1);

    await update({ hasOlder: false, olderKey: null });
    expect(queryByText('No older prices')).toBeNull();
    await act(async () => chartDom.props?.onHistoryEdge(chart.bars![0]!.time));
    expect(getByText('No older prices')).toBeTruthy();
    await act(async () => chartDom.props?.onHistoryEdge(null));
    expect(queryByText('No older prices')).toBeNull();
  });
});
