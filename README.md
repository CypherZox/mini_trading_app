# Mini Trading App

Live stock prices, historical charts and a watchlist.

| Folder | Purpose |
|---|---|
| `backend-service` | The only server the client talks to |
| `mini-trading-fe` | Expo + React Native app (iOS, Android, web) |

## About this project

Mini Trading is a React Native (Expo) app backed by a Go server I built for it. Market data and live prices come from Alpaca's free API, and the charts use TradingView's free Lightweight Charts.

**Try it**
- Web: https://mini-trading-eight.vercel.app
- Android: [Download the APK](<https://expo.dev/accounts/hanafedeilll/projects/mini-trading-fe/builds/7cf324a4-c884-4578-8e36-71cfdd348d27>). Android will ask you to allow installs from your browser the first time.
- iPhone: please use the web link.

Recorded on an iPhone 16 Pro:

https://github.com/user-attachments/assets/e26ee800-05b3-4208-b83b-69c8d6b9c3c2

> **Testing note:** live prices come from the US stock market, so they only move during market hours (9:30–16:00 New York time, 18:30–01:00 Dubai time). Outside those hours you'll see the last prices, and the charts and watchlist work as normal.

### Why a backend?

I wanted the app to talk to one server I control, not straight to a third-party API. In a production app that's where logging, tracing and rate limiting live, and the provider's keys never ship inside the app. External APIs also rarely match what the screens need, so a lot of the work is shaping the data. That belongs on the server: for example, the server works out trading-session windows for each chart period, so the app never needs to know market hours or holidays.

That keeps the frontend focused on what it should be good at:
- sharing one WebSocket connection and one subscription per symbol across screens,
- subscribing when a screen comes into focus and unsubscribing when it leaves,
- scrolling back through chart history page by page,
- hosting Lightweight Charts in an Expo DOM component,
- keeping server state (TanStack Query) separate from client state (Zustand).

### Working within the free tier

Alpaca's free plan uses the IEX feed, a single exchange, so prices can differ slightly from the consolidated market price. It also limits how many live subscriptions one account can hold. I designed around that: the server opens a single upstream stream, only subscribes to a symbol once a client asks for it, shares it between clients, and caps the number of live symbols. Price history is cached on the server for an hour to stay well inside the REST rate limit.

### How I used AI

I used GitHub Spec Kit to drive the work: spec, plan, tasks, then implementation. I ran Claude Opus 5.5 in two terminals. The first held the full project context, and I used it to research a free provider for prices and listings and to test their limits. From that research I laid down the requirements and the architecture: how instruments are listed, how live prices are forwarded over the WebSocket, and how to stay within the free tier. Then I had it write the Spec Kit constitution. The second terminal ran Spec Kit itself, one step at a time.

I reviewed every spec and plan before implementation, and a good part of my time went into correcting them. Some of the calls I made:
- not telling stocks from crypto by the shape of the symbol, which is fragile, when the app didn't need the distinction at all,
- keeping market status out of the price-history response, so each endpoint has one job,
- never subscribing upstream until a client actually subscribes,
- moving trading-session logic to the server so the client stays simple.

For the frontend, I used GPT Astra 6.3 to draft the first plan, then iterated with the same Claude + Spec Kit workflow. CodeRabbit reviews every commit on the repository, and I went through its findings and fixed the valid ones with Grok. Using different models gave me different views and a way to cross-check facts.

For the design, I made the screens in Claude Design and exported them as HTML, then turned that HTML into a Figma file. From there I used Figma's MCP with Claude to turn the design into code. That worked better than asking Claude to implement the design it had just made.

### Limitations

**Shared guest user.** There's no sign-up. Every visitor is signed in as the same guest user, so you all share one watchlist. If another reviewer stars a symbol, you'll see it too. Real accounts were out of scope, but the auth layer is ready for them: short-lived access tokens, rotating refresh tokens, reuse detection that revokes the whole token family, and logout that revokes the refresh token.

**Live updates: 30 subscriptions, shared by everyone.** Alpaca's free plan allows 30 live subscriptions per account, counted per symbol per channel. A symbol's live price takes 1 slot and its live candles take 3, so the stream can carry, for example, 30 symbols on the list or about 7 open charts at once. The server only subscribes upstream once a client asks for a symbol, and clients share slots, so 15 people watching AAPL still use one. When every slot is taken, a new symbol doesn't fail: the server polls it from Alpaca's snapshots every few seconds until a slot frees up, so it updates more slowly instead of not at all.

**One upstream connection.** Alpaca allows a single streaming connection per account, so one server instance owns it. Running a second instance (or the same keys locally while the deployment is up) would knock the first one off. Scaling out would need a dedicated stream worker or a paid plan.

**IEX feed only.** Free data comes from one exchange (IEX), not the consolidated feed, so prices and volumes can differ slightly from what a broker shows, and thinly traded symbols may go a while without a trade. For those, the server fills in from periodic snapshots.

**US market hours.** Live prices and candles only move from 9:30 to 16:00 New York time on trading days. Crypto symbols such as BTCUSD have chart history, but the live stream is stocks only.

**Rate limits.** Alpaca's free REST limit is 200 calls a minute for the whole account. Price history is cached on the server for an hour, and if the limit is hit anyway, the API answers 429/503 with `Retry-After` instead of hanging. Guest sign-in and token refresh are also rate-limited per client IP.

**Fixed list sizes.** The watchlist holds up to 24 symbols, and the home screen shows 24 in total: your watchlist plus the most active stocks to fill the rest. One chart request returns at most 2,000 bars, and older history loads page by page as you scroll back.

**Viewing only.** There's no order placement, portfolio or balance. The app covers market data and the watchlist.

**No iOS install.** That needs TestFlight and a paid Apple developer account, so iPhone users should use the web version.

### Deployment

The Go server runs on Railway with Postgres, the web app is on Vercel, and the Android build is distributed through EAS.

### Features

**Instrument listing**
We use Alpaca's "most active stocks" list, ranked by trading volume, so the home screen always shows what the market is busy with that day. Starred stocks come first, and the most active ones fill the rest of the list. We show 24 at most. Every row on the screen has a live price, and the free plan only allows 30 live subscriptions, shared by everyone. 24 rows plus one open chart (4 slots) fits under that limit with room to spare. A list that can't keep its prices live would be worse than a shorter one.

**Live pricing**
We use trades for stock prices: the price shown is the last price someone actually traded at, which is what traders expect to see. The app keeps one connection open for the whole app and only asks for the stocks on the screen. When a screen closes, it stops asking. When you subscribe, you get the latest price straight away instead of an empty row. Busy stocks can trade many times a second, so the server sends updates in small batches every 100 ms, which keeps the screen smooth. A quiet stock that hasn't traded yet is filled in from Alpaca's snapshots every couple of seconds. If there's still no price after a few tries, it's marked unavailable instead of showing a wrong or stale number.

**Sharing the live slots**
Each stock costs one slot for its live price and three for live candles. If two screens or two users watch the same stock, it's only subscribed once. When all 30 slots are in use, a new stock doesn't fail: it updates every few seconds from snapshots until a slot frees up.

**Price history (charts)**
We use Alpaca's historical bars, adjusted for stock splits so a split doesn't look like the price crashed. The app only says which period it wants (1D, 1W, 1M, 3M, 1Y or 5Y). The server picks the candle size and works out the trading hours from Alpaca's market calendar, including weekends and holidays. So a 1D chart on a Saturday shows Friday's session, not an empty chart. Doing that on the server means the app never needs to know when the market is open. History loads in pages: scroll left and the app asks for the next older page, with no gaps or repeated candles. Each page is capped at 2,000 candles, and history is cached on the server for an hour so we stay well within Alpaca's rate limit.

**Live candles**
While the market is open, the newest candle on the chart updates in real time. We use Alpaca's minute bars plus their corrections and daily bars, and the app merges each update into the last candle instead of adding a new one each time.

**The chart**
We use TradingView's Lightweight Charts. It's a web library, so we run it inside an Expo DOM component: on the web it runs directly, and on phones it runs in a web view. That way there's one chart implementation for every platform.

**Watchlist**
Saved in Postgres on the server, up to 24 stocks, so it matches the home list size. Adding to a full list gives a clear "watchlist full" error, and the app shows whether each add or remove is pending, done or failed.

**Signing in**
There's no login screen. The app signs in as a guest on first launch. We use short-lived access tokens (15 minutes) and longer refresh tokens that change on every use. If an old refresh token is ever used again, which usually means it was stolen, the whole session is cancelled. On the phone the session is kept in secure storage. If several requests notice an expired token at the same moment, the app refreshes once and they all wait for it.

**Errors**
Every error from the server has the same shape: a code, a message and a request ID you can find in the server logs. When we're near a rate limit, the server says how long to wait instead of just failing.

**How the app is put together**
Server data (lists, history, watchlist) is handled by TanStack Query, so two screens asking for the same thing make one request. Zustand only holds what belongs to the app itself. The app's data types are generated from the server's API description, so the two can't drift apart without a failing check. Each part can be tested on its own, without a phone or a network.