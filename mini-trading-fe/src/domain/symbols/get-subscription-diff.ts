import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';

export interface SubscriptionDiff {
  readonly added: readonly InstrumentSymbol[];
  readonly removed: readonly InstrumentSymbol[];
}

export function getSubscriptionDiff(
  current: ReadonlySet<InstrumentSymbol>,
  wanted: ReadonlySet<InstrumentSymbol>,
): SubscriptionDiff {
  return {
    added: [...wanted].filter((symbol) => !current.has(symbol)),
    removed: [...current].filter((symbol) => !wanted.has(symbol)),
  };
}
