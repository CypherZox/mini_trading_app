import { render, userEvent } from '@testing-library/react-native';

import { ChangeBadge } from '@/components/ui/change-badge';
import { SegmentedTabs } from '@/components/ui/segmented-tabs';
import { color, space } from '@/theme/tokens';

describe('SegmentedTabs', () => {
  it('marks the selected tab and reports a change', async () => {
    const onSelect = jest.fn();
    const user = userEvent.setup();
    const { getByRole } = await render(
      <SegmentedTabs
        tabs={[
          { id: 'most_active', label: 'Most active' },
          { id: 'watchlist', label: 'Watchlist' },
        ]}
        selected="most_active"
        onSelect={onSelect}
      />,
    );

    expect(getByRole('tab', { name: 'Most active' })).toHaveStyle({
      backgroundColor: color.tabSelected,
    });
    await user.press(getByRole('tab', { name: 'Watchlist' }));
    expect(onSelect).toHaveBeenCalledWith('watchlist');
  });
});

describe('ChangeBadge', () => {
  it('uses the rise and fall colours', async () => {
    const rise = await render(<ChangeBadge percentage={1.6} />);
    expect(rise.getByText('+1.60%')).toHaveStyle({ color: color.positive });

    const fall = await render(<ChangeBadge percentage={-2.33} />);
    expect(fall.getByText('−2.33%')).toHaveStyle({ color: color.negative });
  });

  it('pads horizontally from the token and leaves its alignment to the parent', async () => {
    const { getByText } = await render(<ChangeBadge percentage={1.6} />);
    expect(getByText('+1.60%').parent).toHaveStyle({ paddingHorizontal: space.sm });
    // An `alignSelf` here would override the column's `alignItems`.
    expect(getByText('+1.60%').parent).not.toHaveStyle({ alignSelf: 'flex-start' });
  });
});
