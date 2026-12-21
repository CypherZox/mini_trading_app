import { Image } from 'expo-image';
import { Pressable, StyleSheet, View } from 'react-native';

import watchlistStar from '@/assets/images/watchlist-star.svg';
import { AppText } from '@/components/ui/app-text';
import { ChangeBadge } from '@/components/ui/change-badge';
import { formatPrice } from '@/domain/format/format-price';
import { formatVolume } from '@/domain/format/format-volume';
import type { InstrumentSymbol } from '@/domain/symbols/normalize-symbol';
import { useLiveQuote } from '@/hooks/streaming/use-live-quote';
import { usePriceChange } from '@/hooks/streaming/use-price-change';
import { useQuoteSubscriptions } from '@/hooks/streaming/use-quote-subscriptions';
import { useIsWatchlisted } from '@/hooks/watchlist/use-is-watchlisted';
import { space } from '@/theme/tokens';

interface InstrumentRowProps {
  readonly symbol: InstrumentSymbol;
  readonly volume?: number;
  readonly onOpen?: (symbol: InstrumentSymbol) => void;
  /** False while another page covers this one. A covered row stops asking for its price. */
  readonly isLive?: boolean;
}

export function InstrumentRow({ symbol, volume, onOpen, isLive = true }: InstrumentRowProps) {
  // The list marks a row live while it is visible, so prefetched rows do not use a price stream.
  useQuoteSubscriptions([symbol], isLive);
  const watchlisted = useIsWatchlisted(symbol);
  const { quote } = useLiveQuote(symbol);
  const { percentage } = usePriceChange(symbol);

  return (
    <Pressable
      accessibilityRole="button"
      disabled={onOpen === undefined}
      onPress={() => onOpen?.(symbol)}
      style={styles.row}
    >
      <View style={styles.identity}>
        <View style={styles.symbolLine}>
          <AppText variant="symbol">{symbol}</AppText>
          {watchlisted === true ? (
            <View style={styles.markSlot}>
              <Image
                source={watchlistStar}
                style={styles.mark}
                contentFit="contain"
                accessibilityLabel="On watchlist"
              />
            </View>
          ) : null}
        </View>
      </View>
      {volume === undefined ? null : (
        <AppText variant="volume" style={styles.volume}>
          {formatVolume(volume)}
        </AppText>
      )}
      <View style={styles.quote}>
        <AppText variant="price">{quote === null ? '–' : formatPrice(quote.price)}</AppText>
        {percentage === null ? null : <ChangeBadge percentage={percentage} />}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space.md,
    // Leave room for the change badge before the first quote arrives, so prices do not resize
    // rows while the list is measuring and scrolling.
    minHeight: 72,
    paddingHorizontal: space.lg,
    paddingVertical: space.md,
  },
  identity: { flex: 1, minWidth: 0, paddingVertical: space.xxs, gap: space.xxs },
  symbolLine: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  markSlot: { width: 12, height: 20, paddingVertical: space.xs },
  mark: { width: 8.5, height: 8.05 },
  // The extra right margin widens the gap to the price (12 + 8), so a long price like $1,234.56
  // doesn't crowd the volume. It comes out of the symbol column, which is the flexible one.
  volume: { width: 52, textAlign: 'right', marginRight: space.sm },
  // A fixed width (the frame's 84), so every row's column starts at the same x. Without it the
  // column is as wide as its widest child, and rows with different prices start at different x.
  // `alignItems` is the cross axis here: `flex-end` puts the price and the badge at the column's
  // right edge, as in the frame.
  quote: { width: 84, alignItems: 'flex-end', gap: space.xs },
});
