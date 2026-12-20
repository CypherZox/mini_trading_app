import type { LiveQuote } from '@/domain/quotes/live-quote';
import { selectLatestQuote } from '@/domain/quotes/select-latest-quote';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import type { ScheduleFrame } from '@/shared/scheduling/frame';

export interface QuoteBuffer {
  add(quotes: readonly LiveQuote[]): void;
  remove(symbols: readonly InstrumentSymbol[]): void;
  /** Forgets every waiting quote and cancels the frame. */
  clear(): void;
}

export interface QuoteBufferDependencies {
  readonly scheduleFrame: ScheduleFrame;
  readonly isWanted: (symbol: InstrumentSymbol) => boolean;
  readonly readStored: (symbol: InstrumentSymbol) => LiveQuote | null;
  /** Receives all changed symbols together, at most once per frame. */
  readonly commit: (quotes: readonly LiveQuote[]) => void;
}

/** Keeps only the newest quote per symbol until the next frame. */
export function createQuoteBuffer({
  scheduleFrame,
  isWanted,
  readStored,
  commit,
}: QuoteBufferDependencies): QuoteBuffer {
  let waiting = new Map<InstrumentSymbol, LiveQuote>();
  let cancelFrame: (() => void) | null = null;

  function flush(): void {
    const batch = [...waiting.values()];
    // Reset first: quotes that arrive while storing belong to the next frame.
    waiting = new Map();
    cancelFrame = null;
    commit(batch);
  }

  function clear(): void {
    waiting.clear();
    cancelFrame?.();
    cancelFrame = null;
  }

  return {
    add(quotes) {
      for (const quote of quotes) {
        const { symbol } = quote;
        if (!isWanted(symbol)) continue;
        const latest = waiting.get(symbol) ?? readStored(symbol);
        if (selectLatestQuote(latest, quote) === quote) waiting.set(symbol, quote);
      }
      if (waiting.size > 0) cancelFrame ??= scheduleFrame(flush);
    },

    remove(symbols) {
      for (const symbol of symbols) waiting.delete(symbol);
      if (waiting.size === 0) clear();
    },

    clear,
  };
}
