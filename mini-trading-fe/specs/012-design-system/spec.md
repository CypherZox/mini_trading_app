# Feature Specification: Design System

**Feature Branch**: `012-design-system`

**Created**: 2026-12-20

**Status**: In review

**Input**: Create the design system from the Trade screens, write its specs, and build the Most active page.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Shared look (Priority: P1)

A later screen uses the same colours, type, spacing and controls as the Trade page, without copying values.

**Why this priority**: The Most active page, and every later screen, needs one source for the look.

**Independent Test**: Render each shared control and compare its text, colour and spacing with the design tokens.

**Acceptance Scenarios**:

1. **Given** a title, a tab, a list row and a change badge, **Then** each uses the named colour, type and spacing tokens.
2. **Given** a selected tab, **Then** it is filled and the other tab is not.
3. **Given** a positive change, **Then** the badge is green. **Given** a negative change, **Then** it is red. **Given** no change, **Then** the badge is absent.
4. **Given** a change badge, **Then** it has 8 px horizontal padding, no fixed width, and its start edge lines up with the price.

### User Story 2 - Most active today (Priority: P1)

A person opens Trade and sees the most active stocks, with live price, change and volume.

**Why this priority**: This is the first screen of the app.

**Independent Test**: Answer the list, watchlist and prices with fake data and compare the rows with the design.

**Acceptance Scenarios**:

1. **Given** a ranked list, **Then** Most active is selected, the heading is "Most active today" and "By volume", the "Trade" title starts 96 px from the top of the screen, and each ranked symbol is a row in backend order.
2. **Given** a live price, **Then** the row shows the price and the change since the previous close.
3. **Given** a symbol on the watchlist, **Then** the row shows the watchlist mark.
4. **Given** Watchlist is chosen, **Then** the saved symbols appear without a volume column.

### Edge Cases

- While the list is loading, the page keeps its title and tabs and shows that the list is loading.
- A failed list shows the failure and can be tried again.
- When the ranking is unavailable, the page says so and shows no invented rows.
- A missing live price shows a dash, not a made-up number.
- Company names are not in the instruments contract, so a row shows the symbol only.
- The regulatory line from the design is not built. It was a placeholder, and no screen shows it.
- The page does not add the top safe-area inset. Side insets still apply.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Colour, type, spacing and radius MUST come from one token set taken from the Trade design.
- **FR-002**: Shared controls MUST use those tokens. A screen MUST NOT hard-code a colour, type size or spacing that a token already names.
- **FR-003**: The Most active page MUST list ranked symbols in backend order, with volume, live price and change.
- **FR-004**: A watchlisted symbol MUST show the design's watchlist mark.
- **FR-005**: Each row MUST ask for its own live price while it is mounted, and the lists MUST be virtualized so a row is mounted only near the screen. Scrolling a row into view subscribes it and scrolling it away releases it, which keeps the page within the 15 symbols the backend streams at once (`symbol_limit`). A tab switch swaps the mounted rows, so it swaps the subscriptions. While another page covers Trade, its rows MUST ask for none.
- **FR-005a**: A price that a row has shown MUST stay visible after the row scrolls away and its subscription is released. The page owns its prices in a scope (`QuoteScopeBoundary`): the live-quote store keeps a released symbol's last price while the scope is open, a returning row shows it at once and the new snapshot refreshes it, and the scope drops the prices when the page unmounts. Kept prices are stale until the symbol is subscribed again.
- **FR-006**: The page MUST use the existing list, watchlist and live-price hooks, and MUST NOT call the network itself.
- **FR-007**: The Trade title MUST start 96 px from the top of the screen (`space.tradeTop`). The page MUST keep left and right safe-area insets and MUST NOT add the top inset.

### Key Entities

- **Design tokens**: Named colours, type styles, spacing and radii.
- **Instrument row**: Symbol, optional watchlist mark, optional volume, price and change.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Every colour and type style on the Most active page matches a named token.
- **SC-002**: A ranked symbol appears once, in the backend's order.
- **SC-003**: After the page unmounts, it holds no live-price subscription of its own.

## Assumptions

- The Figma file has no published variables, so the tokens are taken from the Most active frame.
- Watchlist editing, press-and-hold and the chart stay out of scope.
- The instruments contract has no company name, so names from the mock are not invented.
