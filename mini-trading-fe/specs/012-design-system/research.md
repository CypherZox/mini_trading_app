# Research: Design System

## R1. Tokens from the frame, not from Figma variables

- **Decision**: copy the colours, type and spacing of the Most active frame into `src/theme/tokens.ts`.
- **Rationale**: the file has no variables or published styles.

## R2. Mulish

- **Decision**: load Mulish 400, 500, 600, 700 and 800 with `useFonts`.
- **Rationale**: the design uses those weights. React Native does not pick a custom face from `fontWeight` alone unless each face is loaded under its own family name.

## R3. Watchlist mark

- **Decision**: use the downloaded star SVG at its own 8.5×8.05 size inside the 12×12 slot.
- **Rationale**: the design's mark is that asset. `expo-image` can draw SVG.

## R4. Company names

- **Decision**: show the symbol only.
- **Rationale**: the instruments contract has no name. Inventing names would break backend authority.

## R5. Watchlist tab

- **Decision**: the same Trade page switches to the saved symbols, without volume.
- **Rationale**: the Most active frame includes that tab. Editing stays out of scope.
