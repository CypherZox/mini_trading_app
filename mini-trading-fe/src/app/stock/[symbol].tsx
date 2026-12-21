import { useIsFocused, useLocalSearchParams, useRouter } from 'expo-router';

import { StockDetailScreen, SymbolNotFound } from '@/components/detail/stock-detail-screen';
import { normalizeSymbol } from '@/domain/symbols/normalize-symbol';

/** Thin adapter: reads the URL, then hands plain values and callbacks to the screen. */
export default function StockRoute() {
  const { symbol: raw } = useLocalSearchParams<{ symbol: string }>();
  const router = useRouter();
  const isFocused = useIsFocused();
  const symbol = typeof raw === 'string' ? normalizeSymbol(raw) : null;
  // A deep link can open this route with nothing behind it, so there may be no page to go back to.
  const goBack = () => (router.canGoBack() ? router.back() : router.replace('/'));

  return symbol === null ? (
    <SymbolNotFound onBack={goBack} />
  ) : (
    <StockDetailScreen symbol={symbol} onBack={goBack} isFocused={isFocused} />
  );
}
