import { Text, type TextProps } from 'react-native';

import { type, type TypeName } from '@/theme/tokens';

interface AppTextProps extends TextProps {
  readonly variant: TypeName;
}

export function AppText({ variant, style, ...props }: AppTextProps) {
  return <Text {...props} style={[type[variant], style]} />;
}
