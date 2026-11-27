# Price Tracker

Tracks prices and discounts across Lithuanian retailers: a Go API schedules
and orchestrates, a Python service does the actual scraping, Postgres holds
the data.

## Architecture

```
[User adds a product URL] → [Go API] → [Postgres: products]
                                  ↓
                    [Go dispatches a scrape job over HTTP]
                                  ↓
              [Python: fetch the site, parse title/price/stock]
                                  ↓
   [Go: store price_snapshots row, update product, check alert rules]

        (meanwhile, a Go scheduler re-dispatches scrape jobs
         for every tracked product on a timer, capped per domain)
```

## Setup

**Quick start** — `./dev {start|stop|status|logs [scraper|api|dashboard]}`
runs Postgres, the scraper service, the API, and the dashboard together as
one command (needs Docker, Go, Python's venv, and `npm install` already
done once in `dashboard/`). `start` is idempotent — safe to re-run, skips
anything already up. `stop` leaves Postgres running (a persistent local
dependency, not something to tear down each session); `docker compose
down` for that separately. Logs land in `.dev/logs/`.

Two Windows-specific things this works around, both discovered the hard
way while building it:
- **Processes are tracked by the port they listen on, not by pid.** Under
  Git Bash/MSYS, bash's `$!` doesn't reliably correspond to the real Win32
  pid of a spawned child — `go run`, `npm run`, and `npx` all launch the
  actual server as a separate process from the one bash thinks it started,
  so pid-based tracking silently failed to stop everything. `netstat` +
  `taskkill /T` against the actual port is what actually works.
- **Services launch via PowerShell's `Start-Process`, not bash `&`.** A
  plain `&` job stays attached to the invoking console — closing that
  terminal kills it despite being "backgrounded." This also sidesteps a
  second issue: bash's own translated view of `PATH` and PowerShell's
  aren't always the same thing on Windows, so a tool `where.exe go` finds
  fine can still come back "not found" to bash's own PATH search. Letting
  PowerShell resolve and launch `go`/`npm.cmd` avoids relying on bash's
  version of PATH being right at all.
- **Path translation handles both Git Bash/MSYS and WSL.** Plain `bash` on
  Windows can mean either depending on what's installed — MSYS represents
  `C:\Users\...` as `/c/Users/...`, WSL as `/mnt/c/Users/...` — and
  PowerShell needs the real Windows form for either. The script converts
  both rather than assuming one; getting this wrong is what "Cannot find
  path 'C:\mnt\c\Users\...'" from `Start-Process` means if you ever see it
  from a variant of this script.

Everything below is what that script automates, for running pieces
individually or understanding what's actually happening.

**Database** — migrations are plain SQL, named for
[golang-migrate](https://github.com/golang-migrate/migrate):

```sh
migrate -database "postgres://user:pass@localhost:5434/pricetracker?sslmode=disable" \
        -path db/migrations up
```

Port **5434**, not the default 5432 — see `docker-compose.yml`. Remapped
because a native Postgres install on the dev machine was already bound to
5432, and the two silently conflicted rather than erroring, which took a
while to track down.

**Python scraper**:

```sh
cd scraper
python -m venv .venv
.venv/Scripts/pip install -e .        # Windows
.venv/bin/pip install -e .            # macOS/Linux
.venv/Scripts/python -m uvicorn app.main:app --port 8000
```

**Go API**:

```sh
cd api
DATABASE_URL="postgres://user:pass@localhost:5434/pricetracker?sslmode=disable" go run ./cmd/server
```

Defaults to that same connection string (matching `docker-compose.yml`) if
`DATABASE_URL` isn't set. Listens on `:8080`.

**Dashboard**:

```sh
cd dashboard
npm install
npm run dev
```

Runs on `:5173`, talking to the Go API on `:8080` — set `VITE_API_BASE` if
the API isn't on the default. Needs the Go API's CORS to allow its origin
(`DASHBOARD_ORIGIN` env var on the API, defaults to `http://localhost:5173`
already, matching Vite's default port).

With Postgres, the Python service, and the Go API all running, the full
loop works end-to-end: add a product's own page URL (not a listing/deals
page — see "Adapters" below for why the distinction matters), trigger a
scrape, and the product's `current_price`/`in_stock`/`status` update from a
real live fetch, with the result also stored in `price_snapshots`.
Verified against all four site_types (`varle`, `skytech`, `baitukas`,
`topocentras`). If the Python service isn't running, the failure path is
exercised correctly too: the connection error gets stored as the product's
`last_error` with `status` set to `error`.

If Python output looks garbled in a Windows terminal (mojibake on
Lithuanian characters), that's the console codepage, not the data — the
scraped text is correct UTF-8 (verified by writing to a file and reading it
back). Set `PYTHONIOENCODING=utf-8` before running if you want clean
terminal output.

## Schema

- **users** — email + bcrypt password hash. Nothing else; the account
  system is deliberately minimal.
- **sessions** — one row per logged-in session: an opaque token (the
  cookie value), the owning user, and an expiry. Deleting the row is what
  logout actually does.
- **products** — one row per tracked URL, owned by exactly one user
  (`user_id`, not nullable). `status` tracks scrape lifecycle
  (`pending_first_scrape` → `active`, or `error` with `last_error` set).
  `current_price` / `in_stock` / `last_scraped_at` are denormalized from the
  latest snapshot so the dashboard's product list doesn't need a join.
- **price_snapshots** — append-only history, one row per scrape. Drives the
  price chart and all alert logic (comparisons against previous/lowest price).
- **alerts** — generated when a snapshot triggers a rule (`price_drop`,
  `all_time_low`, `back_in_stock`) or an LLM deal-score verdict (`deal_score`,
  with `deal_score` 0-100). `read_at` lets the dashboard mark alerts as seen.
  No `user_id` of its own — ownership is transitive through `product_id`.

## Authentication & authorization

Server-side sessions with an httpOnly cookie — not JWT. For a first-party
browser app talking to its own API (this project, end to end), that's the
real industry default: an httpOnly cookie is immune to XSS token theft the
way a JWT in `localStorage` isn't, the browser sends it automatically (no
manual header wiring on the frontend), and revoking a session server-side
is just deleting a row — a JWT stays valid until it expires no matter what
happens server-side unless you build a denylist, which then means
maintaining server-side state anyway and losing JWT's actual selling
point. JWT's real niche is a different shape of problem: stateless APIs
consumed by multiple independent clients, or federated login — not this.

- `POST /auth/signup` / `POST /auth/login` — `{email, password}` → creates
  the session, sets the cookie, returns the user (id/email/created_at,
  never the password hash — it's not on the `User` struct at all, so it
  can't accidentally leak into a response the way an embedded field could)
- `POST /auth/logout` — deletes the session row server-side, clears the cookie
- `GET /auth/me` — the caller's own user, for the dashboard to check
  "am I logged in" on page load

Every other route requires a valid session (`requireAuth` middleware) and
is scoped to the caller's own data — `product.Repository.Get`/`List` filter
by `user_id`, and a product that exists but belongs to someone else comes
back identically to one that doesn't exist at all (404, not 403), which is
deliberate: it doesn't confirm another user's product ID is valid.
`scrapeservice`/the scheduler use a separate unscoped `GetByID`/`ListAll`
internally (the scheduler's sweep intentionally spans every user; the HTTP
handler already authorized via the scoped `Get` before ever reaching
`scrapeservice`).

Verified live over real HTTP, not just unit-tested in isolation: signed up
two users, had one create a product, and confirmed the other gets 404 on
every attempt to read, list, or scrape it — by URL and by ID — while the
owner can. Also verified session persistence (login → reload the page →
still logged in) and logout (clears server-side, confirmed by reloading
afterward and landing back on the login screen) through the actual running
dashboard in a browser.

## API endpoints

- `POST /products` — `{url, site_type}` → creates a product (`status: pending_first_scrape`)
- `GET /products` — list tracked products
- `GET /products/{id}` — one product + its price history (snapshots)
- `POST /products/{id}/scrape` — dispatch a scrape job, store the result as a
  new snapshot, update the product's denormalized price/stock fields
- `POST /scrape` (Python service, port 8000) — `{url, site_type}` →
  `{title, price, currency, in_stock}`. What the Go API's `scrapeclient` calls.
- `GET /products/{id}/alerts` — alerts for one product
- `GET /alerts` — alerts across all products, most recent first
- `GET /listings/{site_type}` — every current deal on that site's
  deals-listing page (browse, not track — see "Browse deals" below).
  Proxies to `GET /listings/{site_type}` on the Python service, which
  calls the adapter's listing `scrape()` rather than `scrape_product()`.

All of the above (not the Python `/scrape` service call, which is internal)
require a logged-in session — see "Authentication & authorization."

## Scheduler

`api/internal/scheduler` sweeps all tracked products — once immediately on
startup, then every `DefaultInterval` (6h). Within a sweep, different
domains scrape concurrently (Varle and Skytech products don't wait on each
other), but each domain is capped at `DefaultPerDomainConcurrency` (2)
requests in flight at once, so no single site gets hit with a burst. Both
constants are hardcoded in `internal/scheduler/scheduler.go` for now — real
config (env vars) can come later if needed, no point adding that surface
before anything actually needs to tune it.

The manual `POST /products/{id}/scrape` endpoint and the scheduler share
the exact same scrape-one-product logic (`internal/scrapeservice`) rather
than each having their own copy — a manual trigger and a scheduled one
behave identically, including the same error handling.

Verified live: seeded two products (different domains) directly in
Postgres, started the server, and confirmed both went from untouched rows
to `status: active` with real scraped prices within about a second of
startup — no manual `/scrape` call involved.

## Alert logic

`api/internal/alert` compares each new scrape result against the
product's previous state and fires threshold-based rules:

- **price_drop** — new price is ≥5% below the previous price (a fixed
  baseline for now — the planned LLM deal-score step replaces/augments
  this with real judgment instead of an arbitrary %)
- **all_time_low** — new price ≤ the lowest price ever recorded for that
  product (one cheap `MIN(price)` query)
- **back_in_stock** — was out of stock last scrape, is in stock now

Detection is a pure function (`alert.Detect`, no DB access) wired into
`scrapeservice.ScrapeProduct` right after a successful scrape — the
"previous" price/stock come from the product's already-in-memory
denormalized fields, no extra query needed for those two rules. On a
product's first-ever scrape there's nothing to compare against, so no
alerts fire — that falls out of nil-checks rather than needing special
first-scrape handling. Alert-write failures are logged, not treated as
scrape failures, so a broken alerts insert can't block price tracking
from working.

Verified live: scraped a real product once (baseline, correctly produced
zero alerts), then manually set the product's stored price/stock to a
higher price + out-of-stock in Postgres to simulate a stale previous
state, then scraped again — all three rules fired correctly in one pass,
including accurate math (e.g. "Price dropped 52% to €142.99 (was
€300.00)").

## Adapters

One adapter per site (`scraper/app/adapters/<site>.py`). Each does two
things: `parse()`/`scrape()` for a deals-listing page (many `ProductDeal`s
at once), and `parse_product()`/`scrape_product()` for one product's own
page (a single `ProductDeal`, matching "one tracked URL = one product" the
way the DB/API are designed) — the `POST /scrape` HTTP endpoint uses the
latter. The two aren't always the same page for a given site. Sites vary
too much in markup to share a parser, so there's no attempt at a generic
one.

## Dashboard

`dashboard/` — plain React + TypeScript (via Vite), deliberately just
`react`/`react-dom` as runtime dependencies: no router (view switching is
local `useState`, simple enough at this scope — product list ↔ product
detail), no charting library, no CSS framework.

- **Product list** — tracked products (title, price, stock, status) plus
  the add-product form (`POST /products`).
- **Product detail** — current price/stock/status, a "Scrape now" button
  (`POST /products/{id}/scrape`), that product's alerts, and the price
  history chart.
- **Price chart** — hand-rolled inline SVG, not a library. Single series
  (so no legend needed — the "Price history" heading names it), 2px line,
  hairline gridlines, an end-marker dot, and a hover crosshair + tooltip
  that snaps to the nearest data point. Colors come from a
  colorblind-safe validated palette (light/dark both handled via
  `prefers-color-scheme`), not picked by eye.
- **Browse deals** — a second tab, for when you don't already have a
  specific product URL: pick a site, see everything currently on its
  deals-listing page (`GET /listings/{site_type}`), and one-click "Track"
  any item straight into the tracked-products list via the same
  `createProduct` call the manual add-product form uses. Turns "you must
  already know the exact URL" (the only way to add a product otherwise —
  there's no catalog search) into "discover it, then track it."
- **Login/signup** — the whole app sits behind this; nothing renders until
  `GET /auth/me` resolves. Every API call sets `credentials: "include"` so
  the session cookie actually travels cross-origin; a 401 partway through
  a session (e.g. it expired) drops back to the login screen rather than
  surfacing a raw fetch error there's nothing the user can do about.

Verified live end-to-end through the actual browser (Playwright, driving
the real running dashboard against the real API): added a product through
the UI, triggered a scrape, watched the product move from "pending first
scrape" to a real price with the chart rendering that data point, scraped
again to get a real two-point line, and confirmed the hover tooltip
reports the correct value and timestamp at the nearest point. Also
watched a real `all_time_low` alert appear in the UI from an actual
scrape (two scrapes at the same live price both counted as the lowest
ever recorded). For Browse deals: loaded real current deals for all four
sites, clicked "Track" on one, and confirmed it appeared correctly in
Tracked products as `pending_first_scrape` — the same flow the manual
form produces.

Building this also caught a real parsing bug, now fixed with a regression
test: Varle's discount badge sometimes reads a flat euro amount off
("-127 €") instead of a percentage, and `parse_discount_pct`'s regex had
`%` as optional, so it silently misread a €127 discount as "-127%" in the
UI. `%` is required now — that case correctly returns no discount
percentage instead of a wrong one.

## Linting

```sh
./dev lint
```

Runs all three languages and reports them together rather than stopping
at the first failure, so one run shows everything that needs fixing.
Exits non-zero if any of them fail.

- **Go** — `gofmt` plus [golangci-lint](https://golangci-lint.run/)
  (`api/.golangci.yml`). Falls back to `go vet` with an install hint if
  golangci-lint isn't present, so the command still works on a fresh
  checkout. The config excludes `errcheck` on `defer x.Close()` (the
  canonical idiom, with nothing useful to do with the error) and on test
  files, where a failed stub write surfaces as the test failing anyway.
- **Python** — [ruff](https://docs.astral.sh/ruff/), configured in
  `scraper/pyproject.toml` (`pip install -e .[lint]`). The rule set is
  spelled out rather than left to ruff's defaults, so an upgrade can't
  silently change what counts as an error. `SIM108` is disabled on
  purpose: it rewrites `if`/`else` blocks into inline ternaries, and this
  project uses the explicit block form.
- **Dashboard** — `oxlint` via `npm run lint`.

## Tests

**Python** (`scraper/tests/`, pytest):

```sh
cd scraper
.venv/Scripts/pip install -e .[test]
.venv/Scripts/python -m pytest tests/
```

- `test_pricing.py` — plain unit tests (no network) for the price/discount
  parsing helpers.
- `test_varle.py`, `test_skytech.py`, `test_baitukas.py`,
  `test_topocentras.py` — **integration tests against the real live
  sites**, deliberately not saved HTML/JSON fixtures. A frozen snapshot
  would keep passing after a site changes its markup, which defeats the
  point of testing a scraper — these are slower and can fail for reasons
  outside the code (site down, redesign), but that's treated as the more
  honest signal for this kind of code. Each test scrapes the real listing
  page, then feeds the **first real product URL it just found** into the
  single-product scrape — nothing is hardcoded, so a test never breaks
  just because some specific product sold out or got delisted.

**Go** (`api/internal/*/`, standard `testing` package):

```sh
cd api
go test ./... -p 1
```

`-p 1` runs packages serially. Without it, four packages spin up Postgres
containers at once and Docker Desktop intermittently fails to start them
— a flake that looks like a real test failure but isn't. If containers
still fail to start with a reaper error, `TESTCONTAINERS_RYUK_DISABLED=true`
skips Testcontainers' cleanup container.

- `alert/detect_test.go`, `scheduler/scheduler_test.go`,
  `scrapeclient/client_test.go`, `dealscore/dealscore_test.go` — plain
  unit tests for pure logic (alert rules, domain-grouping, HTTP
  request/response shape via a mocked server, deal-score banding and
  prompt construction). No network, no DB.
- `dealscore/live_test.go` — **integration test against a real local
  Ollama**, same reasoning as the scraper's live-site tests: a mocked
  model would return whatever it was told to and prove nothing about
  whether the prompt works. Skips rather than fails when Ollama isn't
  running. It asserts the things that actually broke in practice — that
  the verdict isn't the prompt's own example echoed back, that it doesn't
  contradict the facts it was given, and that an excellent price and a
  trivial one don't produce the same sentence.
- `product/repository_test.go`, `snapshot/repository_test.go`,
  `alert/repository_test.go`, `auth/repository_test.go` — **integration
  tests via [Testcontainers](https://testcontainers.com/)**
  (`internal/testdb`): each test spins up a real, ephemeral Postgres
  container, applies the actual files in `db/migrations/` (not a
  hand-maintained copy of the schema), runs the repository code against
  it, and tears the container down after — so these run identically on
  any machine with Docker, local or CI, without needing a long-running dev
  database. Requires Docker to be running. The `product`/`alert` suites
  specifically include tests for the authorization boundary itself — one
  user's `Get`/`List` genuinely cannot see or return another user's data,
  not just "the code compiles."

## Deal score

`api/internal/dealscore` rates a price drop 0-100 against the product's own
history and writes it as a `deal_score` alert, with a one-sentence verdict
for the shopper. It runs on any real drop — not gated behind the fixed 5%
`price_drop` threshold, since replacing that arbitrary cutoff is the point
of it.

**The score is computed in Go; the LLM only writes the sentence.** That
split wasn't the original plan — it's what the live tests forced. Asking a
local model to produce the number failed in a different way each time:

- `llama3.2:3b` inverted the scale outright, scoring a 52% drop below a
  flat history as **0/100** and a 1% dip on a volatile one as **80/100** —
  it was pattern-matching words like "volatile" rather than comparing
  values.
- Rewriting the prompt as ordered steps with a `{"verdict": "V"}` template
  got back a verdict of literally `"V"`.
- Replacing that with a filled-in example got the example copied back
  verbatim — the same score and sentence for every input. The tests
  *passed* on this, because the copied score happened to fall inside both
  assertion ranges. There's now an explicit guard against echoed output.
- `qwen2.5:7b` differentiated correctly but undershot its own stated band,
  and told the shopper a genuine all-time low was "not the lowest price
  seen" — contradicting the facts in its own prompt.

Banding is arithmetic, so it belongs in code where it's deterministic and
unit-testable; the model gets the part it's actually good at. Scoring is
monotonic by test (a bigger drop can never score lower), and a trivial dip
that technically sets a record low still scores low — a cent off a price
that bounces anyway is noise, not news.

Moving the number into Go also moved the model requirement back down: the
7B pulled to fix the scoring is no longer needed, and `llama3.2:3b` — the
one that had been hopeless at producing a score — writes the sentence
perfectly well. That's the default.

The prompt states every comparison in words ("48% CHEAPER") so the model
never does arithmetic, forbids the specific factual claim that doesn't
apply, and states the required tone outright rather than handing over a
number and hoping. That last one mattered: given just "rated 13 out of
100", the model wrote "Absolutely the best deal you'll find" — the same
sentence it gave a 97.

Configured by env: `OLLAMA_URL`, `OLLAMA_MODEL` (default `llama3.2:3b`),
and `OLLAMA_NUM_GPU`. `./dev start` forwards all three when set, so on a
machine needing one:

```sh
OLLAMA_NUM_GPU=0 ./dev start
```

`OLLAMA_NUM_GPU` exists because this machine's CUDA build is broken —
Ollama fails the request outright with "device kernel image is invalid"
rather than falling back, and `0` forces CPU. Unset, Ollama decides for
itself, which is right on a healthy machine.

One gotcha worth knowing on this machine specifically: another project's
`expense-tracker-ollama` container publishes `0.0.0.0:11434` and shadows
the native Ollama on `127.0.0.1:11434` whenever Docker is running, so the
model actually serving requests may not be the one `ollama list` shows.
If a model 404s despite being listed, that's why.

Everything is best-effort: Ollama missing, down, or returning nonsense is
logged and skipped, never a scrape failure. The call runs in a detached
goroutine, since CPU inference takes tens of seconds and neither a
dashboard click nor a scheduler sweep should wait on it.

## What's not yet implemented

- **docker-compose for the full stack** — currently only runs Postgres;
  doesn't yet build/run the Go API, the Python service, or the dashboard
  together.
