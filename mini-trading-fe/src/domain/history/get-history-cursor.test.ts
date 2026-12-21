import { getHistoryCursor } from '@/domain/history/get-history-cursor';
import { createBarsPage } from '@test/fixtures/domain';

describe('getHistoryCursor', () => {
  const empty = createBarsPage(1000, 1600, []);

  it('uses the returned start even when a period has no candles', () => {
    expect(getHistoryCursor({ ...empty, hasMore: true })).toEqual({
      resolution: '5Min',
      before: 1000,
    });
  });

  it('stops when the server reports the end', () => {
    expect(getHistoryCursor({ ...empty, hasMore: false })).toBeUndefined();
  });

  it('never pages a resolution reserved for explicit windows', () => {
    expect(getHistoryCursor({ ...empty, resolution: '1Min', hasMore: true })).toBeUndefined();
  });
});
