import { flattenBars } from '@/domain/history/flatten-bars';
import { createBar, createBarsPage } from '@test/fixtures/domain';

const times = (bars: readonly { time: number }[]) => bars.map((bar) => bar.time);

describe('flattenBars', () => {
  it('returns nothing for no pages or empty pages', () => {
    expect(flattenBars([])).toEqual([]);
    expect(flattenBars([createBarsPage(0, 100, [])])).toEqual([]);
  });

  it('puts bars in time order, whatever the page order', () => {
    const newer = createBarsPage(200, 400, [createBar(200), createBar(300)]);
    const older = createBarsPage(0, 200, [createBar(0), createBar(100)]);

    expect(times(flattenBars([newer, older]))).toEqual([0, 100, 200, 300]);
    expect(times(flattenBars([older, newer]))).toEqual([0, 100, 200, 300]);
  });

  it('keeps one bar per time, from the later window', () => {
    const newer = createBarsPage(100, 300, [createBar(100, { close: 2 }), createBar(200)]);
    const older = createBarsPage(0, 200, [createBar(0), createBar(100, { close: 1 })]);

    for (const pages of [[newer, older], [older, newer]]) {
      const bars = flattenBars(pages);
      expect(times(bars)).toEqual([0, 100, 200]);
      expect(bars[1]?.close).toBe(2);
    }
  });

  it('leaves the pages unchanged', () => {
    const points = Object.freeze([createBar(200), createBar(300)]);
    const pages = Object.freeze([
      createBarsPage(200, 400, points),
      createBarsPage(0, 200, [createBar(0)]),
    ]);

    expect(flattenBars(pages)).toHaveLength(3);
    expect(pages[0]?.points).toBe(points);
  });
});
