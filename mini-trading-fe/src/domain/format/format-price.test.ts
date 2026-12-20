import { formatPrice } from '@/domain/format/format-price';

describe('formatPrice', () => {
  it('keeps two decimal places', () => {
    expect(formatPrice(248.3)).toBe('$248.30');
    expect(formatPrice(64.18)).toBe('$64.18');
  });
});
