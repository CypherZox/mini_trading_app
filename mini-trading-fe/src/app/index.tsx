import { useIsFocused, useRouter } from 'expo-router';

import { TradeScreen } from '@/components/trade/trade-screen';

export default function Index() {
  const router = useRouter();
  // The stack keeps this page mounted under the detail page. Without this, both would hold prices.
  const isFocused = useIsFocused();
  return (
    <TradeScreen
      isFocused={isFocused}
      onOpen={(symbol) => router.push({ pathname: '/stock/[symbol]', params: { symbol } })}
    />
  );
}
