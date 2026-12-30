# laravel-go-debugbar: the contract between the Go side and the toolbar

A development toolbar for Laravel for Go 0.1.1 applications, in the spirit of
barryvdh/laravel-debugbar. Two halves are built in parallel against this file:

- **Go side** (`*.go` in the module root): collects data per request, keeps
  the last N requests in memory, serves them as JSON, injects the toolbar.
- **Toolbar** (`public/debugbar.js`, `public/debugbar.css`): plain JS + CSS,
  no build step, no dependencies, embedded into the binary.

Change this file only by agreement (the lead owns it); if you need a field
that is not here, add it as optional and mention it in your report.

## Installing (what an application writes)

```go
// bootstrap/app.go
func Options() laravel.Options {
	options := laravel.Options{ /* ... */ }
	debugbar.Install(&options) // must be the last line before return
	return options
}
```

`Install` appends the package to `options.Packages`, chains
`options.QueryListener` (keeps an existing listener and calls it too) and sets
`options.TracerProvider` when the application has none. It decides at
`Register` time whether the bar is on:

- `DEBUGBAR_ENABLED` (bool): if set, wins. Otherwise on only when
  `APP_DEBUG=true` AND `APP_ENV=local`.
- `DEBUGBAR_HISTORY` (int, default 100): requests kept in memory.
- `DEBUGBAR_EXCEPT` (comma-separated path prefixes, default empty): not
  recorded. `/_debugbar`, `/vendor/debugbar` and `/up` are never recorded.

When off, the package registers nothing and the listener/tracer do nothing.

## Per request

Global middleware (so API and bare routes are recorded too) assigns an id
(ULID-like, sortable, 26 chars), stores a collector in the request context,
and sets the response header `X-Debugbar-Id: <id>` on every recorded response
(including redirects, JSON, Inertia XHR responses and errors).

For a full HTML page (`Content-Type: text/html`, status any, body contains
`</body>`, not an `X-Inertia` XHR response) it inserts right before the last
`</body>`:

```html
<link rel="stylesheet" href="/vendor/debugbar/debugbar.css">
<script src="/vendor/debugbar/debugbar.js" data-id="ID" data-base="/_debugbar" defer></script>
```

and fixes `Content-Length`. Compressed or streamed bodies are left alone
(only the header is set).

## JSON API (bare routes, GET, no session/CSRF)

- `GET /_debugbar/requests?after=<id>&limit=50` → `{"requests": [Summary...]}`,
  newest first; `after` returns only requests newer than that id.
- `GET /_debugbar/requests/{id}` → `Record` or 404 `{"error":"not found"}`.
- `DELETE /_debugbar/requests` → 204, clears history.
- Assets: `/vendor/debugbar/debugbar.js`, `/vendor/debugbar/debugbar.css`
  (served by `Registrar.Assets("debugbar", ...)`).

## Shapes

Times are RFC 3339 with milliseconds; durations are float milliseconds
(`*_ms`), offsets are ms from the request start.

```jsonc
// Summary
{
  "id": "01JE...", "time": "2026-12-03T15:04:05.123Z",
  "method": "GET", "path": "/dashboard/orders?status=paid",
  "status": 200, "duration_ms": 42.5,
  "route": "dashboard.orders.index",          // route name or pattern, "" if none
  "kind": "page" | "inertia" | "json" | "redirect" | "other",
  "queries": 12, "query_ms": 8.1, "errors": 0, "logs": 3,
  "memory_bytes": 1234567
}

// Record = Summary fields plus the following. "route", "queries", "logs" and "errors" in a Record are the
// object/lists below, which replace the Summary's string/counts of the same name.
{
  "request": {
    "url": "http://127.0.0.1:8090/dashboard/orders?status=paid",
    "headers": {"Accept": ["..."]},          // Cookie/Authorization values masked "***"
    "query": {"status": ["paid"]},
    "form": {"name": ["..."]},                // urlencoded/multipart text fields; password-like keys masked
    "json": null,                             // parsed JSON body (≤64 KB), masked the same way
    "ip": "127.0.0.1"
  },
  "response": {
    "headers": {"Content-Type": ["..."]},
    "size_bytes": 5120,
    "redirect": "/login"                      // Location, if any
  },
  "route": {
    "name": "dashboard.orders.index", "pattern": "GET /dashboard/orders",
    "handler": "app/handlers/seller/orders.Index",   // best effort, "" if unknown
    "middleware": ["..."]                             // best effort, [] if unknown
  },
  "session": {"_token": "***", "...": "..."} | null,  // values JSON-ified, secrets masked
  "user": {"id": 900005, "name": "...", "email": "..."} | null,
  "inertia": {                                // null if not an Inertia response
    "component": "Seller/Orders/Index",
    "url": "/dashboard/orders?status=paid",
    "version": "abc",
    "props": {...},                           // full props as sent
    "deferred": {"default": ["stats"]},
    "partial": "stats"                         // X-Inertia-Partial-Data, "" if none
  },
  "queries": [
    {"sql": "select * from `orders` where `shop_id` = ?",
     "bindings": [900005] | null,             // null when not obtainable
     "duration_ms": 1.2, "start_ms": 3.4, "connection": "default",
     "source": "handlers/seller/orders/index.go:57",  // first frame outside go.laravel.com/stdlib, "" if unknown
     "duplicate_of": null | 3                  // index of the first identical sql+bindings
    }
  ],
  "n_plus_one": [                              // same SQL shape (literals/placeholders normalized) ≥ 5 times on one connection
    {"sql": "select * from `products` where `id` = ?", "connection": "default", "count": 24, "total_ms": 9.8, "source": "..."}
  ],
  "timeline": [                                // the request, its phases, and spans from the tracer
    {"name": "GET /dashboard/orders", "kind": "request" | "boot" | "middleware" | "routing" | "handler" | "render" | "response"
       | "db" | "cache" | "http" | "redis" | "mail" | "queue" | "view" | "other",
     "start_ms": 0, "duration_ms": 42.5, "depth": 0, "attrs": {"k": "v"}}
  ],
  // Timeline phases (optional, added in v2 of this contract). Depth is by time containment:
  // an entry nests under every entry whose interval contains it (request = 0).
  //  - "middleware": one per global middleware after the bar and per web/API group middleware, in run order,
  //    name = short type ("middleware.StartSession"), inclusive time (nested); attrs {"type": full name, "timing": "inclusive"}
  //  - "routing": end of the global middleware → start of the group middleware (absent on bare routes)
  //  - "handler": name = handler ("app/handlers/orders.Index"); includes the route's own middleware
  //    (attrs.route_middleware) and response finishing (view/Inertia render); on bare routes attrs.includes = "routing"
  //  - "render": first view render → handler end (attrs.end says the end is approximate)
  //  - "response": handler end → the bar's middleware gets the response back
  //  - "other" named "debugbar": the bar's own work (record + injection), after the request entry
  //  - "boot": only on the first recorded request of the process: name "Application boot (once per process)",
  //    start_ms 0, duration_ms = boot.ready_ms, attrs {"before_request": "true"} — a separate lane, not an offset
  "redirect_from": "01JE...",                  // optional: id of the recorded redirect this request followed
  "boot": {                                    // optional: the process, which boots once
    "started_at": "2026-12-03T15:00:00.000Z",  // process start (/proc on Linux, else package init)
    "ready_ms": 412.3,                         // process start → laravel.New finished
    "uptime_s": 3605.2,
    "first_request": true                      // true on the first recorded request only
  },
  "logs": [
    {"time": "...", "level": "DEBUG" | "INFO" | "WARN" | "ERROR", "message": "...",
     "attrs": {"k": "v"}, "source": "file.go:12"}
  ],
  "errors": [
    {"message": "...", "type": "*errors.errorString", "status": 500,
     "stack": ["app/handlers/x.go:12 x.Index", "..."], "panic": false}
  ],
  "runtime": {
    "go_version": "go1.27", "goroutines": 18,
    "memory_bytes": 1234567,                   // heap alloc delta during the request (approx.)
    "gc_runs": 0, "app_env": "local", "laravel_version": "0.1.1"
  }
}
```

## Toolbar behaviour

- A collapsed bar fixed to the bottom of the page: logo, method + status of
  the shown request, duration, query count/time, error and log counts,
  memory, route name. Click a section to open its panel; drag to resize
  height; state (open tab, height, collapsed) in localStorage.
- Panels: Request, Timeline, Queries (with duplicates and N+1 flagged,
  copy SQL, bindings inlined when known), Logs, Errors, Inertia (component,
  props as a collapsible JSON tree, deferred and partial reloads), Session,
  User, Runtime, History.
- History: list of recent requests (`/_debugbar/requests`), click one to show
  it. XHR/fetch responses carrying `X-Debugbar-Id` (Inertia visits, partial
  reloads, form posts, API calls) are picked up automatically by wrapping
  `fetch` and `XMLHttpRequest`, appear in a request switcher, and an Inertia
  navigation makes the new request the shown one.
- Must not break the host page: everything under one root element with a
  unique id, CSS scoped under it (no global resets), a high z-index, no
  globals except `window.LaravelGoDebugbar`. Works in light and dark mode
  (prefers-color-scheme). Polish/English: UI text in English like the
  original debugbar.
