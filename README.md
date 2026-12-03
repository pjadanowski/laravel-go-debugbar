<p align="center">
  <img src="docs/screenshots/hero.png" alt="laravel-go-debugbar: the Queries panel open over an orders page" width="900">
</p>

<h1 align="center">laravel-go-debugbar</h1>

<p align="center">
  <strong>The Laravel Debugbar experience for <a href="https://go.laravel.com">Laravel for Go</a>.</strong><br>
  Queries, N+1 detection, a phase timeline, Inertia props, logs, errors and request history, in a toolbar at the bottom of every page.
</p>

<p align="center">
  <a href="https://github.com/pjadanowski/laravel-go-debugbar/actions/workflows/ci.yml"><img src="https://github.com/pjadanowski/laravel-go-debugbar/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/pjadanowski/laravel-go-debugbar"><img src="https://pkg.go.dev/badge/github.com/pjadanowski/laravel-go-debugbar.svg" alt="Go Reference"></a>
  <a href="https://goreportcard.com/report/github.com/pjadanowski/laravel-go-debugbar"><img src="https://goreportcard.com/badge/github.com/pjadanowski/laravel-go-debugbar" alt="Go Report Card"></a>
  <a href="https://github.com/pjadanowski/laravel-go-debugbar/releases"><img src="https://img.shields.io/github/v/release/pjadanowski/laravel-go-debugbar?sort=semver" alt="Latest release"></a>
  <img src="https://img.shields.io/github/go-mod/go-version/pjadanowski/laravel-go-debugbar" alt="Go version">
  <img src="https://img.shields.io/badge/Laravel%20for%20Go-0.1.x-ff2d20" alt="Laravel for Go 0.1.x">
  <a href="LICENSE"><img src="https://img.shields.io/github/license/pjadanowski/laravel-go-debugbar" alt="License: MIT"></a>
</p>

<p align="center">
  <img src="docs/demo.gif" alt="Opening the Queries panel, an N+1 group, the phase timeline, an Inertia visit and the theme switch" width="900">
</p>

---

## Why

If you come from Laravel PHP you probably reach for [barryvdh/laravel-debugbar](https://github.com/barryvdh/laravel-debugbar)
the moment a page feels slow. This package brings the same habit to Laravel for Go: install it with one line, open any
page, and see what that request did — which SQL ran and from which line of your code, where the time went, what the
Inertia page received, what was logged and what failed.

- **One line to install**, no assets to build: the toolbar's JS and CSS are embedded in your binary.
- **Zero cost when off**: outside `APP_ENV=local` + `APP_DEBUG=true` it registers nothing at all.
- **Made for Inertia**: props as a searchable tree, deferred props and partial reloads, and every Inertia visit,
  form post and API call is picked up by the toolbar as it happens.
- **Doesn't touch your app's behaviour**: your middleware keep their types, error responses stay the same,
  streams and downloads pass through unbuffered.

## Features

| | |
|---|---|
| **Queries** | SQL with syntax highlighting, duration bars, the `file:line` in your code that ran it, connection, duplicates and **N+1 groups**, slow-query filter, copy as SQL |
| **Timeline** | Phases like Laravel Debugbar — every middleware in order, routing, handler, view render, response — with queries, cache, Redis, HTTP client and mail spans nested under them, plus the application's boot time |
| **Inertia** | Component, URL, version, props (lazy JSON tree with search), deferred groups, partial reloads |
| **Request** | Route name, pattern, handler, middleware; headers, query, form and JSON body (secrets masked); response headers and redirects |
| **Logs & errors** | Everything logged during the request with its attributes; reported errors and panics with stack traces, your frames highlighted |
| **Session & user** | Session data (masked) without ever starting a session; the signed-in user |
| **History** | The last 100 requests (configurable), including XHR/fetch and Inertia visits, with a switcher in the bar |
| **Themes** | Light, dark or system, switchable in the toolbar |

<details>
<summary><strong>Screenshots</strong></summary>

| Light | Dark |
|---|---|
| ![Queries](docs/screenshots/queries-light.png) | ![Queries](docs/screenshots/queries-dark.png) |
| ![Timeline](docs/screenshots/timeline-light.png) | ![Timeline](docs/screenshots/timeline-dark.png) |
| ![Inertia](docs/screenshots/inertia-light.png) | ![Inertia](docs/screenshots/inertia-dark.png) |
| ![Request](docs/screenshots/request-light.png) | ![Request](docs/screenshots/request-dark.png) |
| ![Logs](docs/screenshots/logs-light.png) | ![Logs](docs/screenshots/logs-dark.png) |
| ![Errors](docs/screenshots/errors-light.png) | ![Errors](docs/screenshots/errors-dark.png) |
| ![History](docs/screenshots/history-light.png) | ![History](docs/screenshots/history-dark.png) |

</details>

## Quick start

**1. Add the module**

```shell
go get github.com/pjadanowski/laravel-go-debugbar@latest
```

**2. Install it as the last line of `bootstrap.Options`**

```go
import debugbar "github.com/pjadanowski/laravel-go-debugbar"

func Options() laravel.Options {
	options := laravel.Options{ /* ... */ }

	debugbar.Install(&options) // or debugbar.Install(&options, debugbar.WithUser[models.User]())
	return options
}
```

**3. Run your app with `APP_ENV=local` and `APP_DEBUG=true`** and open any page. That's it.

`WithUser` shows the signed-in user's fields (name, e-mail, …) instead of just their ID; pass the user model your
`auth.Session` middleware uses. Password-like fields are masked.

> [!WARNING]
> **Never enable the debugbar in production.** It shows request headers and bodies, session contents, SQL and stack
> traces to anyone who can reach `/_debugbar`. Secrets are masked on a best-effort basis only and the JSON API has no
> authentication. By default it only turns on with `APP_ENV=local` **and** `APP_DEBUG=true`.

## How it works

`Install` appends the package to `options.Packages`, chains `options.QueryListener` and `options.Middleware` (your
own keep running), and, when the application has no tracer provider, gives it one that records spans in memory for
the timeline (see [Tracing](#tracing)). When the environment leaves the bar off, `Install` changes nothing but the
package list and the package registers nothing: no middleware, routes, listeners or tracer.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `DEBUGBAR_ENABLED` | unset | When set, turns the bar on or off. When unset, the bar is on only with `APP_DEBUG=true` **and** `APP_ENV=local`. |
| `DEBUGBAR_HISTORY` | `100` | How many requests are kept in memory (a ring buffer). |
| `DEBUGBAR_EXCEPT` | empty | Comma-separated path prefixes that are not recorded, such as `/api/health,/metrics`. |

`/_debugbar`, `/vendor/debugbar` and `/up` are never recorded. In tests (`APP_ENV=testing`) the bar is off unless
`DEBUGBAR_ENABLED=true`.

## What is collected

A global middleware (prepended, so it sees every response, including API, bare routes and error pages) records:

- **Request**: method, URL, headers (`Cookie`, `Authorization`, CSRF headers masked as `***`), query, form fields and
  JSON body (first 64 KB, peeked so the handler still reads all of it; password/token/secret-like keys masked), IP.
- **Response**: status, headers (cookies listed by name only), size, redirect location.
- **Route**: name, pattern, handler and route middleware, as the router reports them.
- **Session** (only when the route already has one; the bar never starts a session): data with secrets masked,
  the CSRF token as `***`.
- **User**: the ID of the authenticated user (from the request's authentication or the session), or the whole user
  with `WithUser`.
- **Inertia**: component, URL, version, props, deferred props and the `X-Inertia-Partial-Data` of a partial reload,
  read from the page JSON in the HTML or from an Inertia XHR response.
- **Queries**: SQL, duration, start offset, connection and source (`file:line` of the first frame outside Laravel,
  the standard library and this package); identical literal queries are marked as duplicates, and any query shape
  (literals and placeholders normalized) run 5 times or more is reported as N+1.
- **Timeline**: the request plus every span the request's code started (queries, cache, Redis, HTTP client, mail,
  your own `tracing.Start` spans).
- **Phases** on the timeline: each global and web/API group middleware (inclusive time, nested), routing, the
  handler (including the route's own middleware and response rendering), view render (approximate end), response,
  and the bar's own overhead. The bar times middleware by putting marker middleware of its own between them, so
  your middleware keep their types (`Remove`, `Replace` and a route's `Without` work as before); about 80 ns per
  marker, ~1 µs per request.
- **Boot**: when the process started and how long `laravel.New` took, once per process; the first recorded request
  shows it as a separate timeline lane.
- **Logs** logged with the request's context (info and above even when your channels are quieter), and
  **errors**: reported errors, error responses and panics with their stacks. Your error responses don't change.
- **Runtime**: Go version, goroutines, heap bytes allocated and GC cycles during the request (process-wide, so
  approximate), app env and Laravel version.

Every recorded response carries `X-Debugbar-Id`. Full HTML pages (`text/html` with a `</body>`) get the toolbar's
stylesheet and script inserted before the last `</body>`, with `Content-Length` fixed. Streamed responses, file
downloads, compressed bodies and Inertia XHR responses are passed through untouched (they only get the header).

When the browser silently follows a recorded redirect (same IP and User-Agent, within 10 s, to the redirect's path),
the followed request's record has `redirect_from` set to the redirect's id.

## JSON API

Bare routes (no session, no CSRF):

- `GET /_debugbar/requests?after=<id>&limit=50` → `{"requests": [Summary, ...]}`, newest first.
- `GET /_debugbar/requests/{id}` → the full record, or `404 {"error":"not found"}`.
- `DELETE /_debugbar/requests` → `204`, clears the history.
- `/vendor/debugbar/debugbar.js` and `/vendor/debugbar/debugbar.css`: the toolbar.

Ids are 26-character ULIDs that sort in the order the requests finished. See [CONTRACT.md](CONTRACT.md) for the
shapes. In a record, `route`, `queries`, `logs` and `errors` are the full objects/lists (the summary's string and
counts are their name/lengths).

## Limitations

- **Bindings are always `null`.** Laravel's query listener and spans deliberately leave out bound values, and its
  database drivers give no hook to wrap the connection. Duplicates are therefore only detected for queries without
  placeholders; repeated placeholder queries show up as N+1 groups.
- The user's fields need `WithUser`; the user is learned from contexts inside the route's middleware (queries, logs,
  spans, view renders), so a page that does none of these shows the ID from the session only.

## Tracing

The bar needs an OpenTelemetry SDK provider to see spans. `Install` decides:

- **No `TracerProvider` and no `OTEL_EXPORTER_OTLP_*` endpoint**: an in-memory provider that exports nothing.
- **No `TracerProvider`, OTLP endpoint configured**: the same OTLP exporter, resource and sampler Laravel would build,
  plus the bar's processor. Spans the sampler drops are still recorded for the bar but never exported.
- **Your own `*sdktrace.TracerProvider`**: left as it is; the bar registers a span processor on it (your sampler then
  decides what the bar sees).
- **Another provider type**: left alone; the timeline shows the request and its queries only.

## Development

Go isn't required on the host: `scripts/go.sh test ./...` runs the tests in a `golang:1.27` container.

## FAQ

**Why don't I see the values of query parameters?**
Laravel for Go deliberately keeps bound values out of its query listener and spans, so secrets never end up in logs
or traces, and its drivers offer no hook to wrap the connection. The bar shows the SQL with `?` placeholders and
groups repeated shapes as N+1.

**What is "Application boot" on the timeline?**
In Laravel PHP every request boots the framework. A Go application boots once, when the process starts. The bar
measures that once (process start → application ready) and shows it as a separate lane on the first request after
a start, and in the header and Runtime panel afterwards.

**Does it slow my app down?**
When it's off, not at all — nothing is registered. When it's on, it costs a few milliseconds per request, mostly
building the record and injecting the toolbar into HTML pages; the timeline shows that cost as its own `debugbar`
entry. Timing each middleware adds about 1 µs.

**Does it work with plain HTML pages, JSON APIs and htmx?**
Yes. Every recorded response carries `X-Debugbar-Id`; HTML pages get the toolbar, and fetch/XHR responses show up in
the toolbar's request switcher and history.

## Contributing

Issues and pull requests are welcome. The toolbar is plain JavaScript and CSS without a build step
(`public/debugbar.js`, `public/debugbar.css`); `devtools/fake_server.py` serves it with fixture data, so you can work
on the UI without a Go app. Run the Go tests with `go test -race ./...` (or `scripts/go.sh test ./...` if Go isn't
installed on the host). [CONTRACT.md](CONTRACT.md) describes the data the Go side sends to the toolbar.

## Credits

Inspired by [barryvdh/laravel-debugbar](https://github.com/barryvdh/laravel-debugbar) and
[Laravel Telescope](https://github.com/laravel/telescope). Built for [Laravel for Go](https://go.laravel.com).

## License

MIT — see [LICENSE](LICENSE).
