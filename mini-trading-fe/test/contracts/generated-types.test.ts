import type { components as Bars } from '@/api/generated/bars';
import type { components as Instruments } from '@/api/generated/instruments';
import type { HistoryPeriod, HistoryResolution } from '@/domain/history/history';
import type { InstrumentSection, InstrumentWarning } from '@/domain/instruments/instrument';
import {
  degradedInstrumentsResponse,
  emptyWindowBarsResponse,
  instrumentsResponse,
  periodBarsResponse,
} from '@test/fixtures/api-responses';

type IsSame<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false;

type Instrument = Instruments['schemas']['Instrument'];
type InstrumentList = Instruments['schemas']['InstrumentList'];

// Checked by `npm run typecheck`: a value added to or removed from a contract fails here.
const domainMatchesContract: {
  period: IsSame<HistoryPeriod, Bars['schemas']['Period']>;
  resolution: IsSame<HistoryResolution, Bars['schemas']['Resolution']>;
  section: IsSame<InstrumentSection, Instrument['section']>;
  warning: IsSame<InstrumentWarning, InstrumentList['warnings'][number]>;
} = { period: true, resolution: true, section: true, warning: true };

describe('generated contract types', () => {
  it('match the domain values', () => {
    expect(Object.values(domainMatchesContract)).not.toContain(false);
  });

  it('keep nullable fields nullable', () => {
    // @ts-expect-error mostActive can be null.
    expect(() => instrumentsResponse.items[0]?.mostActive.rank).toThrow(TypeError);
    // @ts-expect-error mostActiveAsOf can be null.
    const mostActiveAsOf: number = degradedInstrumentsResponse.mostActiveAsOf;
    // @ts-expect-error period can be null.
    const period: string = emptyWindowBarsResponse.period;

    expect([mostActiveAsOf, period]).toEqual([null, null]);
    expect(periodBarsResponse.period).toBe('1D');
  });
});
