import type {
  Instrument,
  InstrumentList,
  InstrumentSection,
  InstrumentWarning,
  MostActive,
} from '@/domain/instruments/instrument';
import { normalizeSymbol } from '@/domain/symbols/normalize-symbol';
import { unixMilliseconds } from '@/domain/time';
import { isRecord } from '@/shared/validation/is-record';

function isSection(value: unknown): value is InstrumentSection {
  return value === 'watchlist' || value === 'most_active';
}

function isKnownWarning(value: unknown): value is InstrumentWarning {
  return value === 'most_active_unavailable';
}

function isInteger(value: unknown): value is number {
  return typeof value === 'number' && Number.isInteger(value);
}

function isIntegerAtLeast(value: unknown, minimum: number): value is number {
  return isInteger(value) && value >= minimum;
}

function decodeMostActive(value: unknown): MostActive | null {
  if (value === null) return null;
  if (
    !isRecord(value) ||
    !isIntegerAtLeast(value.rank, 1) ||
    !isIntegerAtLeast(value.volume, 0) ||
    !isIntegerAtLeast(value.tradeCount, 0)
  ) {
    throw new Error('Expected ranking data');
  }
  return { rank: value.rank, volume: value.volume, tradeCount: value.tradeCount };
}

function decodeInstrument(value: unknown): Instrument {
  if (!isRecord(value) || typeof value.symbol !== 'string' || !isSection(value.section)) {
    throw new Error('Expected an instrument');
  }
  const symbol = normalizeSymbol(value.symbol);
  if (symbol === null) throw new Error('Expected a valid symbol');
  return { symbol, section: value.section, mostActive: decodeMostActive(value.mostActive) };
}

/** Throws unless every item can be read: leaving one out would hide a symbol from the user. */
export function decodeInstrumentList(body: unknown): InstrumentList {
  if (!isRecord(body) || !Array.isArray(body.items) || !Array.isArray(body.warnings)) {
    throw new Error('Expected an instrument list');
  }
  const { mostActiveAsOf } = body;
  if (mostActiveAsOf !== null && !isInteger(mostActiveAsOf)) {
    throw new Error('Expected a ranking time');
  }
  return {
    items: body.items.map(decodeInstrument),
    mostActiveAsOf: mostActiveAsOf === null ? null : unixMilliseconds(mostActiveAsOf),
    // A newer backend may send warnings that this version can't explain.
    warnings: body.warnings.filter(isKnownWarning),
  };
}
