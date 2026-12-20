import { formatVolume } from '@/domain/format/format-volume';

describe('formatVolume', () => {
  it.each([
    [98_400_000, '98.4M'],
    [21_500_000, '21.5M'],
    [1_000_000, '1M'],
    [1_500, '1.5K'],
    [42, '42'],
  ])('formats %s as %s', (volume, expected) => {
    expect(formatVolume(volume)).toBe(expected);
  });
});
