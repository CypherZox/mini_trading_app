import type { Bar, BarsPage } from '@/domain/history/history';

/** Merges pages, given in any order, into bars in time order with one bar per time. */
export function flattenBars(pages: readonly BarsPage[]): readonly Bar[] {
  // Copied before sorting, because sort() works in place and the pages belong to the cache.
  const oldestFirst = [...pages].sort((a, b) => a.from - b.from);

  const barsByTime = new Map<number, Bar>();
  for (const page of oldestFirst) {
    // Later windows overwrite earlier ones where they overlap.
    for (const bar of page.points) barsByTime.set(bar.time, bar);
  }
  return [...barsByTime.values()].sort((a, b) => a.time - b.time);
}
