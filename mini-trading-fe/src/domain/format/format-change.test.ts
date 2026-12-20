import { formatChange } from '@/domain/format/format-change';

describe('formatChange', () => {
  it('shows a gain with a plus sign', () => {
    expect(formatChange(3.95, 1.6204)).toBe('+$3.95 (1.62%)');
  });

  it('shows a loss with the design minus sign', () => {
    expect(formatChange(-3.949, -1.62)).toBe('−$3.95 (1.62%)');
  });

  it('shows no sign when nothing moved', () => {
    expect(formatChange(0, 0)).toBe('$0.00 (0.00%)');
  });

  it('leaves out the percent when it is unknown', () => {
    expect(formatChange(1.5, null)).toBe('+$1.50');
  });
});

describe('formatChange rounding', () => {
  it('shows no sign for a move that rounds to zero', () => {
    expect(formatChange(-0.004, -0.001)).toBe('$0.00 (0.00%)');
  });
});
