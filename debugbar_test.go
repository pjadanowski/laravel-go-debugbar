package debugbar_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	debugbar "github.com/pjadanowski/laravel-go-debugbar"
)

const page = `<!DOCTYPE html><html><head><title>t</title></head><body><p>Hello</p></body></html>`

func pageRoutes() routes {
	return routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/", func(r *web.Request) *web.Response {
				r.Session().Token()
				r.Session().Put("cart", map[string]any{"items": 2, "api_token": "t"})
				return web.HTML(page)
			}).Name("home")
			route.Get("/go", func(r *web.Request) *web.Response { return web.Redirect("/login") })
			route.Get("/fragment", func(r *web.Request) *web.Response { return web.HTML("<p>no body tag</p>") })
		},
		api: func(route *routing.Router, _ *config.Config) {
			route.Get("/orders", func(r *web.Request) *web.Response {
				return web.JSON(map[string]any{"orders": []int{1, 2}})
			}).Name("api.orders")
		},
	}
}

func TestTheBarIsOffOutsideLocalDebug(t *testing.T) {
	cases := map[string]map[string]string{
		"testing":             {"APP_ENV": "testing", "APP_DEBUG": "true"},
		"local without debug": {"APP_ENV": "local", "APP_DEBUG": "false"},
		"production debug":    {"APP_ENV": "production", "APP_DEBUG": "true"},
		"turned off":          {"APP_ENV": "local", "APP_DEBUG": "true", "DEBUGBAR_ENABLED": "false"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, env, pageRoutes())

			res := client.Get("/").AssertOK().AssertHeaderMissing("X-Debugbar-Id")
			if strings.Contains(res.Body, "debugbar") {
				t.Fatalf("the page has the bar: %s", res.Body)
			}
			client.Get("/_debugbar/requests").AssertNotFound()
			client.Get("/vendor/debugbar/debugbar.js").AssertNotFound()
		})
	}
}

func TestTheBarIsOnInLocalDebugOrWhenTurnedOn(t *testing.T) {
	cases := map[string]map[string]string{
		"local debug": {},
		"turned on":   {"APP_ENV": "production", "APP_DEBUG": "false", "DEBUGBAR_ENABLED": "true"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, env, pageRoutes())

			client.Get("/").AssertOK().AssertHeaderPresent("X-Debugbar-Id")
			client.Get("/vendor/debugbar/debugbar.js").AssertOK()
			client.Get("/vendor/debugbar/debugbar.css").AssertOK()
		})
	}
}

func TestOffMeansInstallLeavesTheOptionsAlone(t *testing.T) {
	options := laravel.Options{Env: config.NewEnv(map[string]string{"APP_ENV": "production"})}
	debugbar.Install(&options)

	if options.QueryListener != nil || options.TracerProvider != nil {
		t.Fatal("Install changed the query listener or tracer provider of an application without the bar")
	}
	if len(options.Packages) != 1 {
		t.Fatalf("got %d packages, want the bar", len(options.Packages))
	}
}

func TestInstallKeepsTheApplicationsQueryListener(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/q", func(r *web.Request) *web.Response {
				if _, err := db.From(r).Exec(r, "select 1"); err != nil {
					return web.Fail(err)
				}
				return web.Text("ok")
			})
		},
		options: func(o *laravel.Options) {
			o.QueryListener = func(_ context.Context, q db.ExecutedQuery) {
				mu.Lock()
				defer mu.Unlock()
				seen = append(seen, q.SQL)
			}
		},
	})

	id := client.Get("/q").AssertOK().Header.Get("X-Debugbar-Id")

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 1 || seen[0] != "select 1" {
		t.Fatalf("the application's listener saw %v", seen)
	}
	if rec := record(t, client, id); len(rec.Queries) != 1 {
		t.Fatalf("the bar saw %d queries, want 1", len(rec.Queries))
	}
}

func TestTheBarIsInjectedIntoPagesAndContentLengthFixed(t *testing.T) {
	client := newApp(t, nil, pageRoutes())

	res := client.Get("/").AssertOK()
	id := res.Header.Get("X-Debugbar-Id")
	if len(id) != 26 {
		t.Fatalf("X-Debugbar-Id is %q, want a 26-character id", id)
	}
	want := `<link rel="stylesheet" href="/vendor/debugbar/debugbar.css">` + "\n" +
		`<script src="/vendor/debugbar/debugbar.js" data-id="` + id + `" data-base="/_debugbar" defer></script>` + "\n</body>"
	if !strings.Contains(res.Body, want) {
		t.Fatalf("the page doesn't end with the bar:\n%s", res.Body)
	}
	if got := res.Header.Get("Content-Length"); got != strconv.Itoa(len(res.Body)) {
		t.Fatalf("Content-Length is %s, the body has %d bytes", got, len(res.Body))
	}

	rec := record(t, client, id)
	if rec.Kind != "page" || rec.Status != 200 || rec.Method != "GET" || rec.Path != "/" {
		t.Fatalf("the record is %+v", rec.Summary)
	}
	if rec.Route.Name != "home" || rec.Route.Pattern != "GET /" {
		t.Fatalf("the route is %+v", rec.Route)
	}
	if rec.Response.SizeBytes != len(res.Body) {
		t.Fatalf("size_bytes is %d, the body has %d bytes", rec.Response.SizeBytes, len(res.Body))
	}
	if rec.Session == nil {
		t.Fatal("a web route's session is missing")
	}
	if rec.Session["_token"] != "***" || fmt.Sprint(rec.Session["cart"]) != "map[api_token:*** items:2]" {
		t.Fatalf("the session's secrets aren't masked: %v", rec.Session)
	}

	fragment := client.Get("/fragment").AssertOK()
	if fragment.Body != "<p>no body tag</p>" {
		t.Fatalf("a fragment changed: %s", fragment.Body)
	}
}

func TestEveryRecordedResponseHasTheHeader(t *testing.T) {
	client := newApp(t, nil, pageRoutes())

	jsonRes := client.Get("/api/orders").AssertOK().AssertHeaderPresent("X-Debugbar-Id")
	if strings.Contains(jsonRes.Body, "debugbar") {
		t.Fatalf("JSON got the bar: %s", jsonRes.Body)
	}
	redirect := client.WithoutRedirects().Get("/go").AssertRedirect("/login").AssertHeaderPresent("X-Debugbar-Id")
	followed := client.Get("/go")
	if rec := record(t, client, followed.Header.Get("X-Debugbar-Id")); rec.Path != "/login" || rec.RedirectFrom == "" {
		t.Fatalf("the followed page is %+v, redirect_from %q", rec.Summary, rec.RedirectFrom)
	} else if from := record(t, client, rec.RedirectFrom); from.Kind != "redirect" || from.Path != "/go" {
		t.Fatalf("redirect_from points at %+v", from.Summary)
	}
	missing := client.Get("/nowhere").AssertNotFound().AssertHeaderPresent("X-Debugbar-Id")

	rec := record(t, client, jsonRes.Header.Get("X-Debugbar-Id"))
	if rec.Kind != "json" || rec.Route.Name != "api.orders" {
		t.Fatalf("the JSON record is %+v %+v", rec.Summary, rec.Route)
	}
	if rec.Session != nil {
		t.Fatalf("an API route got a session: %v", rec.Session)
	}
	rec = record(t, client, redirect.Header.Get("X-Debugbar-Id"))
	if rec.Kind != "redirect" || rec.Response.Redirect != "/login" || rec.Status != http.StatusFound {
		t.Fatalf("the redirect record is %+v %+v", rec.Summary, rec.Response)
	}
	rec = record(t, client, missing.Header.Get("X-Debugbar-Id"))
	if rec.Status != http.StatusNotFound || rec.Route.Pattern != "" {
		t.Fatalf("the 404 record is %+v", rec.Summary)
	}
}

func TestStreamsPassThrough(t *testing.T) {
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/stream", func(r *web.Request) *web.Response {
				return web.Stream(func(w io.Writer) error {
					_, err := io.WriteString(w, "<html><body>streamed</body></html>")
					return err
				}).WithHeader("Content-Type", "text/html")
			})
			route.Get("/download", func(r *web.Request) *web.Response {
				return web.StreamDownload("a.csv", func(w io.Writer) error {
					_, err := io.WriteString(w, "a,b\n")
					return err
				})
			})
		},
	})

	res := client.Get("/stream").AssertOK().AssertHeaderPresent("X-Debugbar-Id")
	if res.Body != "<html><body>streamed</body></html>" {
		t.Fatalf("the stream changed: %q", res.Body)
	}
	client.Get("/download").AssertOK().AssertDownload("a.csv").AssertHeaderPresent("X-Debugbar-Id")
}

func TestCompressedPagesAreLeftAlone(t *testing.T) {
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/gz", func(r *web.Request) *web.Response {
				return web.HTML(page).WithHeader("Content-Encoding", "br")
			})
		},
	})

	res := client.Get("/gz").AssertHeaderPresent("X-Debugbar-Id")
	if res.Body != page {
		t.Fatalf("a compressed page changed: %q", res.Body)
	}
}

func TestQueriesBelongToTheirRequestUnderConcurrency(t *testing.T) {
	options := laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_ENV": "local", "APP_DEBUG": "true", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
			"DATABASE_URL": "fake://test", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory",
			"FEATURE_STORE": "memory", "QUEUE_CONNECTION": "sync", "BROADCAST_CONNECTION": "discard",
			"WORKFLOW_STORE": "memory",
		}),
		Logger:  slog.New(slog.DiscardHandler),
		Drivers: []db.Driver{fakeDriver{}},
		Routes: laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/work/{name}", func(r *web.Request) *web.Response {
				name := r.PathValue("name")
				n, _ := strconv.Atoi(r.URL.Query().Get("n"))
				for i := range n {
					if _, err := db.From(r).Exec(r, "select '"+name+"' where i = "+strconv.Itoa(i)); err != nil {
						return web.Fail(err)
					}
					time.Sleep(100 * time.Microsecond)
				}
				return web.Text(name)
			})
		}},
	}
	debugbar.Install(&options)
	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	type sent struct {
		name, id string
		n        int
	}
	var mu sync.Mutex
	var all []sent
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			name := fmt.Sprintf("r%d", i)
			n := 1 + i%7
			res := httptest.NewRecorder()
			app.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/work/"+name+"?n="+strconv.Itoa(n), nil))
			if res.Code != http.StatusOK {
				t.Errorf("%s answered %d", name, res.Code)
			}
			mu.Lock()
			defer mu.Unlock()
			all = append(all, sent{name: name, id: res.Header().Get("X-Debugbar-Id"), n: n})
		})
	}
	wg.Wait()

	for _, s := range all {
		res := httptest.NewRecorder()
		app.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/_debugbar/requests/"+s.id, nil))
		if res.Code != http.StatusOK {
			t.Fatalf("record %s of %s: %d", s.id, s.name, res.Code)
		}
		var rec debugbar.Record
		if err := jsonDecode(res.Body.String(), &rec); err != nil {
			t.Fatal(err)
		}
		if len(rec.Queries) != s.n {
			t.Errorf("%s has %d queries, want %d", s.name, len(rec.Queries), s.n)
		}
		for _, q := range rec.Queries {
			if !strings.Contains(q.SQL, "'"+s.name+"'") {
				t.Errorf("%s got another request's query: %s", s.name, q.SQL)
			}
			if !strings.HasPrefix(q.Source, "debugbar_test.go:") {
				t.Errorf("the query's source is %q, want this file", q.Source)
			}
			if q.Bindings != nil {
				t.Errorf("bindings are %v, want null", q.Bindings)
			}
		}
		if rec.Path != "/work/"+s.name+"?n="+strconv.Itoa(s.n) {
			t.Errorf("record of %s has path %s", s.name, rec.Path)
		}
	}
}

func TestDuplicatesAndNPlusOne(t *testing.T) {
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/n1", func(r *web.Request) *web.Response {
				conn := db.From(r)
				for id := range 6 {
					if _, err := conn.Exec(r, "select * from products where id = ?", id); err != nil {
						return web.Fail(err)
					}
				}
				for range 2 {
					if _, err := conn.Exec(r, "select count(*) from orders"); err != nil {
						return web.Fail(err)
					}
				}
				for _, id := range []int{1, 2, 3, 4, 5} {
					if _, err := conn.Exec(r, "select * from users where id = "+strconv.Itoa(id)); err != nil {
						return web.Fail(err)
					}
				}
				return web.Text("ok")
			})
		},
	})

	rec := record(t, client, client.Get("/n1").AssertOK().Header.Get("X-Debugbar-Id"))

	if len(rec.Queries) != 13 {
		t.Fatalf("got %d queries", len(rec.Queries))
	}
	if d := rec.Queries[7].DuplicateOf; d == nil || *d != 6 {
		t.Fatalf("the repeated count query's duplicate_of is %v, want 6", d)
	}
	for i, q := range rec.Queries {
		if i != 7 && q.DuplicateOf != nil {
			t.Errorf("query %d (%s) is marked a duplicate of %d", i, q.SQL, *q.DuplicateOf)
		}
	}
	if len(rec.NPlusOne) != 2 {
		t.Fatalf("got N+1 groups %+v, want products and users", rec.NPlusOne)
	}
	if rec.NPlusOne[0].Count != 6 || !strings.Contains(rec.NPlusOne[0].SQL, "products") {
		t.Fatalf("the first group is %+v", rec.NPlusOne[0])
	}
	if rec.NPlusOne[1].Count != 5 || !strings.Contains(rec.NPlusOne[1].SQL, "users") {
		t.Fatalf("the second group is %+v", rec.NPlusOne[1])
	}
	if !strings.HasPrefix(rec.NPlusOne[0].Source, "debugbar_test.go:") {
		t.Fatalf("the group's source is %q", rec.NPlusOne[0].Source)
	}
}

func TestTheTimelineHasTheRequestAndItsQuerySpans(t *testing.T) {
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/t", func(r *web.Request) *web.Response {
				if _, err := db.From(r).Exec(r, "select * from orders where id = ?", 1); err != nil {
					return web.Fail(err)
				}
				return web.Text("ok")
			})
		},
	})

	rec := record(t, client, client.Get("/t").AssertOK().Header.Get("X-Debugbar-Id"))

	if len(rec.Timeline) < 2 {
		t.Fatalf("the timeline is %+v", rec.Timeline)
	}
	if first := rec.Timeline[0]; first.Kind != "request" || first.Name != "GET /t" || first.Depth != 0 {
		t.Fatalf("the first entry is %+v", first)
	}
	found := false
	for _, s := range rec.Timeline[1:] {
		if s.Kind == "db" && s.Name == "SELECT orders" && s.Depth >= 1 && s.Attrs["db.query.text"] != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no query span in %+v", rec.Timeline)
	}
}

func TestSecretsAreMasked(t *testing.T) {
	client := newApp(t, nil, routes{
		api: func(route *routing.Router, _ *config.Config) {
			route.Post("/login", func(r *web.Request) *web.Response { return web.JSON(map[string]string{"ok": "yes"}) })
			route.Post("/form", func(r *web.Request) *web.Response {
				if err := r.ParseInput(); err != nil {
					return web.Fail(err)
				}
				return web.Text("ok")
			})
		},
	})

	jsonRes := client.WithHeader("Authorization", "Bearer abc").WithHeader("Cookie", "a=b").
		PostJSON("/api/login", map[string]any{"email": "a@b.c", "password": "hunter2", "nested": map[string]any{"api_token": "t"}}).AssertOK()
	rec := rawRecord(t, client, jsonRes.Header.Get("X-Debugbar-Id"))
	request := rec["request"].(map[string]any)
	headers := request["headers"].(map[string]any)
	if fmt.Sprint(headers["Authorization"]) != "[***]" || fmt.Sprint(headers["Cookie"]) != "[***]" {
		t.Fatalf("headers aren't masked: %v", headers)
	}
	body := request["json"].(map[string]any)
	if body["password"] != "***" || body["email"] != "a@b.c" || body["nested"].(map[string]any)["api_token"] != "***" {
		t.Fatalf("the JSON body isn't masked: %v", body)
	}

	formRes := client.Post("/api/form", url.Values{"name": {"Ann"}, "password": {"x"}, "password_confirmation": {"x"}}).AssertOK()
	rec = rawRecord(t, client, formRes.Header.Get("X-Debugbar-Id"))
	form := rec["request"].(map[string]any)["form"].(map[string]any)
	if fmt.Sprint(form["name"]) != "[Ann]" || fmt.Sprint(form["password"]) != "[***]" || fmt.Sprint(form["password_confirmation"]) != "[***]" {
		t.Fatalf("the form isn't masked: %v", form)
	}
}

func TestSecretsInURLsAreMasked(t *testing.T) {
	var got string
	client := newApp(t, nil, routes{web: func(route *routing.Router, _ *config.Config) {
		route.Get("/reset", func(r *web.Request) *web.Response {
			got = r.URL.Query().Get("token")
			return web.HTML(page)
		})
		route.Get("/away", func(r *web.Request) *web.Response { return web.Redirect("/reset?token=LEAK&page=2") })
	}})

	// The second visit's session holds the first one's URL.
	for range 2 {
		res := client.WithHeader("Referer", "http://example.com/x?token=LEAK").Get("/reset?token=LEAK&page=2").AssertOK()
		rec := record(t, client, res.Header.Get("X-Debugbar-Id"))
		if rec.Path != "/reset?token=***&page=2" || !strings.HasSuffix(rec.Request.URL, "/reset?token=***&page=2") {
			t.Fatalf("path %q, url %q", rec.Path, rec.Request.URL)
		}
		if raw := fmt.Sprint(rawRecord(t, client, rec.ID)); strings.Contains(raw, "LEAK") {
			t.Fatalf("the record holds the token: %s", raw)
		}
	}

	// The client follows the redirect, which still carries the real token.
	got = ""
	followed := record(t, client, client.Get("/away").AssertOK().Header.Get("X-Debugbar-Id"))
	if got != "LEAK" {
		t.Fatalf("the application's own redirect changed: the token is %q", got)
	}
	redirect := record(t, client, followed.RedirectFrom)
	if redirect.Response.Redirect == "" || strings.Contains(fmt.Sprint(rawRecord(t, client, redirect.ID)), "LEAK") {
		t.Fatalf("the redirect's record is %+v", redirect.Response)
	}
}

func TestTheAPI(t *testing.T) {
	client := newApp(t, nil, pageRoutes())

	var ids []string
	for range 4 {
		ids = append(ids, client.Get("/api/orders").Header.Get("X-Debugbar-Id"))
	}

	all := list(t, client, "")
	if len(all) != 4 {
		t.Fatalf("listed %d requests, want 4", len(all))
	}
	for i, s := range all {
		if s.ID != ids[3-i] {
			t.Fatalf("listed %v, want newest first %v", all, ids)
		}
	}
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			t.Fatalf("ids don't sort: %v", ids)
		}
	}
	if s := all[0]; s.Method != "GET" || s.Path != "/api/orders" || s.Kind != "json" || s.Route != "api.orders" || s.Time == "" {
		t.Fatalf("the summary is %+v", s)
	}

	after := list(t, client, "?after="+ids[1])
	if len(after) != 2 || after[0].ID != ids[3] || after[1].ID != ids[2] {
		t.Fatalf("after %s listed %+v", ids[1], after)
	}
	if limited := list(t, client, "?limit=1"); len(limited) != 1 || limited[0].ID != ids[3] {
		t.Fatalf("limit 1 listed %+v", limited)
	}
	if none := list(t, client, "?after="+ids[3]); len(none) != 0 {
		t.Fatalf("after the newest listed %+v", none)
	}

	raw := rawRecord(t, client, ids[0])
	for _, key := range []string{"id", "time", "method", "path", "status", "duration_ms", "kind", "queries", "query_ms", "errors", "logs", "memory_bytes",
		"request", "response", "route", "session", "user", "inertia", "n_plus_one", "timeline", "runtime"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("the record has no %q", key)
		}
	}
	if raw["inertia"] != nil || raw["user"] != nil {
		t.Errorf("inertia and user aren't null: %v %v", raw["inertia"], raw["user"])
	}
	if _, ok := raw["queries"].([]any); !ok {
		t.Errorf("queries is %v, want a list", raw["queries"])
	}
	runtimeInfo := raw["runtime"].(map[string]any)
	if runtimeInfo["laravel_version"] != laravel.Version || runtimeInfo["app_env"] != "local" {
		t.Errorf("runtime is %v", runtimeInfo)
	}

	missing := client.Get("/_debugbar/requests/01JE0000000000000000000000").AssertNotFound()
	if strings.TrimSpace(missing.Body) != `{"error":"not found"}` {
		t.Fatalf("404 body is %s", missing.Body)
	}

	client.Delete("/_debugbar/requests").AssertNoContent()
	if left := list(t, client, ""); len(left) != 0 {
		t.Fatalf("after DELETE %d requests are left", len(left))
	}
}

func TestHistoryKeepsTheLastRequests(t *testing.T) {
	client := newApp(t, map[string]string{"DEBUGBAR_HISTORY": "3"}, pageRoutes())

	var ids []string
	for range 5 {
		ids = append(ids, client.Get("/api/orders").Header.Get("X-Debugbar-Id"))
	}

	kept := list(t, client, "?limit=100")
	if len(kept) != 3 || kept[0].ID != ids[4] || kept[2].ID != ids[2] {
		t.Fatalf("kept %+v, want the last 3 of %v", kept, ids)
	}
	client.Get("/_debugbar/requests/" + ids[0]).AssertNotFound()
}

func TestExceptedPathsAreNotRecorded(t *testing.T) {
	client := newApp(t, map[string]string{"DEBUGBAR_EXCEPT": "/api/orders, /health"}, pageRoutes())

	client.Get("/api/orders").AssertOK().AssertHeaderMissing("X-Debugbar-Id")
	client.Get("/").AssertOK().AssertHeaderPresent("X-Debugbar-Id")
	if n := len(list(t, client, "")); n != 1 {
		t.Fatalf("recorded %d requests, want 1", n)
	}
}

var errBoom = errors.New("the payment gateway timed out")

func TestLogsErrorsAndPanics(t *testing.T) {
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/report", func(r *web.Request) *web.Response {
				r.Report(errBoom)
				return web.Text("ok")
			})
			route.Get("/fail", func(r *web.Request) *web.Response { return web.Fail(errBoom) })
			route.Get("/panic", func(r *web.Request) *web.Response { panic("kaboom") })
		},
	})

	rec := record(t, client, client.Get("/report").AssertOK().Header.Get("X-Debugbar-Id"))
	if len(rec.Errors) != 1 || rec.Errors[0].Message != errBoom.Error() {
		t.Fatalf("the reported error is missing: %+v", rec.Errors)
	}
	var logged *debugbar.Log
	for i := range rec.Logs {
		if strings.Contains(rec.Logs[i].Message, errBoom.Error()) {
			logged = &rec.Logs[i]
		}
	}
	if logged == nil || logged.Level != "ERROR" || logged.Time == "" {
		t.Fatalf("the error's log line is missing: %+v", rec.Logs)
	}

	failed := client.Get("/fail").AssertInternalServerError()
	rec = record(t, client, failed.Header.Get("X-Debugbar-Id"))
	if len(rec.Errors) != 1 || rec.Errors[0].Message != errBoom.Error() || rec.Errors[0].Status != 500 || rec.Errors[0].Panic {
		t.Fatalf("the errors are %+v", rec.Errors)
	}
	if summaries := list(t, client, "?limit=1"); summaries[0].Errors != 1 || summaries[0].Logs == 0 {
		t.Fatalf("the summary is %+v", summaries[0])
	}

	plain := newApp(t, map[string]string{"DEBUGBAR_ENABLED": "false"}, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/panic", func(r *web.Request) *web.Response { panic("kaboom") })
		},
	}).Get("/panic")
	panicked := client.Get("/panic").AssertInternalServerError()
	if panicked.Header.Get("Content-Type") != plain.Header.Get("Content-Type") || panicked.Status != plain.Status {
		t.Fatalf("the bar changed the error response: %d %s, without it %d %s", panicked.Status, panicked.Header.Get("Content-Type"), plain.Status, plain.Header.Get("Content-Type"))
	}
	rec = record(t, client, panicked.Header.Get("X-Debugbar-Id"))
	if len(rec.Errors) != 1 || !rec.Errors[0].Panic || rec.Errors[0].Type != "string" || rec.Errors[0].Message != "panic: kaboom" {
		t.Fatalf("the panic is %+v", rec.Errors)
	}
	if len(rec.Errors[0].Stack) == 0 || !strings.HasPrefix(rec.Errors[0].Stack[0], "debugbar_test.go:") {
		t.Fatalf("the panic's stack is %v", rec.Errors[0].Stack)
	}
}

func TestInertiaPages(t *testing.T) {
	r := routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/orders", func(r *web.Request) *web.Response {
				return inertia.Render("Seller/Orders/Index", inertia.Props{
					"orders": []int{1, 2},
					"stats": inertia.Defer(func(context.Context) (int, error) {
						return 3, nil
					}),
				})
			})
		},
		middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{Version: func(*web.Request) string { return "abc" }})
		},
		options: func(o *laravel.Options) {
			o.Views = fstest.MapFS{"app.html": {Data: []byte(`<!DOCTYPE html><html><head>{{.Head}}</head><body>{{.Body}}</body></html>`)}}
		},
	}
	client := newApp(t, nil, r)

	full := client.Get("/orders").AssertOK()
	if !strings.Contains(full.Body, `data-id="`+full.Header.Get("X-Debugbar-Id")+`"`) {
		t.Fatalf("the Inertia page has no bar: %s", full.Body)
	}
	rec := record(t, client, full.Header.Get("X-Debugbar-Id"))
	if rec.Kind != "inertia" || rec.Inertia == nil {
		t.Fatalf("the full visit is %+v %+v", rec.Summary, rec.Inertia)
	}
	if rec.Inertia.Component != "Seller/Orders/Index" || rec.Inertia.Version != "abc" || rec.Inertia.URL != "/orders" {
		t.Fatalf("the page is %+v", rec.Inertia)
	}
	if fmt.Sprint(rec.Inertia.Deferred["default"]) != "[stats]" || !strings.Contains(string(rec.Inertia.Props), `"orders":[1,2]`) {
		t.Fatalf("the page's props are %s, deferred %v", rec.Inertia.Props, rec.Inertia.Deferred)
	}

	partial := client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "abc").
		WithHeader("X-Inertia-Partial-Component", "Seller/Orders/Index").WithHeader("X-Inertia-Partial-Data", "stats").
		Get("/orders").AssertOK().AssertHeaderPresent("X-Debugbar-Id")
	if strings.Contains(partial.Body, "debugbar") {
		t.Fatalf("an Inertia visit got the bar: %s", partial.Body)
	}
	rec = record(t, client, partial.Header.Get("X-Debugbar-Id"))
	if rec.Kind != "inertia" || rec.Inertia == nil || rec.Inertia.Partial != "stats" || !strings.Contains(string(rec.Inertia.Props), `"stats":3`) {
		t.Fatalf("the partial reload is %+v %+v", rec.Summary, rec.Inertia)
	}
}

func jsonDecode(body string, into any) error {
	return json.Unmarshal([]byte(body), into)
}

type member struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (m member) AuthIdentifier() string    { return strconv.FormatInt(m.ID, 10) }
func (m member) AuthPassword() string      { return m.Password }
func (m member) AuthRememberToken() string { return "" }

func TestTheLoggedInUser(t *testing.T) {
	r := routes{web: func(route *routing.Router, _ *config.Config) {
		route.Get("/me", func(r *web.Request) *web.Response { return web.Text("me") })
	}}
	user := &member{ID: 900005, Name: "Ann", Email: "ann@example.com", Password: "$2y$hash"}

	plain := newApp(t, nil, r)
	rec := record(t, plain, plain.ActingAs(user).Get("/me").AssertOK().Header.Get("X-Debugbar-Id"))
	if fmt.Sprint(rec.User) != "map[id:900005]" {
		t.Fatalf("the user is %v, want only the id", rec.User)
	}
	rec = record(t, plain, plain.Get("/me").AssertOK().Header.Get("X-Debugbar-Id"))
	if rec.User != nil {
		t.Fatalf("a guest is %v", rec.User)
	}

	detailed := newApp(t, nil, r, debugbar.WithUser[member]())
	rec = record(t, detailed, detailed.ActingAs(user).Get("/me").AssertOK().Header.Get("X-Debugbar-Id"))
	if rec.User["name"] != "Ann" || rec.User["email"] != "ann@example.com" || rec.User["password"] != "***" || rec.User["id"] != float64(900005) {
		t.Fatalf("the user is %v", rec.User)
	}
}

func TestTheAssetsSurviveAnApplicationCatchAllRoute(t *testing.T) {
	client := newApp(t, nil, routes{web: func(route *routing.Router, _ *config.Config) {
		route.Get("/{rest...}", func(r *web.Request) *web.Response { return web.Text("shop page") })
	}})

	res := client.Get("/vendor/debugbar/debugbar.js").AssertOK().AssertHeader("Content-Type", "text/javascript; charset=utf-8")
	if strings.Contains(res.Body, "shop page") {
		t.Fatal("the catch-all route answered for the toolbar script")
	}
	client.Get("/vendor/debugbar/debugbar.css").AssertOK()
	client.Get("/vendor/debugbar/nope.js").AssertNotFound()
}

func TestTheTimelineHasRequestPhases(t *testing.T) {
	ownMiddleware := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response { return next(r) })
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Get("/phases", phasesHandler).Middleware(ownMiddleware)
			route.Get("/without", phasesHandler).Without(middleware.ValidateCSRFToken{})
		},
		bare: func(route *routing.Router, _ *config.Config) {
			route.Get("/hook", func(r *web.Request) *web.Response { return web.Text("ok") })
		},
	})

	res := client.Get("/phases").AssertOK()
	rec := record(t, client, res.Header.Get("X-Debugbar-Id"))

	byKind := map[string][]debugbar.Span{}
	for _, s := range rec.Timeline {
		byKind[s.Kind] = append(byKind[s.Kind], s)
	}
	var names []string
	for _, s := range byKind["middleware"] {
		names = append(names, s.Name)
	}
	// The global middleware after the bar, then the web group's, in the
	// order they run.
	want := []string{"middleware.SecurityHeaders", "middleware.TrustHosts", "middleware.HandleCORS",
		"middleware.SpoofMethods", "middleware.TrimStrings", "middleware.ConvertEmptyStrings",
		"middleware.EncryptCookies", "middleware.StartSession", "middleware.ValidateCSRFToken"}
	if fmt.Sprint(names) != fmt.Sprint(want) {
		t.Fatalf("middleware entries are %v, want %v", names, want)
	}
	for i := 1; i < len(byKind["middleware"]); i++ {
		outer, inner := byKind["middleware"][i-1], byKind["middleware"][i]
		if inner.Depth != outer.Depth+1 || inner.StartMS < outer.StartMS || inner.StartMS+inner.DurationMS > outer.StartMS+outer.DurationMS+0.001 {
			t.Fatalf("%s isn't nested in %s: %+v %+v", inner.Name, outer.Name, inner, outer)
		}
	}
	if len(byKind["routing"]) != 1 || len(byKind["handler"]) != 1 || len(byKind["response"]) != 1 || len(byKind["other"]) != 1 {
		t.Fatalf("phases are missing: %+v", rec.Timeline)
	}
	handler := byKind["handler"][0]
	if !strings.HasSuffix(handler.Name, "debugbar_test.phasesHandler") || handler.Attrs["route_middleware"] == "" {
		t.Fatalf("the handler entry is %+v", handler)
	}
	last := byKind["middleware"][len(byKind["middleware"])-1]
	if handler.Depth != last.Depth+1 || handler.StartMS < byKind["routing"][0].StartMS {
		t.Fatalf("the handler %+v isn't inside %+v after routing %+v", handler, last, byKind["routing"][0])
	}
	if len(byKind["db"]) != 1 {
		t.Fatalf("db entries are %+v", byKind["db"])
	}
	query := byKind["db"][0]
	if query.Depth != handler.Depth+1 || query.StartMS < handler.StartMS || query.StartMS+query.DurationMS > handler.StartMS+handler.DurationMS+0.001 {
		t.Fatalf("the query %+v isn't nested in the handler %+v", query, handler)
	}
	if byKind["other"][0].Name != "debugbar" || byKind["response"][0].StartMS < handler.StartMS+handler.DurationMS-0.001 {
		t.Fatalf("response/debugbar are %+v %+v", byKind["response"], byKind["other"])
	}
	for i := 2; i < len(rec.Timeline); i++ {
		if rec.Timeline[i].Kind != "boot" && rec.Timeline[i-1].Kind != "boot" && rec.Timeline[i].StartMS < rec.Timeline[i-1].StartMS {
			t.Fatalf("the timeline isn't in start order: %+v", rec.Timeline)
		}
	}
	for _, name := range rec.Route.Middleware {
		if strings.HasSuffix(name, "laravel-go-debugbar.mark") {
			t.Fatalf("the bar's marks show in the route's middleware: %v", rec.Route.Middleware)
		}
	}

	// A route without CSRF keeps that working, and shows no CSRF entry.
	rec = record(t, client, client.Get("/without").AssertOK().Header.Get("X-Debugbar-Id"))
	for _, s := range rec.Timeline {
		if s.Name == "middleware.ValidateCSRFToken" {
			t.Fatalf("a route without CSRF shows it: %+v", rec.Timeline)
		}
	}

	// A bare route has no group: its handler's time includes routing.
	rec = record(t, client, client.Get("/hook").AssertOK().Header.Get("X-Debugbar-Id"))
	found := false
	for _, s := range rec.Timeline {
		if s.Kind == "handler" && s.Attrs["includes"] == "routing" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the bare route's timeline is %+v", rec.Timeline)
	}
}

func phasesHandler(r *web.Request) *web.Response {
	if _, err := db.From(r).Exec(r, "select * from orders where id = ?", 1); err != nil {
		return web.Fail(err)
	}
	return web.Text("ok")
}

func TestTheBootIsShownOnTheFirstRequestOnly(t *testing.T) {
	client := newApp(t, nil, pageRoutes())

	first := record(t, client, client.Get("/api/orders").Header.Get("X-Debugbar-Id"))
	second := record(t, client, client.Get("/api/orders").Header.Get("X-Debugbar-Id"))

	if first.Boot == nil || !first.Boot.FirstRequest || first.Boot.ReadyMS <= 0 || first.Boot.StartedAt == "" {
		t.Fatalf("the first boot is %+v", first.Boot)
	}
	if second.Boot == nil || second.Boot.FirstRequest || second.Boot.UptimeS < first.Boot.UptimeS {
		t.Fatalf("the second boot is %+v", second.Boot)
	}
	boots := func(rec debugbar.Record) []debugbar.Span {
		var out []debugbar.Span
		for _, s := range rec.Timeline {
			if s.Kind == "boot" {
				out = append(out, s)
			}
		}
		return out
	}
	if b := boots(first); len(b) != 1 || b[0].StartMS != 0 || b[0].DurationMS != first.Boot.ReadyMS || b[0].Attrs["before_request"] != "true" {
		t.Fatalf("the first request's boot entry is %+v", b)
	}
	if b := boots(second); len(b) != 0 {
		t.Fatalf("the second request has a boot entry: %+v", b)
	}
}

func TestTheApplicationCanStillRemoveMiddleware(t *testing.T) {
	client := newApp(t, nil, routes{
		web: func(route *routing.Router, _ *config.Config) {
			route.Post("/form", func(r *web.Request) *web.Response { return web.Text("ok") })
		},
		middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Remove(middleware.ValidateCSRFToken{})
		},
	})

	// Without the CSRF check, a POST without a token passes.
	client.Post("/form", url.Values{"a": {"b"}}).AssertOK().AssertHeaderPresent("X-Debugbar-Id")
}
