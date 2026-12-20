# Research: Instruments

## R1. Validating the response

- **Decision**: check each field by hand and build the domain object from the checked values.
- **Rationale**: generated types vanish at runtime, so they can't catch a wrong response. The shape is
  small enough that a schema library isn't worth its size yet.

## R2. Selecting parts of the list

- **Decision**: the three hooks share one query and differ only in `select`.
- **Rationale**: Query compares each selected value with the previous one and keeps the old reference
  when the content is equal, so React has nothing to render.
- **Condition**: Query also tracks which result fields a component reads. Reading `isFetching`, or
  copying the result with `...rest`, makes the component render on every background refetch.

## R3. Providing the API

- **Decision**: add `FeatureApiContext` now, with only the instruments API.
- **Rationale**: hooks need it from this milestone on. Milestone 011 supplies its value.

## R4. Integration tests after merging the earlier milestones

- **Found**: on `main`, typecheck and five integration tests failed. The change that made
  `scheduleTimeout` required in `createApiClient` (milestone 003) was merged beside tests from
  milestones 004 and 005 that didn't pass it. No production code was affected.
- **Decision**: pass it, and create the client in one helper, `test/helpers/api-client.ts`.
