import { captureViewport, restoreViewport } from '@/components/chart/viewport-anchor';

const times = [400, 500, 600, 700, 800];

describe('the viewport', () => {
  it('captures the first candle in view and the exact range', () => {
    expect(captureViewport(times, { from: 1.25, to: 3.5 })).toEqual({
      logicalRange: { from: 1.25, to: 3.5 },
      anchorIndex: 2,
      anchorTime: 600,
      lastIndex: 4,
      isAtLiveEdge: false,
    });
  });

  it('has nothing to hold without candles or a range', () => {
    expect(captureViewport([], { from: 0, to: 1 })).toBeNull();
    expect(captureViewport(times, null)).toBeNull();
  });

  it('keeps the candle and the fraction, by the real change of index', () => {
    const anchor = captureViewport(times, { from: 1.25, to: 3.5 })!;
    // Three candles arrived, but one of them was already loaded.
    expect(restoreViewport(anchor, [200, 300, ...times])).toEqual({ from: 3.25, to: 5.5 });
  });

  it('does not move when candles are added after the view', () => {
    const anchor = captureViewport(times, { from: 1.25, to: 3.5 })!;
    expect(restoreViewport(anchor, [...times, 900])).toEqual({ from: 1.25, to: 3.5 });
  });

  it('follows the newest candle when it was in view', () => {
    const anchor = captureViewport(times, { from: 2, to: 4.5 })!;
    expect(restoreViewport(anchor, [300, ...times, 900])).toEqual({ from: 4, to: 6.5 });
  });

  it('uses the next candle when the one in view is gone', () => {
    const anchor = captureViewport(times, { from: 1.25, to: 3.5 })!;
    expect(restoreViewport(anchor, [300, 400, 500, 700, 800])).toEqual({ from: 2.25, to: 4.5 });
  });

  it('holds the nearest candle when the view is outside the candles', () => {
    expect(captureViewport(times, { from: -6, to: -1 })).toMatchObject({ anchorIndex: 0 });
    expect(captureViewport(times, { from: 9, to: 12 })).toMatchObject({ anchorIndex: 4 });
  });
});
