# backend-service conventions

How code is written **in this repo**. Each rule points to an existing file to copy. Feature-specific decisions belong in the feature's `plan.md`, not here.

Module path: `github.com/CypherZox/sarwa_mini_trading/backend-service` · Go 1.27 · run everything from `backend-service/`.

## 1. A feature module: copy `internal/health` and `internal/auth`

Every feature in `services/trading/internal/<feature>/` has these files (most already exist as empty stubs):

| File | Holds | Reference |
|---|---|---|
| `handler.go` | `Handler` interface, private `handler` struct, `NewHandler(...)` | `health/handler.go` |
| `routes.go` | `NewRoutes(h Handler, ...) []httpx.Route` | `auth/routes.go` |
| `service.go` | `Service` interface + struct + `NewService(...)`; business rules only | |
| `repository.go` | `Repository` interface + struct + `NewRepository(...)`; data access only | |
| `model.go` | Domain types, no JSON tags | |
| `dto.go` | Response types with camelCase JSON tags, and `toResponse(...)` | |
| `module.go` | `var Module = fx.Module("<feature>", ...)` | `auth/module.go` |
| `*_test.go`, `mocks/` | Tests and generated mocks | `health/handler_test.go` |

**Routes** join the shared group, exactly as in `auth/module.go`:
```go
fx.Annotate(NewRoutes, fx.ResultTags(`group:"routes,flatten"`)),
```
**Route patterns** use Go's `ServeMux` syntax: `"GET /v1/instruments"`, `"PUT /v1/watchlist/{symbol}"`; read path values with `r.PathValue("symbol")`.
**Per-route middleware** goes through `middleware.Chain(handler, mw1, mw2)` (`pkg/middleware/chain.go`), as `auth/routes.go` does for the rate limiter.
**Providers only this feature should see** go under `fx.Private` (`auth/module.go`).
**Register** the module in `internal/app/app.go` next to `health.Module` and `auth.Module`.

## 2. Responses and errors: `pkg/httpx`

- Success: `httpx.WriteJSON(w, status, body)`.
- Errors: `httpx.WriteError(w, status, code, message)`. It already adds the request ID. Codes are `snake_case` (`unauthorized`, `watchlist_full`, `not_implemented`); messages are short sentences for humans and never include keys, tokens, upstream bodies or URLs.
- Don't write JSON by hand and don't set `Content-Type` yourself.

## 3. Configuration: `internal/config/config.go`

- Add fields to `Config` and read them in `Load()` with the existing helpers (`str`, `positiveInt`).
- Required values (e.g. Alpaca keys) return an error that joins the others through `errors.Join`, so startup reports every problem at once.
- Add every new variable, without a value, to `.env.example`. Never edit or commit `.env`.

## 4. The Alpaca SDK: `sdk/alpaca`

- `models.go`: Alpaca's DTOs with Alpaca's JSON names. Nothing outside `sdk/alpaca` uses these types except repositories, which map them to domain models straight away.
- `client.go`: one `Client` interface and `NewClient(Config)`. Every request sets `APCA-API-KEY-ID` and `APCA-API-SECRET-KEY`; non-2xx becomes `*APIError{Status, Code}`.
- `alpacatest/`: **the shared fake Alpaca for tests**, built on `httptest.NewServer`. It records the requests it received and returns canned responses per path. Every feature's tests use it; nobody writes their own fake.
- Base URLs come from config so tests can point at `alpacatest`. No test calls the real Alpaca.

## 5. Dependencies between features

- Feature A uses feature B through a small interface **declared in A** (e.g. `instruments.WatchlistReader`), bound in `app.go`:
  ```go
  fx.Provide(func(s watchlist.Service) instruments.WatchlistReader { return s }),
  ```
- Never import another feature's internals beyond what that binding needs.

## 6. Tests: copy `pkg/middleware/ratelimit_test.go` and `health/handler_test.go`

- **Handlers:** `httptest.NewRequest` + `httptest.NewRecorder`, check status and body (`health/handler_test.go`).
- **Helpers per test file** for repeated setup, like `send(...)` and `newLimited(...)` in `ratelimit_test.go`.
- **Time:** wrap the test in `synctest.Test(t, func(t *testing.T) { ... })` and use `time.Sleep` to move the fake clock, as `TestRateLimiterBurstThenRefill` does. Production code just calls `time.Now()`; don't inject clocks.
- **Several cases of the same logic:** table-driven tests with `t.Run(name, ...)`.
- **Upstream calls:** use `sdk/alpaca/alpacatest`, and assert on what it received (headers, query) as well as on the result.
- **Mocks:** for interfaces this repo owns, generated with the tool declared in `go.mod`:
  ```go
  //go:generate go tool mockgen -source=service.go -destination=mocks/service_mock.go -package=mocks
  ```
- **Failure messages** say what was got and what was wanted: `t.Fatalf("got %d, want 200", got)`.
- Name tests after behaviour (`TestHomeListSkipsScreenerWhenWatchlistFull`) and mention the spec IDs in a comment: `// FR-011`.

## 7. Definition of done

From `backend-service/`:
```bash
make check   # = make generate, go vet ./..., go test -race ./..., and gofmt -l . printing nothing
```

## 8. Rules for agents

- Test first: write the test, run it, see it fail for the expected reason, then implement.
- Iterate until `make check` passes.
- Never weaken or delete a test to make it pass. If a test contradicts the spec or contract, stop and ask.
- Never edit `spec.md`, `dtos.md`, `plan.md` or `contracts/` during implementation.
- Same failure three times: stop and report what was tried.
- No new dependencies unless the feature's plan lists them.
