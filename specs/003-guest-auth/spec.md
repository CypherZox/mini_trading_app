# Feature Specification: Single Guest User and Token Authentication

**Feature Branch**: `003-guest-auth`

**Created**: 2026-12-18

**Status**: Draft

**Input**: User description: "Feature 003: single guest user and token authentication. This is a testing app with exactly one user. The first call to POST /v1/auth/guest creates that user if the database has no user yet. Every later call returns tokens for the same existing user; it never creates a second one, even when several first calls arrive at the same time. The endpoint returns a short-lived access token (JWT) and a long-lived refresh token. Clients send the access token as "Authorization: Bearer <token>" on protected routes. When it expires, the client calls POST /v1/auth/refresh with the refresh token to get a new pair; the old refresh token stops working. A refresh token that is used twice is treated as stolen: every token issued from it is revoked, and the client must call /v1/auth/guest again. POST /v1/auth/logout revokes the current refresh token. Protected routes reject a missing, malformed, expired or tampered access token with 401. The verified token is the only source of the user's identity; a user ID in the request body or URL is never trusted. Tokens, keys and refresh tokens never appear in logs, URLs or error messages. Responses that contain tokens are never cached. Out of scope: real login, multiple users, the watchlist, the WebSocket auth message (it will reuse this verification later)."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Sign in as the app's user (Priority: P1)

When the app starts without credentials, it signs in as the app's single user without asking the person for anything. The first sign-in ever creates that user; every later sign-in, from any device, gets the same user.

**Why this priority**: Nothing else in the app works without an identity.

**Independent Test**: Start with an empty database, sign in several times, including many sign-ins at the same moment, and check that every sign-in succeeds and they all identify the same single user.

**Acceptance Scenarios**:

1. **Given** no user exists, **When** the app signs in, **Then** a user is created and the app receives an access token and a refresh token, each with its expiry time.
2. **Given** the user exists, **When** the app signs in again, **Then** it receives new tokens for the same user, and no user is created.
3. **Given** no user exists, **When** 20 sign-ins arrive at the same moment, **Then** all 20 succeed, all identify the same user, and exactly one user exists afterwards.
4. **Given** a successful sign-in, **When** the response is inspected, **Then** it is marked as never to be cached.

---

### User Story 2 - Use protected features with the access token (Priority: P1)

The app sends its access token with every request to a protected feature. A valid token is accepted and tells the backend who the user is; anything else is refused.

**Why this priority**: Every protected feature, starting with the home list (feature 002), depends on it.

**Independent Test**: Call a protected feature with a valid token, no token, a malformed token, an expired token, a token with a changed payload, and a token signed with a different key; only the first succeeds.

**Acceptance Scenarios**:

1. **Given** a valid access token, **When** the app calls a protected feature, **Then** the request is accepted and is treated as coming from the token's user.
2. **Given** no token, a malformed token, an expired token, a token whose contents were changed, or a token not issued by this backend, **When** the app calls a protected feature, **Then** it is refused as unauthenticated, the feature isn't run, and the response doesn't say which check failed.
3. **Given** a valid token, **When** the request also names a different user ID in its body or address, **Then** the request is still treated as coming from the token's user.

---

### User Story 3 - Stay signed in (Priority: P2)

When the access token expires, the app exchanges its refresh token for a new pair without involving the person. Each refresh token works once.

**Why this priority**: Without it the app would sign in again every 15 minutes, starting a new session each time.

**Independent Test**: Refresh with a valid refresh token, then try the old one again and check that it no longer works.

**Acceptance Scenarios**:

1. **Given** a valid refresh token, **When** the app refreshes, **Then** it receives a new access token and a new refresh token, and the old refresh token stops working.
2. **Given** an unknown or expired refresh token, **When** the app refreshes, **Then** the refresh is refused and the app is told to sign in again.
3. **Given** a successful refresh, **When** the response is inspected, **Then** it is marked as never to be cached.

---

### User Story 4 - Stop a stolen refresh token (Priority: P2)

If a refresh token is used a second time, someone other than the app may have a copy. The backend then stops every refresh token from the same sign-in, for the thief and the app alike.

**Why this priority**: It limits the damage from a leaked refresh token, which would otherwise keep working for 30 days.

**Independent Test**: Refresh with a token, then use the same token again; check that the second attempt is refused as reused and that the newest refresh token from that sign-in no longer works.

**Acceptance Scenarios**:

1. **Given** a refresh token that has already been used, **When** anyone refreshes with it again, **Then** the refresh is refused as reused, and every refresh token from the same sign-in stops working.
2. **Given** that has happened, **When** the app signs in again, **Then** it receives a new, working pair.
3. **Given** two sign-ins of the same user, such as on two devices, **When** a token from one is reused, **Then** the other sign-in's tokens keep working.

---

### User Story 5 - Sign out (Priority: P3)

The app can end its session so its refresh token can't be used again.

**Why this priority**: Useful, but the app works without it.

**Independent Test**: Sign out with a refresh token, then try to refresh with it.

**Acceptance Scenarios**:

1. **Given** a valid refresh token, **When** the app signs out with it, **Then** the request succeeds and that sign-in's refresh tokens stop working.
2. **Given** an unknown, expired or already revoked refresh token, **When** the app signs out with it, **Then** the request succeeds in exactly the same way, so it reveals nothing about the token.

### Edge Cases

- **The same refresh token is sent twice at once**, such as when the app retries after a timeout: one request succeeds, and the other is treated as reuse, which ends the sign-in. The app must keep the new pair before retrying anything.
- **An expired refresh token that was also used before** is refused as expired, not as reused, so nothing is revoked.
- **An access token issued before sign-out or reuse detection** keeps working until it expires, at most 15 minutes later (see Assumptions).
- **The clocks of the app's device and the backend differ slightly**: up to 30 seconds of difference doesn't cause a valid token to be refused.
- **The signing key is changed**: every existing access token stops working at once; refresh tokens keep working and give tokens signed with the new key.
- **A token is put in the address instead of the header**: it is ignored, and the request is refused as unauthenticated.
- **A malformed request**, such as unknown fields, more than 4 KB, or a missing refresh token: refused as invalid, with nothing changed.
- **Too many sign-in, refresh or sign-out requests from one client**: refused with a time to wait, as for sign-in today.
- **The database can't be reached**: sign-in, refresh and sign-out fail with a general error that reveals nothing; already-issued access tokens keep working on protected features.

## Requirements *(mandatory)*

### Functional Requirements

**Single user**

- **FR-001**: Sign-in MUST create the app's user if none exists, and MUST otherwise use the existing user.
- **FR-002**: There MUST never be more than one user, including when several sign-ins arrive at the same time.
- **FR-003**: Each sign-in MUST start a new, independent session for that user, with its own chain of refresh tokens.

**Tokens**

- **FR-010**: Sign-in and refresh MUST return an access token, a refresh token, and the expiry time of each.
- **FR-011**: Access tokens MUST expire 15 minutes after they are issued, and refresh tokens 30 days after they are issued.
- **FR-012**: Access tokens MUST identify the user and MUST NOT contain any other personal data.
- **FR-013**: Refresh tokens MUST be stored in a form from which the token can't be recovered.

**Protected features**

- **FR-020**: Protected features MUST accept only an access token sent in the request's authorization header.
- **FR-021**: Protected features MUST refuse a missing, malformed, expired, altered or foreign access token as unauthenticated, MUST NOT run, and MUST NOT reveal which check failed.
- **FR-022**: The user of a request MUST come only from its verified access token. A user ID anywhere else in the request MUST be ignored.
- **FR-023**: Token verification MUST be reusable by the live price connection later, without changing how tokens are issued.

**Refresh and reuse**

- **FR-030**: A refresh with a valid, unused refresh token MUST return a new pair and MUST make the old refresh token unusable.
- **FR-031**: A refresh with an unknown or expired refresh token MUST be refused, telling the app to sign in again, without changing anything.
- **FR-032**: A refresh with a refresh token that was already used or revoked MUST revoke every refresh token from the same sign-in, MUST keep that revocation even though the request fails, and MUST be refused as reused.
- **FR-033**: Reuse in one session MUST NOT affect the user's other sessions.

**Sign-out**

- **FR-040**: Sign-out MUST make every refresh token from the given token's sign-in unusable.
- **FR-041**: Sign-out MUST respond the same way whether or not the token was known, valid or already revoked.

**Privacy and safety**

- **FR-050**: Tokens, refresh tokens and signing keys MUST NOT appear in logs, addresses, error messages or responses other than the one that issues them.
- **FR-051**: Logs MAY contain the user's ID and a session ID, and nothing else that identifies a token.
- **FR-052**: Every response from sign-in, refresh and sign-out, including errors, MUST be marked as never to be cached.
- **FR-053**: Sign-in, refresh and sign-out MUST be rate limited per client.
- **FR-054**: Sign-in, refresh and sign-out MUST refuse unknown fields and request bodies over 4 KB.
- **FR-055**: The backend MUST NOT start if the signing key is missing or shorter than 32 bytes, and the error MUST NOT show the key.

### Key Entities

- **User**: the app's single user, with an ID and a creation time.
- **Session**: everything issued from one sign-in. It ends when it is signed out or when reuse is detected.
- **Refresh token**: belongs to a user and a session; has an expiry time; is either active, used (exchanged for a new pair), or revoked.
- **Access token**: short-lived proof of who the user is. It isn't stored.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 20 sign-ins at the same moment on an empty database all succeed, and exactly 1 user exists afterwards.
- **SC-002**: 100% of the invalid-token cases in User Story 2 are refused, and 100% of valid tokens are accepted.
- **SC-003**: A used refresh token never works a second time, and after its reuse none of that session's refresh tokens work.
- **SC-004**: An app used at least once every 30 days never has to sign in again, except after reuse detection or sign-out.
- **SC-005**: A full search of logs and error responses after running every scenario finds no token, refresh token or signing key.
- **SC-006**: Every response from sign-in, refresh and sign-out is marked as never to be cached.
- **SC-007**: 95% of sign-in and refresh requests complete within 300 milliseconds on the target deployment.

## Assumptions

- The app has exactly one user. Anyone who can reach the sign-in request receives tokens for that user. This is accepted for a testing app; rate limiting slows abuse, and real login is out of scope.
- Access tokens can't be revoked before they expire. After sign-out or reuse detection, an access token already issued keeps working for at most 15 minutes. That is the trade-off for not checking the database on every request.
- "Signing out the current refresh token" means ending its whole session. Only the newest token in a session is usable, so this has the same effect, and it also stops any copy of that token.
- Each refresh restarts the 30-day refresh lifetime, so a regularly used app stays signed in.
- Requests and response shapes are defined in [`contracts/auth.openapi.yaml`](./contracts/auth.openapi.yaml).

### Dependencies

- A database for the user and refresh tokens. This feature sets it up.
- A signing key, kept only in the backend's environment.
- Feature 002 uses this feature's verification to identify the user on the home list.

### Out of Scope

- Real login, passwords and accounts.
- More than one user.
- The watchlist (a separate feature).
- Signing in on the live price connection. That will reuse this feature's verification later.
- Revoking access tokens before they expire.
