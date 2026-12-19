# Feature Specification: Watchlist

**Feature Branch**: `004-watchlist`

**Created**: 2026-12-18

**Status**: Draft

**Input**: User description: "Feature 004: watchlist. A plain CRUD over the user's saved symbols, as already decided in 00-architecture.md §6 and §9. The signed-in user can list, add and remove symbols in their watchlist: GET /v1/watchlist returns their symbols, newest added first, each with when it was added. PUT /v1/watchlist/{symbol} adds a symbol. Adding one that is already there succeeds and changes nothing. DELETE /v1/watchlist/{symbol} removes a symbol. Removing one that isn't there succeeds and changes nothing. All three return the full watchlist after the change, so the app can replace its copy in one step. The watchlist holds at most 24 symbols. Adding a 25th is refused with a clear error telling the user the limit and that they need to remove a symbol first. Re-adding a symbol that's already in a full watchlist still succeeds. The limit must hold even when two adds arrive at the same time. Symbols are checked for format only (no market data lookup): letters, digits, "." and "-", 1 to 15 characters, stored upper-case. Anything else is rejected as an invalid symbol. The user comes only from the verified access token (feature 003); every route requires it. A user can never see or change another user's watchlist. Feature 002 (home list) reads the watchlist through this feature: symbols only, newest first. Out of scope: checking that a symbol exists at Alpaca, reordering, prices."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See my watchlist (Priority: P1)

A signed-in user opens their watchlist and sees the symbols they saved, the most recently added first, each with the time it was added.

**Why this priority**: Every other watchlist action returns this same list, and the home list (feature 002) depends on reading it.

**Independent Test**: With symbols saved directly in the store, a signed-in request for the watchlist returns them newest first with their added times; with none saved, it returns an empty list.

**Acceptance Scenarios**:

1. **Given** a user who saved AAPL, then MSFT, then TSLA, **When** they view their watchlist, **Then** they see TSLA, MSFT, AAPL, each with the time it was added.
2. **Given** a user with no saved symbols, **When** they view their watchlist, **Then** they see an empty list, not an error.
3. **Given** a request with no valid access token, **When** it asks for the watchlist, **Then** it is refused as unauthenticated and nothing is shown.

---

### User Story 2 - Add a symbol (Priority: P1)

A signed-in user adds a symbol to their watchlist and gets back the whole updated list. Adding a symbol that is already there is harmless. The list holds at most 24 symbols, and a 25th is refused with a message that states the limit and says to remove a symbol first.

**Why this priority**: Without adding, the watchlist is always empty and the home list never shows the user's own choices.

**Independent Test**: Add symbols one by one and check each response holds the full list with the new symbol first; add a duplicate, a badly formed symbol, and a 25th symbol, and check each outcome.

**Acceptance Scenarios**:

1. **Given** an empty watchlist, **When** the user adds `aapl`, **Then** the response is the full list containing only AAPL, stored upper-case.
2. **Given** a watchlist with AAPL, **When** the user adds AAPL again, **Then** it succeeds, the list is unchanged, and AAPL keeps its original added time and position.
3. **Given** a watchlist with 24 symbols, **When** the user adds a new symbol, **Then** it is refused with a "watchlist full" error stating the limit of 24 and asking them to remove a symbol first, and the list is unchanged.
4. **Given** a watchlist with 24 symbols including AAPL, **When** the user adds AAPL, **Then** it succeeds and the list is unchanged.
5. **Given** a watchlist with 23 symbols, **When** two different new symbols are added at the same moment, **Then** exactly one is added, the other is refused as full, and the list ends with 24 symbols.
6. **Given** any watchlist, **When** the user adds `AA PL`, `$AAPL`, an empty symbol, or a symbol longer than 15 characters, **Then** it is refused as an invalid symbol and the list is unchanged.

---

### User Story 3 - Remove a symbol (Priority: P2)

A signed-in user removes a symbol from their watchlist and gets back the whole updated list. Removing a symbol that isn't there is harmless.

**Why this priority**: Removal is what makes room in a full watchlist, but the list is useful before anything is removed.

**Independent Test**: Remove a saved symbol and check it is gone from the returned list; remove a symbol that isn't saved and check the list is returned unchanged.

**Acceptance Scenarios**:

1. **Given** a watchlist with AAPL and MSFT, **When** the user removes `msft`, **Then** the response is the full list containing only AAPL.
2. **Given** a watchlist without TSLA, **When** the user removes TSLA, **Then** it succeeds and the list is returned unchanged.
3. **Given** a full watchlist of 24, **When** the user removes one symbol and then adds a new one, **Then** both succeed.
4. **Given** any watchlist, **When** the user removes a badly formed symbol, **Then** it is refused as an invalid symbol.

---

### User Story 4 - Home list shows my watchlist (Priority: P2)

The home list (feature 002) puts the user's watchlist symbols first, newest added first, and fills the rest with the most active stocks.

**Why this priority**: It is what makes the watchlist visible on the main screen, but it builds on stories 1 and 2 and on feature 002.

**Independent Test**: Save three symbols, then request the home list: the first three entries are those symbols, newest first, followed by most-active stocks up to 24 entries.

**Acceptance Scenarios**:

1. **Given** a watchlist of TSLA, MSFT, AAPL (newest first), **When** the user loads the home list, **Then** its first three entries are TSLA, MSFT, AAPL in that order.
2. **Given** an empty watchlist, **When** the user loads the home list, **Then** it shows only most-active stocks.

---

### Edge Cases

- **Lower- or mixed-case input**, such as `brk.b`, is stored and returned as `BRK.B`, and counts as the same symbol as `BRK.B` for duplicates and removal.
- **Symbols with "." or "-"**, such as `BRK.B` and `BF-B`, are valid.
- **A symbol made only of dots** (`.` or `..`) can't be sent as part of an address, so it is refused as invalid.
- **The same new symbol added twice at the same moment** ends with one copy of it and both requests succeed.
- **Two adds at the same moment when one slot is left**: exactly one succeeds; the limit is never exceeded.
- **A symbol that doesn't exist at any market**, such as `ZZZZ9`, is accepted, because only the format is checked (see Assumptions).
- **A request that names a user**, in the address, query or body, is ignored: the user is always the one in the access token.
- **The store can't be reached**: the request fails with a general error that reveals nothing, and nothing is changed.
- **An expired access token**: the request is refused as unauthenticated, and the app refreshes its token (feature 003) and retries.

## Requirements *(mandatory)*

### Functional Requirements

#### Viewing

- **FR-001**: A signed-in user MUST be able to view their watchlist: every saved symbol with the time it was added, newest added first.
- **FR-002**: An empty watchlist MUST be returned as an empty list.

#### Adding

- **FR-010**: A signed-in user MUST be able to add a symbol to their watchlist.
- **FR-011**: Adding a symbol already in the watchlist MUST succeed and MUST change nothing, including its added time and position.
- **FR-012**: The watchlist MUST hold at most 24 symbols. Adding a new symbol to a full watchlist MUST be refused with a "watchlist full" error whose message states the limit of 24 and asks the user to remove a symbol first, and MUST change nothing.
- **FR-013**: Re-adding a symbol already in a full watchlist MUST succeed (FR-011 takes precedence over FR-012).
- **FR-014**: The limit MUST hold when several adds for the same user arrive at the same time: the watchlist MUST never contain more than 24 symbols.

#### Removing

- **FR-020**: A signed-in user MUST be able to remove a symbol from their watchlist.
- **FR-021**: Removing a symbol that isn't in the watchlist MUST succeed and MUST change nothing.

#### Symbols

- **FR-030**: A symbol MUST be 1 to 15 characters long, using only letters, digits, "." and "-". Anything else MUST be refused as an invalid symbol, before any change is made.
- **FR-031**: Symbols MUST be compared and stored upper-case, so `aapl` and `AAPL` are the same symbol.
- **FR-032**: Symbols MUST NOT be checked against any market data source.

#### Responses

- **FR-040**: Viewing, adding and removing MUST each return the full watchlist as it is after the request, in the same form, so the app can replace its copy in one step.
- **FR-041**: Errors MUST use the backend's shared error format, with distinct codes for "watchlist full" and "invalid symbol".

#### Access

- **FR-050**: Every watchlist action MUST require a valid access token (feature 003), and MUST be refused as unauthenticated without one.
- **FR-051**: The user MUST come only from the verified access token. A user ID anywhere else in the request MUST be ignored.
- **FR-052**: A user MUST NOT be able to see or change another user's watchlist.
- **FR-053**: Watchlist responses MUST NOT be stored by shared caches, because they are specific to one user.

#### Home list

- **FR-060**: The watchlist MUST provide the home list (feature 002) with a user's symbols only, newest added first, at most 24.

### Key Entities

- **Watchlist item**: one saved symbol for one user. Holds the user, the symbol (upper-case, 1–15 characters) and the time it was added. A user has at most one item per symbol and at most 24 items.
- **Watchlist**: all of a user's items, ordered newest added first. Not stored separately; it is the set of that user's items.
- **User**: the signed-in user from feature 003. The watchlist belongs to exactly one user.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 50 different symbols added at the same moment to an empty watchlist leave exactly 24 saved; the other 26 are refused as full.
- **SC-002**: 100% of the invalid symbols in the acceptance scenarios are refused, and 100% of valid symbols, including those with "." and "-", are accepted.
- **SC-003**: After any successful add or remove, the returned list matches what a fresh view of the watchlist shows, in every test.
- **SC-004**: Adding or removing the same symbol twice in a row gives the same list as doing it once, in every test.
- **SC-005**: In tests with two users, neither user's actions ever show or change the other's watchlist.
- **SC-006**: After a user adds three symbols, the home list shows those three first, newest first, every time.
- **SC-007**: 95% of watchlist requests complete within 300 milliseconds on the target deployment.

## Assumptions

- **One user in practice.** Feature 003 creates a single user, but the watchlist is still scoped per user, so the rules hold if more users are added later.
- **Re-adding keeps the original time.** Adding a symbol that is already saved doesn't move it to the top.
- **No market check.** A well-formed symbol that doesn't trade anywhere is accepted; the home list simply shows it without market data, as feature 002 already handles.
- **No request body.** Adding and removing take the symbol from the address only. Any body is ignored.
- **Storage exists.** The watchlist's storage was created with feature 003's migrations (00-architecture §9); this feature adds no new stored data.
- **Not rate limited.** Every route requires a valid token, and the constitution only requires rate limits on routes that don't.
- **Dependencies:** feature 003 (access tokens and the signed-in user) and feature 002 (the home list that reads the watchlist).
- **Out of scope:** checking a symbol exists at Alpaca, reordering, prices, sharing watchlists.
