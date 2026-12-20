import { getPreviousWindow } from '@/domain/history/get-previous-window';
import { unixSeconds } from '@/domain/time';

describe('getPreviousWindow', () => {
  it('returns the adjacent window with the same length and resolution', () => {
    expect(
      getPreviousWindow({ resolution: '5Min', from: unixSeconds(1000), to: unixSeconds(1600) }),
    ).toEqual({ resolution: '5Min', from: 400, to: 1000 });
  });

  it('returns only the window when given a whole page', () => {
    const page = {
      resolution: '1Day',
      from: unixSeconds(1000),
      to: unixSeconds(1600),
      hasMore: true,
    } as const;

    expect(Object.keys(getPreviousWindow(page)).sort()).toEqual(['from', 'resolution', 'to']);
  });
});
