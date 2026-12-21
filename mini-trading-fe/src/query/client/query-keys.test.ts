import { unixSeconds } from '@/domain/time';
import { queryKeys } from '@/query/client/query-keys';
import { symbol } from '@test/fixtures/domain';

describe('queryKeys', () => {
  it('identifies each kind of data', () => {
    expect(queryKeys.instruments()).toEqual(['instruments']);
    expect(queryKeys.watchlist()).toEqual(['watchlist']);
    expect(queryKeys.bars(symbol('brk.b'), '1D')).toEqual(['bars', 'BRK.B', '1D']);
    const window = { resolution: '1Min', from: unixSeconds(60), to: unixSeconds(120) } as const;
    expect(queryKeys.barWindow(symbol('brk.b'), window)).toEqual(['bars', 'BRK.B', '1Min', 60, 120]);
  });

  it('accepts only normalized symbols', () => {
    // @ts-expect-error Unvalidated text could create a second entry for the same symbol.
    expect(queryKeys.bars('brk.b', '1D')).toBeDefined();
  });
});
