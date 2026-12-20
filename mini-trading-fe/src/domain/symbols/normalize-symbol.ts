import type { Brand } from '@/domain/brand';

/** An upper-case symbol in the backend's format. It may still be unknown to the market. */
export type InstrumentSymbol = Brand<string, 'InstrumentSymbol'>;

// The same rules as the backend's internal/symbol package.
const SYMBOL_PATTERN = /^[A-Za-z0-9.-]{1,15}$/;
const ONLY_DOTS = /^\.+$/;

/** Returns null when the text isn't in the symbol format. */
export function normalizeSymbol(raw: string): InstrumentSymbol | null {
  // Checked before upper-casing, which would turn "ß" into a valid-looking "SS".
  if (!SYMBOL_PATTERN.test(raw) || ONLY_DOTS.test(raw)) return null;
  return raw.toUpperCase() as InstrumentSymbol;
}
