import { calculatePriceChange } from '@/domain/quotes/calculate-price-change';

describe('calculatePriceChange', () => {
  it.each([
    ['a rise', 110, 100, { absolute: 10, percentage: 10 }],
    ['a fall', 75, 100, { absolute: -25, percentage: -25 }],
    ['no movement', 100, 100, { absolute: 0, percentage: 0 }],
  ])('calculates %s', (_case, price, previousClose, expected) => {
    expect(calculatePriceChange(price, previousClose)).toEqual(expected);
  });

  it('does not round', () => {
    expect(calculatePriceChange(1, 3)).toEqual({ absolute: -2, percentage: (-2 / 3) * 100 });
  });

  it('is unavailable without a previous close', () => {
    expect(calculatePriceChange(100, null)).toEqual({ absolute: null, percentage: null });
  });

  it('has no percentage for a previous close of zero', () => {
    expect(calculatePriceChange(5, 0)).toEqual({ absolute: 5, percentage: null });
  });
});
