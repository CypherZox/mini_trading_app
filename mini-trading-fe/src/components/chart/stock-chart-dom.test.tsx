import { StrictMode, act, createRef, type ReactNode } from 'react';

import StockChartDom, { type StockChartDomRef } from '@/components/chart/stock-chart-dom';
import { toChartPoints } from '@/domain/chart/to-chart-points';
import { createFakeChart } from '@test/fakes/fake-chart';
import { createBarSeries, OPEN_TIME } from '@test/fixtures/chart';

// Loaded like this because React DOM's types aren't installed, and only this file needs them.
const { createRoot } = jest.requireActual<{
  createRoot(container: Element): { render(node: ReactNode): void; unmount(): void };
}>('react-dom/client');

type FakeChart = ReturnType<typeof createFakeChart>;
const mockCharts: FakeChart[] = [];
const mockCreateChart = jest.fn();
const mockAddSeries = jest.fn();
// Virtual, because the package has only an ES module entry, which Jest can't resolve.
jest.mock(
  'lightweight-charts',
  () => ({
    CandlestickSeries: 'candlesticks',
    createChart: (...args: unknown[]) => mockCreateChart(...args),
  }),
  { virtual: true },
);

const theme = {
  background: '#000001',
  text: '#000002',
  grid: '#000003',
  rising: '#000004',
  falling: '#000005',
};
const batch = {
  kind: 'replace',
  datasetId: 'a',
  selection: 'a',
  isIntraday: true,
  points: toChartPoints(createBarSeries(3, OPEN_TIME)),
} as const;

let observers: { callback: () => void; isActive: boolean }[] = [];
let size = { width: 340, height: 260 };

beforeEach(() => {
  mockCharts.length = 0;
  observers = [];
  size = { width: 340, height: 260 };
  mockAddSeries.mockReset();
  mockCreateChart.mockReset().mockImplementation(() => {
    const fake = createFakeChart();
    mockCharts.push(fake);
    mockAddSeries.mockReturnValue(fake.series);
    return { ...fake.chart, addSeries: mockAddSeries };
  });
  Object.assign(globalThis, {
    IS_REACT_ACT_ENVIRONMENT: true,
    ResizeObserver: class {
      private readonly entry;
      constructor(callback: () => void) {
        this.entry = { callback, isActive: false };
        observers.push(this.entry);
      }
      observe() {
        this.entry.isActive = true;
      }
      disconnect() {
        this.entry.isActive = false;
      }
    },
  });
  jest.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => size.width);
  jest.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(() => size.height);
});
afterEach(() => jest.restoreAllMocks());

async function setUp({ isStrict = false } = {}) {
  const actions = {
    onReady: jest.fn(async () => {}),
    onNearHistoryStart: jest.fn(async () => true),
    onHistoryEdge: jest.fn(async () => {}),
    onOpenAttribution: jest.fn(async () => {}),
    onRendererFailure: jest.fn(async () => {}),
  };
  const ref = createRef<StockChartDomRef>();
  const root = createRoot(document.createElement('div'));
  const render = (olderKey: string | null) => {
    const chart = <StockChartDom ref={ref} theme={theme} olderKey={olderKey} firstTime={batch.points[0]!.time} {...actions} />;
    return act(async () => root.render(isStrict ? <StrictMode>{chart}</StrictMode> : chart));
  };
  await render(null);
  return { ...actions, ref, render, unmount: () => act(async () => root.unmount()) };
}

it('draws nothing while React renders on the web server', async () => {
  const { renderToString } = jest.requireActual('react-dom/server');
  expect(
    renderToString(
      <StockChartDom
        ref={createRef()}
        theme={theme}
        olderKey={null}
        firstTime={null}
        onReady={jest.fn()}
        onNearHistoryStart={jest.fn()}
        onHistoryEdge={jest.fn()}
        onOpenAttribution={jest.fn()}
        onRendererFailure={jest.fn()}
      />,
    ),
  ).toContain('<div');
  expect(mockCreateChart).not.toHaveBeenCalled();
});

it('creates one themed candlestick chart that follows its container and keeps the logo', async () => {
  const { onReady } = await setUp();
  expect(mockCreateChart).toHaveBeenCalledTimes(1);
  expect(mockCreateChart.mock.lastCall?.[1]).toMatchObject({
    autoSize: true,
    layout: { attributionLogo: true, textColor: theme.text, background: { color: theme.background } },
    // Leaves vertical movement to the page.
    handleScroll: { vertTouchDrag: false },
  });
  expect(mockAddSeries).toHaveBeenCalledWith(
    'candlesticks',
    expect.objectContaining({
      upColor: theme.rising,
      wickUpColor: theme.rising,
      downColor: theme.falling,
      wickDownColor: theme.falling,
    }),
  );
  expect(onReady).toHaveBeenCalledTimes(1);
});

it('waits for a container with a size', async () => {
  size = { width: 0, height: 0 };
  const { onReady, ref } = await setUp();
  expect(mockCreateChart).not.toHaveBeenCalled();
  // Nothing to draw on yet. The sender replays everything once the chart is ready.
  ref.current?.apply(batch as never);

  size = { width: 340, height: 260 };
  await act(async () => observers.at(-1)?.callback());
  expect(onReady).toHaveBeenCalledTimes(1);
  expect(observers.some(({ isActive }) => isActive)).toBe(false);
  ref.current?.apply(batch as never);
  expect(mockCharts[0]?.data()).toHaveLength(3);
});

it('keeps the chart when its props change', async () => {
  const { render, ref, onNearHistoryStart } = await setUp();
  ref.current?.apply(batch as never);
  await render('page-1');
  await render('page-2');
  expect(mockCreateChart).toHaveBeenCalledTimes(1);

  const container = mockCreateChart.mock.lastCall?.[0] as HTMLElement;
  container.dispatchEvent(new Event('wheel'));
  mockCharts[0]?.moveTo({ from: -3, to: 2 });
  expect(onNearHistoryStart).toHaveBeenCalledWith('page-2');
});

it('reports a chart that cannot start, or cannot draw', async () => {
  mockCreateChart.mockImplementationOnce(() => {
    throw new Error('No canvas');
  });
  const broken = await setUp();
  expect(broken.onRendererFailure).toHaveBeenCalledTimes(1);
  expect(broken.onReady).not.toHaveBeenCalled();

  const { ref, onRendererFailure } = await setUp();
  const [first] = batch.points;
  ref.current?.apply({ ...batch, points: [first, first] } as never);
  expect(onRendererFailure).toHaveBeenCalledTimes(1);
});

it('leaves nothing behind when it unmounts, also in StrictMode', async () => {
  const { unmount } = await setUp({ isStrict: true });
  expect(mockCharts.map((chart) => chart.isRemoved())).toEqual([true, false]);
  await unmount();
  expect(mockCharts.every((chart) => chart.isRemoved() && chart.listenerCount() === 0)).toBe(true);
  expect(observers.some(({ isActive }) => isActive)).toBe(false);
});

it('stops waiting for a size when it unmounts', async () => {
  size = { width: 0, height: 0 };
  const { unmount } = await setUp();
  await unmount();
  expect(observers.some(({ isActive }) => isActive)).toBe(false);
});
