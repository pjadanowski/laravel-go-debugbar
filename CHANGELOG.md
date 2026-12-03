# Changelog

All notable changes to this project are documented here. The project follows
[Semantic Versioning](https://semver.org); until 1.0 a minor version may change the API.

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

[0.1.0]: https://github.com/pjadanowski/laravel-go-debugbar/releases/tag/v0.1.0
