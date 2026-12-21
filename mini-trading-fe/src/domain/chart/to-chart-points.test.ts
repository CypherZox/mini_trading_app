import { toChartPoints } from '@/domain/chart/to-chart-points';
import { OPEN_TIME, ohlc, point } from '@test/fixtures/chart';

const FIRST = ohlc(OPEN_TIME, [10, 12, 9, 11]);
const SECOND = ohlc(OPEN_TIME + 300, [11, 13, 10, 12]);

describe('toChartPoints', () => {
  it('keeps the times in Unix seconds and leaves out what is not drawn', () => {
    expect(toChartPoints([FIRST])).toEqual([point(OPEN_TIME, [10, 12, 9, 11])]);
  });

  it('gives each time once, oldest first, whatever the order', () => {
    expect(toChartPoints([SECOND, FIRST, SECOND]).map(({ time }) => time)).toEqual([
      OPEN_TIME,
      OPEN_TIME + 300,
    ]);
  });

  it('prefers a replacement, adds one that history lacks, and invents nothing between them', () => {
    const changed = point(OPEN_TIME, [10, 11, 9, 10]);
    const added = point(OPEN_TIME + 900, [1, 2, 1, 2]);
    expect(toChartPoints([FIRST, SECOND], [added, changed])).toEqual([
      changed,
      point(OPEN_TIME + 300, [11, 13, 10, 12]),
      added,
    ]);
  });

  it('gives nothing for no history', () => {
    expect(toChartPoints([])).toEqual([]);
  });
});
