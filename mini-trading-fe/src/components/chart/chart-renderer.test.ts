import { createChartRenderer } from '@/components/chart/chart-renderer';
import type { ChartBatch } from '@/domain/chart/chart-batch';
import { toChartPoints } from '@/domain/chart/to-chart-points';
import { createFakeChart } from '@test/fakes/fake-chart';
import { createBarSeries, FIVE_MINUTES, OPEN_TIME, point } from '@test/fixtures/chart';

const replace = (count: number, overrides: Partial<ChartBatch & { kind: 'replace' }> = {}): ChartBatch => ({
  kind: 'replace',
  datasetId: 'AAPL|1D|1',
  selection: 'AAPL|1D',
  isIntraday: true,
  points: toChartPoints(createBarSeries(count, OPEN_TIME)),
  ...overrides,
});
const update = (kind: 'updateLast' | 'updateHistorical', time: number, datasetId = 'AAPL|1D|1'): ChartBatch => ({
  kind: 'update',
  datasetId,
  operations: [{ kind, point: point(time, [1, 2, 1, 2]) }],
});

/** When `count` candles start. */
const firstTimeOf = (count: number) => OPEN_TIME - (count - 1) * FIVE_MINUTES;

function setUp(count = 100) {
  const fake = createFakeChart();
  const container = document.createElement('div');
  const onNearHistoryStart = jest.fn<Promise<boolean>, [string]>().mockResolvedValue(true);
  const onOpenAttribution = jest.fn();
  const onHistoryEdge = jest.fn();
  const renderer = createChartRenderer({
    chart: fake.chart,
    series: fake.series,
    container,
    onNearHistoryStart,
    onOpenAttribution,
    onHistoryEdge,
  });
  renderer.setOlderKey('page-1', firstTimeOf(count));
  if (count > 0) renderer.apply(replace(count));
  const touch = () => container.dispatchEvent(new Event('touchmove'));
  /** A person moves the view. */
  const drag = (from: number, to = from + 40) => {
    touch();
    fake.moveTo({ from, to });
  };
  const asked = () => onNearHistoryStart.mock.calls.map(([key]) => key);
  return {
    ...fake, container, renderer, touch, drag, asked, onOpenAttribution, onHistoryEdge, onNearHistoryStart,
  };
}

describe('drawing', () => {
  it('fits a new selection once, and draws its candles', () => {
    const { calls, data } = setUp(3);
    expect(calls).toEqual(['setData 3', 'fitContent']);
    expect(data()).toEqual(toChartPoints(createBarSeries(3, OPEN_TIME)));
  });

  it('clears the old candles at once, then fits the new selection when it has loaded', () => {
    const { calls, renderer, data } = setUp(3);
    calls.length = 0;
    renderer.apply(replace(0, { datasetId: 'MSFT|1D|1', selection: 'MSFT|1D' }));
    expect(data()).toEqual([]);
    renderer.apply(replace(5, { datasetId: 'MSFT|1D|1', selection: 'MSFT|1D' }));
    expect(calls).toEqual(['setData 0', 'setData 5', 'fitContent']);
  });

  it('updates the newest candle, adds one, and corrects an earlier one in place', () => {
    const { calls, renderer } = setUp(3);
    calls.length = 0;
    renderer.apply(update('updateLast', OPEN_TIME));
    renderer.apply(update('updateLast', OPEN_TIME + 300));
    renderer.apply(update('updateHistorical', OPEN_TIME - 300));
    expect(calls).toEqual([
      `update ${OPEN_TIME}`,
      `update ${OPEN_TIME + 300}`,
      `updateHistorical ${OPEN_TIME - 300}`,
    ]);
  });

  it('ignores an update for another dataset', () => {
    const { calls, renderer } = setUp(3);
    calls.length = 0;
    renderer.apply(update('updateLast', OPEN_TIME, 'AAPL|1D|0'));
    expect(calls).toEqual([]);
  });

  it('releases the listener and the chart', () => {
    const { renderer, listenerCount, isRemoved, container, onOpenAttribution } = setUp();
    renderer.dispose();
    expect(listenerCount()).toBe(0);
    expect(isRemoved()).toBe(true);
    const link = container.appendChild(document.createElement('a'));
    link.click();
    expect(onOpenAttribution).not.toHaveBeenCalled();
  });

  it('opens the attribution link through the app, not inside the chart', () => {
    const { container, onOpenAttribution } = setUp();
    const link = container.appendChild(document.createElement('a'));
    const click = new MouseEvent('click', { bubbles: true, cancelable: true });
    link.dispatchEvent(click);
    expect(click.defaultPrevented).toBe(true);
    expect(onOpenAttribution).toHaveBeenCalledTimes(1);
  });
});

describe('position and zoom', () => {
  it('stay on the same candle when older ones are added', () => {
    const { renderer, drag, data, range, calls } = setUp(100);
    drag(5.25, 45.5);
    const seen = data()[6]?.time;
    calls.length = 0;
    renderer.apply(replace(160));
    expect(range()).toEqual({ from: 65.25, to: 105.5 });
    expect(data()[66]?.time).toBe(seen);
    expect(calls).not.toContain('fitContent');
  });

  it('do not follow a new candle while reading the past', () => {
    const { renderer, drag, range } = setUp(100);
    drag(20, 60);
    renderer.apply(update('updateLast', OPEN_TIME + 300));
    expect(range()).toEqual({ from: 20, to: 60 });
  });

  it('follow a new candle at the live edge', () => {
    const { renderer, drag, range } = setUp(100);
    drag(60, 100);
    renderer.apply(update('updateLast', OPEN_TIME + 300));
    expect(range()).toEqual({ from: 61, to: 101 });
  });
});

describe('asking for older candles', () => {
  it('allows another drag if the bridge declines or fails to deliver the request', async () => {
    const { drag, asked, onNearHistoryStart } = setUp();
    onNearHistoryStart.mockResolvedValueOnce(false).mockRejectedValueOnce(new Error('Disconnected'));
    drag(20);
    drag(6);
    await Promise.resolve();
    drag(5);
    await Promise.resolve();
    drag(4);
    await Promise.resolve();
    drag(3);
    expect(asked()).toEqual(['page-1', 'page-1', 'page-1']);
  });

  it('accepts deliberate iOS overscroll even when the logical range is clamped', () => {
    const { container, asked } = setUp(2);
    const touch = (type: string, clientX: number, clientY: number) =>
      container.dispatchEvent(Object.assign(new Event(type), { touches: [{ clientX, clientY }] }));
    touch('touchstart', 20, 20);
    touch('touchmove', 23, 60);
    expect(asked()).toEqual([]);
    touch('touchstart', 20, 20);
    touch('touchmove', 40, 23);
    touch('touchmove', 80, 24);
    expect(asked()).toEqual(['page-1']);
  });

  it('reports the oldest visible timestamp only on reaching the edge and clears it on leaving', () => {
    const { renderer, drag, onHistoryEdge } = setUp(100);
    renderer.setOlderKey(null, firstTimeOf(100));
    expect(onHistoryEdge).not.toHaveBeenCalled();
    drag(-1);
    drag(-2);
    drag(5);
    expect(onHistoryEdge.mock.calls).toEqual([[firstTimeOf(100)], [null]]);
  });

  it('accepts another drag after the price scale changed width', () => {
    const { resize, drag, asked } = setUp(100);
    resize(310, { from: 9, to: 30 });
    drag(7);
    expect(asked()).toEqual(['page-1']);
  });

  it('asks at nine candles before the view, not at ten', () => {
    const { drag, asked } = setUp(100);
    drag(10);
    expect(asked()).toEqual([]);
    drag(9.9);
    expect(asked()).toEqual(['page-1']);
  });

  it('asks once however often the view moves, and again for the next page', () => {
    const { drag, asked, renderer } = setUp(100);
    for (const from of [8, 7, 6, 5]) drag(from);
    expect(asked()).toEqual(['page-1']);

    renderer.setOlderKey(null, null);
    drag(4);
    renderer.apply(replace(101));
    renderer.setOlderKey('page-2', firstTimeOf(101));
    expect(asked()).toEqual(['page-1']);
    drag(3);
    expect(asked()).toEqual(['page-1', 'page-2']);
  });

  it('waits for the candles that the next page comes before, which can arrive after its key', () => {
    const { drag, asked, renderer } = setUp(100);
    drag(20);
    drag(8);
    renderer.setOlderKey('page-2', firstTimeOf(190));
    // The same drag goes on, over the old candles.
    drag(3);
    expect(asked()).toEqual(['page-1']);
    renderer.apply(replace(190));
    drag(60);
    drag(5);
    expect(asked()).toEqual(['page-1', 'page-2']);
  });

  it('can ask again at once after an older page that was empty', () => {
    const { drag, asked, renderer } = setUp(100);
    drag(20);
    drag(8);
    renderer.setOlderKey('page-2', firstTimeOf(100));
    drag(3);
    expect(asked()).toEqual(['page-1', 'page-2']);
  });

  it('can ask for the same page again after it was withdrawn', () => {
    const { drag, asked, renderer } = setUp(100);
    drag(20);
    drag(8);
    renderer.setOlderKey(null, null);
    renderer.setOlderKey('page-1', firstTimeOf(100));
    drag(7);
    expect(asked()).toEqual(['page-1', 'page-1']);
  });

  it('works for a series that is shorter than the screen', () => {
    const { drag, asked } = setUp(3);
    drag(-4, 2.5);
    expect(asked()).toEqual(['page-1']);
  });

  it.each([
    ['the first fit', () => {}],
    [
      'a resize',
      ({ touch, resize }: ReturnType<typeof setUp>) => {
        touch();
        resize(600, { from: -30, to: 100 });
      },
    ],
    [
      'adding older candles',
      ({ renderer, touch }: ReturnType<typeof setUp>) => {
        touch();
        renderer.apply(replace(103));
      },
    ],
    [
      'a new live candle',
      ({ renderer, touch }: ReturnType<typeof setUp>) => {
        touch();
        renderer.apply(update('updateLast', OPEN_TIME + 300));
      },
    ],
    ['moving towards now', ({ drag }: ReturnType<typeof setUp>) => drag(5)],
    [
      'a view without a range',
      ({ touch, moveTo }: ReturnType<typeof setUp>) => {
        touch();
        moveTo(null);
      },
    ],
  ])('does not happen because of %s', (_case, act) => {
    const harness = setUp(100);
    act(harness);
    expect(harness.asked()).toEqual([]);
  });

  it('does not happen without candles or without an older page', () => {
    const empty = setUp(0);
    empty.moveTo({ from: 5, to: 9 });
    empty.drag(-5);
    expect(empty.asked()).toEqual([]);

    const ended = setUp(100);
    ended.renderer.setOlderKey(null, null);
    ended.drag(-5);
    expect(ended.asked()).toEqual([]);
  });
});
