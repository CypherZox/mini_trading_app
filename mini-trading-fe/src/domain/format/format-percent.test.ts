import { formatPercent } from '@/domain/format/format-percent';

describe('formatPercent', () => {
  it('signs a rise and a fall', () => {
    expect(formatPercent(1.6)).toBe('+1.60%');
    expect(formatPercent(-2.33)).toBe('−2.33%');
    expect(formatPercent(0)).toBe('0.00%');
  });
});
