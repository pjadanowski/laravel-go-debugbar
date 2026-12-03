package debugbar_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"io"
	"maps"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	debugbar "github.com/pjadanowski/laravel-go-debugbar"
)

// routes are the test application's routes, by group.
type routes struct {
	web, api, bare func(route *routing.Router, cfg *config.Config)
	middleware     func(m *laravel.Middleware, cfg *config.Config)
	options        func(o *laravel.Options)
}

// localEnv turns the bar on the default way.
var localEnv = map[string]string{"APP_ENV": "local", "APP_DEBUG": "true", "APP_URL": "http://example.com", "DATABASE_URL": "fake://test"}

// newApp builds an application with the bar installed last, as an
// application's bootstrap.Options does.
func newApp(t testing.TB, env map[string]string, r routes, opts ...debugbar.Option) *laraveltest.Client {
	t.Helper()

	vars := maps.Clone(localEnv)
	maps.Copy(vars, env)

	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{fakeDriver{}},
		Routes:     laravel.Routes{Web: r.web, API: r.api, Bare: r.bare},
		Middleware: r.middleware,
	}, laraveltest.Env(vars), laraveltest.OptionFunc(func(_ testing.TB, o *laravel.Options) {
		if r.options != nil {
			r.options(o)
		}
		debugbar.Install(o, opts...)
	}))
}

// record fetches the record with id from the bar's API.
func record(t testing.TB, client *laraveltest.Client, id string) debugbar.Record {
	t.Helper()

	res := client.Get("/_debugbar/requests/" + id).AssertOK()
	var rec debugbar.Record
	if err := json.Unmarshal([]byte(res.Body), &rec); err != nil {
		t.Fatalf("decoding the record: %v\n%s", err, res.Body)
	}

	return rec
}

// rawRecord fetches the record with id as generic JSON.
func rawRecord(t testing.TB, client *laraveltest.Client, id string) map[string]any {
	t.Helper()

	res := client.Get("/_debugbar/requests/" + id).AssertOK()
	var rec map[string]any
	if err := json.Unmarshal([]byte(res.Body), &rec); err != nil {
		t.Fatalf("decoding the record: %v\n%s", err, res.Body)
	}

	return rec
}

type listed struct {
	Requests []debugbar.Summary `json:"requests"`
}

func list(t testing.TB, client *laraveltest.Client, query string) []debugbar.Summary {
	t.Helper()

	res := client.Get("/_debugbar/requests" + query).AssertOK()
	var out listed
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("decoding the list: %v\n%s", err, res.Body)
	}
	if out.Requests == nil {
		t.Fatalf("requests is null, want a list: %s", res.Body)
	}

	return out.Requests
}

// fakeDriver is a database that answers every query with no rows, so tests
// run real queries through Laravel without a database server.
type fakeDriver struct{}

func (fakeDriver) Schemes() []string { return []string{"fake"} }

func (fakeDriver) Open(db.Config) (*sql.DB, db.Dialect, error) {
	return sql.OpenDB(fakeConnector{}), db.SQLite, nil
}

func (fakeDriver) Failure(error) db.Failure { return db.OtherFailure }
func (fakeDriver) Code(error) string        { return "" }

type fakeConnector struct{}

func (fakeConnector) Connect(context.Context) (driver.Conn, error) { return fakeConn{}, nil }
func (fakeConnector) Driver() driver.Driver                        { return fakeSQL{} }

type fakeSQL struct{}

func (fakeSQL) Open(string) (driver.Conn, error) { return fakeConn{}, nil }

type fakeConn struct{}

func (fakeConn) Prepare(string) (driver.Stmt, error) { return fakeStmt{}, nil }
func (fakeConn) Close() error                        { return nil }
func (fakeConn) Begin() (driver.Tx, error)           { return fakeTx{}, nil }

func (fakeConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return fakeRows{}, nil
}

func (fakeConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(0), nil
}

type fakeStmt struct{}

func (fakeStmt) Close() error                               { return nil }
func (fakeStmt) NumInput() int                              { return -1 }
func (fakeStmt) Exec([]driver.Value) (driver.Result, error) { return driver.RowsAffected(0), nil }
func (fakeStmt) Query([]driver.Value) (driver.Rows, error)  { return fakeRows{}, nil }

type fakeTx struct{}

func (fakeTx) Commit() error   { return nil }
func (fakeTx) Rollback() error { return nil }

type fakeRows struct{}

func (fakeRows) Columns() []string         { return []string{"n"} }
func (fakeRows) Close() error              { return nil }
func (fakeRows) Next([]driver.Value) error { return io.EOF }
