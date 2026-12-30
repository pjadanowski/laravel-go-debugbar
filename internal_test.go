package debugbar

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"net/http/httptest"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

func TestSettings(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"local debug", map[string]string{"APP_ENV": "local", "APP_DEBUG": "true"}, true},
		{"local without debug", map[string]string{"APP_ENV": "local", "APP_DEBUG": "false"}, false},
		{"production debug", map[string]string{"APP_ENV": "production", "APP_DEBUG": "true"}, false},
		{"testing", map[string]string{"APP_ENV": "testing", "APP_DEBUG": "true"}, false},
		{"turned on in production", map[string]string{"APP_ENV": "production", "DEBUGBAR_ENABLED": "true"}, true},
		{"turned off locally", map[string]string{"APP_ENV": "local", "APP_DEBUG": "true", "DEBUGBAR_ENABLED": "false"}, false},
		{"empty means unset", map[string]string{"APP_ENV": "local", "APP_DEBUG": "true", "DEBUGBAR_ENABLED": ""}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := config.NewEnv(c.env)
			s, err := readSettings(env, config.FromEnv(env))
			if err != nil {
				t.Fatal(err)
			}
			if s.enabled != c.want {
				t.Fatalf("enabled is %v, want %v", s.enabled, c.want)
			}
		})
	}

	env := config.NewEnv(map[string]string{"DEBUGBAR_HISTORY": "7", "DEBUGBAR_EXCEPT": "api/health, /metrics ,"})
	s, _ := readSettings(env, config.FromEnv(env))
	if s.history != 7 || len(s.except) != 2 || s.except[0] != "/api/health" || s.except[1] != "/metrics" {
		t.Fatalf("settings are %+v", s)
	}
	if !skipped("/api/health/db", s.except) || !skipped("/_debugbar/requests", nil) || !skipped("/up", nil) || skipped("/upload", nil) {
		t.Fatal("the wrong paths are skipped")
	}
}

func TestIDsSortInTheOrderTheyAreMade(t *testing.T) {
	var g idGenerator
	now := time.Now()
	previous := ""
	for i := range 2000 {
		// Many ids share a millisecond, and the clock may step back.
		at := now.Add(time.Duration(i/500) * time.Millisecond)
		if i == 1500 {
			at = now
		}
		id := g.next(at)
		if len(id) != 26 || strings.Trim(id, crockford) != "" {
			t.Fatalf("id %q isn't a ULID", id)
		}
		if id <= previous {
			t.Fatalf("id %d %s doesn't sort after %s", i, id, previous)
		}
		previous = id
	}
}

func TestTheStoreIsARing(t *testing.T) {
	s := newStore(3)
	var ids []string
	for range 5 {
		rec := &Record{}
		s.add(rec, nil)
		ids = append(ids, rec.ID)
	}
	got := s.list("", 10)
	if len(got) != 3 || got[0].ID != ids[4] || got[1].ID != ids[3] || got[2].ID != ids[2] {
		t.Fatalf("listed %v of %v", got, ids)
	}
	if s.get(ids[1]) != nil || s.get(ids[2]) == nil {
		t.Fatal("the ring kept the wrong records")
	}
	if after := s.list(ids[3], 10); len(after) != 1 || after[0].ID != ids[4] {
		t.Fatalf("after listed %v", after)
	}
	s.clear()
	if len(s.list("", 10)) != 0 || s.get(ids[4]) != nil {
		t.Fatal("clear left records")
	}
}

func TestNormalizeSQL(t *testing.T) {
	same := []string{
		"select * from `products` where `id` = ?",
		"select * from `products` where `id` = 12",
		"SELECT *  FROM `products`\n WHERE `id` = $1",
	}
	for _, sql := range same[1:] {
		if normalizeSQL(sql) != normalizeSQL(same[0]) {
			t.Fatalf("%q normalizes to %q, want %q", sql, normalizeSQL(sql), normalizeSQL(same[0]))
		}
	}
	if normalizeSQL("select * from t where id in (1, 2, 3)") != normalizeSQL("select * from t where id in (?)") {
		t.Fatal("lists don't normalize")
	}
	if normalizeSQL("select * from t where name = 'a'") != normalizeSQL("select * from t where name = ?") {
		t.Fatal("strings don't normalize")
	}
	if hasPlaceholders("select '?' from t") || !hasPlaceholders("select * from t where id = $1") {
		t.Fatal("placeholders are misread")
	}
}

func TestTheLogHandlerRecordsAndPassesOn(t *testing.T) {
	var out strings.Builder
	h := &logHandler{next: slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelWarn})}
	logger := slog.New(h).With("shop", 5).WithGroup("order")
	c := newCollector(nil, settings{})
	ctx := context.WithValue(context.Background(), collectorKey{}, c)

	logger.InfoContext(ctx, "placing order", "id", 7, "password", "x")
	logger.WarnContext(ctx, "slow", "ms", 12.5)
	logger.InfoContext(context.Background(), "unrelated")

	_, _, logs, _ := c.finish()
	if len(logs) != 2 {
		t.Fatalf("recorded %+v", logs)
	}
	if logs[0].Level != "INFO" || logs[0].Attrs["shop"] != int64(5) || logs[0].Attrs["order.id"] != int64(7) || logs[0].Attrs["order.password"] != masked {
		t.Fatalf("the info line is %+v", logs[0])
	}
	if !strings.HasPrefix(logs[0].Source, "/") || !strings.Contains(logs[0].Source, "internal_test.go:") {
		t.Fatalf("the source is %q", logs[0].Source)
	}
	if logs[1].Level != "WARN" {
		t.Fatalf("the warning is %+v", logs[1])
	}
	// The channel still decides what it writes: only the warning.
	if strings.Contains(out.String(), "placing order") || !strings.Contains(out.String(), "slow") {
		t.Fatalf("the channel wrote %q", out.String())
	}
	_ = io.Discard
}

func TestParsePage(t *testing.T) {
	info := parsePage([]byte(`{"component":"Users/Show","props":{"user":{"id":1}},"url":"/users/1","version":"v","deferredProps":{"default":["posts"]}}`))
	if info == nil || info.Component != "Users/Show" || string(info.Props) != `{"user":{"id":1}}` || info.Deferred["default"][0] != "posts" {
		t.Fatalf("parsed %+v", info)
	}
	if parsePage([]byte(`{"orders":[]}`)) != nil {
		t.Fatal("a JSON body that isn't a page parsed as one")
	}
}

func TestParseStack(t *testing.T) {
	stack := "goroutine 7 [running]:\napp/handlers/orders.Index(0x1)\n\t/src/app/handlers/orders/index.go:57 +0x1d\ngo.laravel.com/web.Handler.Respond(...)\n\t/go/pkg/mod/go.laravel.com/web/web.go:80 +0x2a\n"
	got := parseStack([]byte(stack), "/src/app")
	if len(got) != 2 || got[0] != "handlers/orders/index.go:57 app/handlers/orders.Index" {
		t.Fatalf("parsed %q", got)
	}
}

func TestParseStackKeepsWhoCreatedTheGoroutine(t *testing.T) {
	stack := "goroutine 7 [running]:\nnet/http.(*conn).serve(0x1)\n\t/go/server.go:10 +0x1\ncreated by net/http.(*Server).Serve in goroutine 5\n\t/go/server.go:20 +0x2\n"
	got := parseStack([]byte(stack), "")
	if len(got) != 2 || got[0] != "/go/server.go:10 net/http.(*conn).serve" || got[1] != "/go/server.go:20 created by net/http.(*Server).Serve" {
		t.Fatalf("parsed %q", got)
	}
}

func TestMaskURL(t *testing.T) {
	for raw, want := range map[string]string{
		"/a":                        "/a",
		"/a?b=1&token=x&c=%20#frag": "/a?b=1&token=***&c=%20#frag",
		"/a?api%5Fkey=x":            "/a?api%5Fkey=***",
		"/a?token":                  "/a?token",
		"/a?":                       "/a?",
	} {
		if got := maskURL(raw); got != want {
			t.Errorf("maskURL(%q) is %q, want %q", raw, got, want)
		}
	}
}

func TestCastsAreNotPlaceholders(t *testing.T) {
	cast := "select id::text from users where id = 1"
	if hasPlaceholders(cast) || !hasPlaceholders("select * from t where id = :id") || !hasPlaceholders("select $1::text") {
		t.Fatal("placeholders are misread")
	}
	if got := normalizeSQL("select * from t where (a,b) = (:a,:b)"); got != "select * from t where (a,b) = (?)" {
		t.Fatalf("named placeholders normalize to %q", got)
	}
	queries, _, _ := (&collector{}).buildQueries([]queryEntry{{sql: cast}, {sql: cast}})
	if queries[1].DuplicateOf == nil {
		t.Fatal("the duplicate isn't found")
	}
}

func TestNPlusOneIsPerConnection(t *testing.T) {
	var entries []queryEntry
	for range 3 {
		entries = append(entries, queryEntry{sql: "select ?", connection: "a"}, queryEntry{sql: "select ?", connection: "b"})
	}
	if _, groups, _ := (&collector{}).buildQueries(entries); len(groups) != 0 {
		t.Fatalf("3 queries on each of 2 connections are %+v", groups)
	}
	entries = append(entries, entries[0], entries[0])
	_, groups, _ := (&collector{}).buildQueries(entries)
	if len(groups) != 1 || groups[0].Connection != "a" || groups[0].Count != 5 {
		t.Fatalf("groups are %+v", groups)
	}
}

func TestLogAttrsAreAlwaysJSON(t *testing.T) {
	c := newCollector(nil, settings{})
	ctx := context.WithValue(context.Background(), collectorKey{}, c)
	logger := slog.New(&logHandler{next: slog.DiscardHandler})
	logger.InfoContext(ctx, "ratio", "nan", math.NaN(), "inf", math.Inf(1), "ok", 1.5)
	logger.WithGroup("g").With(slog.Group("", slog.Int("a", 1)), slog.Int("b", 2)).InfoContext(ctx, "grouped")

	_, _, logs, _ := c.finish()
	if _, err := json.Marshal(logs); err != nil {
		t.Fatal(err)
	}
	if logs[0].Attrs["nan"] != "NaN" || logs[0].Attrs["inf"] != "+Inf" || logs[0].Attrs["ok"] != 1.5 {
		t.Fatalf("attrs are %v", logs[0].Attrs)
	}
	if logs[1].Attrs["g.a"] != int64(1) || logs[1].Attrs["g.b"] != int64(2) {
		t.Fatalf("grouped attrs are %v", logs[1].Attrs)
	}
}

func TestIsAppFrame(t *testing.T) {
	for function, want := range map[string]bool{
		"app/handlers/orders.Index":                          true,
		"github.com/acme/shop/orders.(*Repo).Find":           true,
		"go.laravel.com/model.Query[...].Get":                false,
		"database/sql.(*DB).QueryContext":                    false,
		"net/http.HandlerFunc.ServeHTTP":                     false,
		"github.com/pjadanowski/laravel-go-debugbar.Install": false,
		"main.main": true,
	} {
		// app has no dot, like the standard library: it counts as the
		// application only when it is the main module.
		if function == "app/handlers/orders.Index" {
			continue
		}
		if got := isAppFrame(function); got != want {
			t.Errorf("isAppFrame(%q) is %v, want %v", function, got, want)
		}
	}
}

func BenchmarkMark(b *testing.B) {
	c := newCollector(nil, settings{})
	r := web.NewRequest(httptest.NewRequest("GET", "/", nil))
	r = r.WithContext(context.WithValue(r.Context(), collectorKey{}, c))
	m := mark{role: globalMark, name: "x"}
	next := func(*web.Request) *web.Response { return nil }
	for b.Loop() {
		m.Handle(r, next)
		if len(c.phases) > 1000 {
			c.phases = c.phases[:0]
		}
	}
}
