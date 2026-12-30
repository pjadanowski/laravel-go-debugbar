# Changelog

All notable changes to this project are documented here. The project follows
[Semantic Versioning](https://semver.org); until 1.0 a minor version may change the API.

## [0.2.0] - 2026-12-30

### Changed

- Requires Laravel for Go 0.7 and OpenTelemetry 1.48.
- N+1 groups are counted per connection and carry a `connection` field.

### Fixed

- Secret query parameters (such as a password reset `token`) are masked in the request URL and path,
  redirects, URL headers, the Inertia page URL and the session's previous URL, not only in the query list.
- A `NaN` or infinite number in a log attribute no longer makes the whole record answer 500.
- Postgres casts (`id::text`) are no longer read as placeholders, so duplicates of those queries are found.
- `created by` lines in panic stacks keep their function name.
- Attributes of an unnamed log group inside a named one get the right key.

## [0.1.0] - 2026-12-03

First public release.

- Per-request recording: route (name, pattern, handler, middleware), request and response
  (secrets masked), session, signed-in user, Inertia page (props, deferred and partial reloads),
  queries with their source line, duplicates and N+1 groups, logs, errors and panics with stacks,
  runtime stats.
- Timeline built from the framework's OpenTelemetry spans plus request phases (middleware one by
  one, handler, render, response) and the application's boot time.
- Toolbar injected into HTML pages; fetch/XHR and Inertia visits picked up through `X-Debugbar-Id`;
  history of the last requests; light, dark and system themes.
- Off unless `APP_ENV=local` and `APP_DEBUG=true` (or `DEBUGBAR_ENABLED=true`); registers nothing
  when off.

[0.2.0]: https://github.com/pjadanowski/laravel-go-debugbar/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/pjadanowski/laravel-go-debugbar/releases/tag/v0.1.0
