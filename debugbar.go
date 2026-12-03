// Package debugbar is a development toolbar for Laravel for Go applications,
// in the spirit of barryvdh/laravel-debugbar. It records each request's
// route, queries, timeline, logs, errors, session, user and Inertia page,
// keeps the last requests in memory, serves them as JSON under /_debugbar,
// and injects a toolbar into HTML pages.
//
// Install it as the last line of bootstrap.Options:
//
//	options := laravel.Options{ /* ... */ }
//	debugbar.Install(&options)
//	return options
//
// The bar is on when DEBUGBAR_ENABLED is true, or, when that variable is not
// set, when APP_DEBUG=true and APP_ENV=local. Never enable it in production:
// it exposes request data, session contents and SQL to anyone who can reach
// the application.
package debugbar

import (
	"context"
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

//go:embed public
var public embed.FS

// assetNamespace is the namespace the toolbar's assets are served under,
// /vendor/debugbar/.
const assetNamespace = "debugbar"

// basePath is where the JSON API lives.
const basePath = "/_debugbar"

// Debugbar is the package installed by [Install]. Its zero value is not
// usable; use [Install].
type Debugbar struct {
	// active is true once Register decided the bar is on.
	active atomic.Bool

	// mu guards the fields Register sets.
	mu       sync.RWMutex
	settings settings
	store    *store

	// userOf resolves the logged-in user from a context that carries the
	// request's authentication, or nil when no WithUser option was given.
	userOf func(ctx context.Context) any

	// tracing
	processor *processor
	provider  *switchProvider
	tracerSet sync.Once
	tracerErr error

	redirects redirects

	// ready is when laravel.New finished building the application, and
	// booted whether a request has shown the boot yet.
	ready  time.Time
	booted atomic.Bool
}

// Option changes how the bar collects data.
type Option func(b *Debugbar)

// WithUser lets the bar show the logged-in user's fields (name, email, ...)
// instead of only their ID. U is the application's user model, the one its
// auth.Session middleware is parameterized with:
//
//	debugbar.Install(&options, debugbar.WithUser[models.User]())
//
// Fields whose names look secret (password, remember_token, ...) are masked.
func WithUser[U any]() Option {
	return func(b *Debugbar) {
		b.userOf = func(ctx context.Context) (user any) {
			defer func() {
				if recover() != nil {
					user = nil
				}
			}()
			if u := auth.User[U](ctx); u != nil {
				return u
			}

			return nil
		}
	}
}

// Install adds the debugbar to options. Call it last in bootstrap.Options,
// after every other field is set:
//
//	debugbar.Install(&options)
//
// It appends the package to options.Packages, chains options.QueryListener
// (an existing listener keeps running), options.Middleware (to put timing
// marks between the final middleware) and options.Services (to note when the
// application is built), and gives the application an
// in-memory tracer provider when it has none, so the bar can show a timeline
// without exporting spans anywhere. When the environment that Install sees
// leaves the bar off (as in production), Install only appends the package,
// whose Register then adds nothing.
func Install(options *laravel.Options, opts ...Option) {
	b := &Debugbar{processor: newProcessor()}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}
	options.Packages = append(options.Packages, b)

	if !enabledAtInstall(options) {
		return
	}

	previous := options.QueryListener
	options.QueryListener = func(ctx context.Context, q db.ExecutedQuery) {
		if previous != nil {
			previous(ctx, q)
		}
		if c := collectorFrom(ctx); c != nil {
			c.addQuery(q)
		}
	}

	// The application's Middleware option runs after every package's, so
	// chaining it is the one place that sees the final stacks.
	previousMiddleware := options.Middleware
	options.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
		if previousMiddleware != nil {
			previousMiddleware(m, cfg)
		}
		b.insertMarks(m)
	}
	// Services runs last in laravel.New: the application is built.
	previousServices := options.Services
	options.Services = func(env *config.Env, app *laravel.App) any {
		var services any
		if previousServices != nil {
			services = previousServices(env, app)
		}
		b.markReady(time.Now())

		return services
	}

	switch own := options.TracerProvider.(type) {
	case nil:
		b.provider = &switchProvider{}
		options.TracerProvider = b.provider
	case *sdktrace.TracerProvider:
		// The application exports its own spans: the bar listens to them
		// too, and leaves the provider (and its exporters) as they are.
		own.RegisterSpanProcessor(b.processor)
	default:
		// Another kind of provider can't take a span processor: the
		// timeline then shows the request and its queries only.
	}
}

// Register implements [laravel.Package].
func (b *Debugbar) Register(app *laravel.Registrar) error {
	cfg := app.Config()
	s, err := readSettings(app.Env(), cfg)
	if err != nil {
		return err
	}
	if b.provider != nil {
		b.tracerSet.Do(func() { b.tracerErr = b.provider.configure(cfg, s.enabled, b.processor) })
		if b.tracerErr != nil {
			return b.tracerErr
		}
	}
	if !s.enabled {
		b.active.Store(false)
		return nil
	}

	b.mu.Lock()
	if b.store == nil || b.store.capacity != s.history {
		b.store = newStore(s.history)
	}
	b.settings = s
	b.mu.Unlock()
	b.active.Store(true)

	files, err := fs.Sub(public, "public")
	if err != nil {
		return err
	}
	app.Assets(assetNamespace, files)
	app.Middleware(func(m *laravel.Middleware) {
		m.Global.Prepend(Middleware{bar: b})
	})
	app.Bare(b.routes)
	app.LogHandler(func(next slog.Handler) slog.Handler {
		return &logHandler{next: next}
	})
	app.Errors(web.Errors{Report: b.report})
	app.ViewFuncs(b.viewFuncs)

	return nil
}

// report records a reported server error on its request.
func (b *Debugbar) report(ctx context.Context, err error) {
	if c := collectorFrom(ctx); c != nil {
		c.addError(err, 0)
	}
}

// viewFuncs adds no functions: Laravel calls it with each render's context,
// which carries the request's authentication, so the bar learns the user.
func (b *Debugbar) viewFuncs(ctx context.Context) template.FuncMap {
	if ctx != nil {
		if c := collectorFrom(ctx); c != nil {
			c.noteRender(time.Now())
			c.observe(ctx)
		}
	}

	return nil
}

func (b *Debugbar) current() (settings, *store) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.settings, b.store
}

// settings are the bar's DEBUGBAR_* settings and what it needs from the
// application's configuration.
type settings struct {
	enabled bool
	history int
	except  []string

	basePath string
	appEnv   string
}

// readSettings reads the DEBUGBAR_* variables from env.
func readSettings(env *config.Env, cfg *config.Config) (settings, error) {
	s := settings{
		history:  100,
		basePath: cfg.App.BasePath,
		appEnv:   string(cfg.App.Env),
	}
	if env != nil {
		if _, set := lookup(env, "DEBUGBAR_ENABLED"); set {
			s.enabled = env.Bool("DEBUGBAR_ENABLED", false)
		} else {
			s.enabled = cfg.App.Debug && cfg.App.Env == config.Local
		}
		s.history = env.Int("DEBUGBAR_HISTORY", 100)
		for _, prefix := range strings.Split(env.String("DEBUGBAR_EXCEPT", ""), ",") {
			if prefix = strings.TrimSpace(prefix); prefix != "" {
				s.except = append(s.except, "/"+strings.TrimLeft(prefix, "/"))
			}
		}
	} else {
		s.enabled = cfg.App.Debug && cfg.App.Env == config.Local
	}
	if s.history < 1 {
		s.history = 1
	}

	return s, nil
}

// lookup returns a variable's value, treating an empty value as unset as
// config.Env does.
func lookup(env *config.Env, name string) (string, bool) {
	value, ok := env.Lookup(name)
	if !ok || value == "" {
		return "", false
	}

	return value, true
}

// enabledAtInstall guesses, from the environment Install can see, whether
// Register will turn the bar on. Register decides; the guess only keeps
// Install from touching the query listener and tracer provider of an
// application that won't run the bar, such as one in production.
func enabledAtInstall(options *laravel.Options) bool {
	env := options.Env
	if env == nil {
		env = config.ReadEnv(config.Root())
	}
	if value, ok := lookup(env, "DEBUGBAR_ENABLED"); ok {
		on, valid := parseBool(value)
		return on || !valid
	}
	if cfg := options.Config; cfg != nil {
		return cfg.App.Debug && cfg.App.Env == config.Local
	}
	appEnv, _ := lookup(env, "APP_ENV")
	debugValue, _ := lookup(env, "APP_DEBUG")
	debug, _ := parseBool(debugValue)

	return debug && appEnv == string(config.Local)
}

// parseBool parses a boolean setting as Laravel does, also accepting on/off
// and yes/no.
func parseBool(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on", "yes":
		return true, true
	case "off", "no":
		return false, true
	}
	b, err := strconv.ParseBool(strings.TrimSpace(value))

	return b, err == nil
}

// jsonResponse answers with v encoded as JSON.
func jsonResponse(status int, v any) *web.Response {
	body, err := json.Marshal(v)
	if err != nil {
		return web.Fail(err)
	}
	res := web.Text("")
	res.Status = status
	res.Body = body
	res.Header.Set("Content-Type", "application/json")
	res.Header.Set("Cache-Control", "no-store")

	return res
}
