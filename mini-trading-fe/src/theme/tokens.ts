/** Values taken from the Most active frame. See specs/012-design-system/data-model.md. */
export const color = {
  canvas: '#050806',
  screen: '#0A110E',
  card: '#121B17',
  border: '#1F2C26',
  text: '#EEF3F0',
  muted: '#8FA197',
  tabSelected: '#BFE8CF',
  tabSelectedText: '#0A2418',
  positive: '#5FD394',
  positiveFill: '#5FD39424',
  negative: '#FF8A82',
  negativeFill: '#FF8A8224',
  // Stock detail frame. See specs/013-stock-detail/data-model.md.
  chartSurface: '#0E1512',
  periodSelected: '#1F2C26',
} as const;

export const space = {
  xxs: 2,
  xs: 4,
  sm: 8,
  md: 12,
  lg: 16,
  xl: 20,
  xxl: 24,
  screenBottom: 48,
  header: 56,
  // Trade title top offset: header 56 + 40.
  tradeTop: 96,
  iconButton: 44,
  // Same top offset as the Trade title, so the two pages start at the same height.
  detailTop: 96,
  detailGap: 18,
  chartHeight: 292,
} as const;

export const radius = {
  card: 16,
  pill: 999,
} as const;

export const fontFamily = {
  regular: 'Mulish_400Regular',
  medium: 'Mulish_500Medium',
  semiBold: 'Mulish_600SemiBold',
  bold: 'Mulish_700Bold',
  extraBold: 'Mulish_800ExtraBold',
} as const;

export const type = {
  title: { fontFamily: fontFamily.semiBold, fontSize: 20, letterSpacing: 0.2, color: color.text },
  tabSelected: {
    fontFamily: fontFamily.bold,
    fontSize: 16,
    lineHeight: 24,
    color: color.tabSelectedText,
  },
  tab: { fontFamily: fontFamily.medium, fontSize: 16, lineHeight: 24, color: color.text },
  section: { fontFamily: fontFamily.medium, fontSize: 16, color: color.muted },
  caption: { fontFamily: fontFamily.regular, fontSize: 13, color: color.muted },
  symbol: {
    fontFamily: fontFamily.extraBold,
    fontSize: 16,
    letterSpacing: 0.32,
    color: color.text,
  },
  name: { fontFamily: fontFamily.regular, fontSize: 13, color: color.muted },
  volume: { fontFamily: fontFamily.regular, fontSize: 12, color: color.muted },
  price: { fontFamily: fontFamily.semiBold, fontSize: 15, color: color.text },
  change: { fontFamily: fontFamily.bold, fontSize: 12 },
  detailSymbol: {
    fontFamily: fontFamily.extraBold,
    fontSize: 18,
    letterSpacing: 0.54,
    color: color.text,
  },
  detailPrice: {
    fontFamily: fontFamily.extraBold,
    fontSize: 36,
    lineHeight: 42,
    letterSpacing: -0.36,
    color: color.text,
  },
  detailChange: { fontFamily: fontFamily.bold, fontSize: 14 },
  detailCaption: { fontFamily: fontFamily.regular, fontSize: 14, color: color.muted },
  period: { fontFamily: fontFamily.bold, fontSize: 13, color: color.muted, textAlign: 'center' },
  periodSelected: { fontFamily: fontFamily.bold, fontSize: 13, color: color.text, textAlign: 'center' },
  // Stock chart. See specs/014-stock-chart/data-model.md.
  chartStatus: { fontFamily: fontFamily.medium, fontSize: 11, lineHeight: 16, color: color.muted },
  chartAction: { fontFamily: fontFamily.bold, fontSize: 11, lineHeight: 16, color: color.tabSelected },
  chartNotice: { fontFamily: fontFamily.regular, fontSize: 9, color: color.muted, textAlign: 'center' },
  statLabel: { fontFamily: fontFamily.regular, fontSize: 12, color: color.muted },
  statValue: { fontFamily: fontFamily.semiBold, fontSize: 14, color: color.text },
} as const;

export type TypeName = keyof typeof type;
