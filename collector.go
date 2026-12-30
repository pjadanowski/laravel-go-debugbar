package debugbar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"runtime/metrics"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type collectorKey struct{}

// collectorFrom returns the collector of the request ctx belongs to, or nil.
func collectorFrom(ctx context.Context) *collector {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Value(collectorKey{}).(*collector)

	return c
}

// collector gathers what happens during one request. Queries, spans, logs
// and errors may arrive from any goroutine the request starts.
type collector struct {
	bar      *Debugbar
	settings settings
	start    time.Time

	allocs, gcs uint64

	mu      sync.Mutex
	done    bool
	queries []queryEntry
	spans   []spanEntry
	phases  []phaseEntry
	// renderStart is when the first view render began.
	renderStart time.Time
	logs        []Log
	errors      []ErrorInfo
	userID      string
	user        map[string]any
	userSeen    bool
}

type queryEntry struct {
	sql        string
	connection string
	start      time.Time
	duration   time.Duration
	source     string
}

type spanEntry struct {
	name     string
	kind     trace.SpanKind
	id       trace.SpanID
	parent   trace.SpanID
	start    time.Time
	end      time.Time
	attrs    []attribute.KeyValue
	isServer bool
}

func newCollector(b *Debugbar, s settings) *collector {
	c := &collector{bar: b, settings: s, start: time.Now()}
	c.allocs, c.gcs = runtimeCounters()

	return c
}

// runtimeCounters returns the bytes the heap has allocated and the GC cycles
// run since the process started. Reading them doesn't stop the world.
func runtimeCounters() (allocs, gcs uint64) {
	samples := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}, {Name: "/gc/cycles/total:gc-cycles"}}
	metrics.Read(samples)
	if samples[0].Value.Kind() == metrics.KindUint64 {
		allocs = samples[0].Value.Uint64()
	}
	if samples[1].Value.Kind() == metrics.KindUint64 {
		gcs = samples[1].Value.Uint64()
	}

	return allocs, gcs
}

func (c *collector) addQuery(q db.ExecutedQuery) {
	now := time.Now()
	source := sourceOfCaller(c.settings.basePath)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done {
		return
	}
	c.queries = append(c.queries, queryEntry{
		sql:        q.SQL,
		connection: q.Connection,
		start:      now.Add(-q.Duration),
		duration:   q.Duration,
		source:     source,
	})
}

func (c *collector) addSpan(s sdktrace.ReadOnlySpan) {
	entry := spanEntry{
		name:     s.Name(),
		kind:     s.SpanKind(),
		id:       s.SpanContext().SpanID(),
		parent:   s.Parent().SpanID(),
		start:    s.StartTime(),
		end:      s.EndTime(),
		attrs:    s.Attributes(),
		isServer: s.SpanKind() == trace.SpanKindServer,
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.done {
		c.spans = append(c.spans, entry)
	}
}

func (c *collector) addLog(entry Log) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.done {
		c.logs = append(c.logs, entry)
	}
}

// addError records err, unless the same error is already recorded. A zero
// status is read from err.
func (c *collector) addError(err error, status int) {
	if err == nil {
		return
	}
	if status == 0 {
		status = web.StatusOf(err)
	}
	info := ErrorInfo{Message: err.Error(), Type: fmt.Sprintf("%T", err), Status: status, Stack: []string{}}
	if panicked, ok := errors.AsType[*web.PanicError](err); ok {
		info.Panic = true
		info.Type = fmt.Sprintf("%T", panicked.Value)
		info.Stack = parseStack(panicked.Stack, c.settings.basePath)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done {
		return
	}
	for _, seen := range c.errors {
		if seen.Message == info.Message && seen.Panic == info.Panic {
			return
		}
	}
	c.errors = append(c.errors, info)
}

// observe learns the logged-in user from ctx, which carries the request's
// authentication inside the route's middleware.
func (c *collector) observe(ctx context.Context) {
	c.mu.Lock()
	seen := c.userSeen || c.done
	c.mu.Unlock()
	if seen {
		return
	}
	// auth.ID panics for a user type without an ID field: the bar then
	// shows no user rather than failing the request.
	defer func() { _ = recover() }()
	id := auth.ID(ctx)
	if id == "" {
		return
	}
	var user map[string]any
	if c.bar != nil && c.bar.userOf != nil {
		if u := c.bar.userOf(ctx); u != nil {
			user = toMap(u)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.userSeen || c.done {
		return
	}
	c.userSeen, c.userID, c.user = true, id, user
}

// finish stops collecting and returns what was collected, along with the
// runtime counters' change.
func (c *collector) finish() (queries []queryEntry, spans []spanEntry, logs []Log, errs []ErrorInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.done = true

	return c.queries, c.spans, c.logs, c.errors
}

// finishedPhases returns the marks' timings, once finish has run.
func (c *collector) finishedPhases() []phaseEntry {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.phases
}

// buildQueries turns the queries into the record's, marking duplicates and
// finding N+1 groups.
func (c *collector) buildQueries(entries []queryEntry) ([]Query, []NPlusOne, float64) {
	queries := make([]Query, 0, len(entries))
	first := map[string]int{}
	type group struct {
		sql, connection, source string
		count                   int
		total                   time.Duration
		order                   int
	}
	groups := map[string]*group{}
	var total time.Duration
	for i, e := range entries {
		q := Query{
			SQL:        e.sql,
			Bindings:   nil,
			DurationMS: ms(e.duration),
			StartMS:    ms(e.start.Sub(c.start)),
			Connection: e.connection,
			Source:     e.source,
		}
		if q.StartMS < 0 {
			q.StartMS = 0
		}
		// Without bindings, two queries are only known to be the same when
		// their SQL has no placeholders.
		if !hasPlaceholders(e.sql) {
			key := e.connection + "\x00" + e.sql
			if j, ok := first[key]; ok {
				q.DuplicateOf = &j
			} else {
				first[key] = i
			}
		}
		queries = append(queries, q)
		total += e.duration

		shape := e.connection + "\x00" + normalizeSQL(e.sql)
		g := groups[shape]
		if g == nil {
			g = &group{sql: e.sql, connection: e.connection, source: e.source, order: i}
			groups[shape] = g
		}
		g.count++
		g.total += e.duration
	}

	nPlusOne := []NPlusOne{}
	var found []*group
	for _, g := range groups {
		if g.count >= nPlusOneThreshold {
			found = append(found, g)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].count != found[j].count {
			return found[i].count > found[j].count
		}
		return found[i].order < found[j].order
	})
	for _, g := range found {
		nPlusOne = append(nPlusOne, NPlusOne{SQL: g.sql, Connection: g.connection, Count: g.count, TotalMS: ms(g.total), Source: g.source})
	}

	return queries, nPlusOne, ms(total)
}

// nPlusOneThreshold is how many times one query shape must run to be
// flagged as N+1.
const nPlusOneThreshold = 5

// buildTimeline returns the request's entry, then its phases and spans in
// start order, each nested under the entries whose time contains it. Without
// spans, each query gets an entry.
func (c *collector) buildTimeline(name string, end time.Time, phases []timed, spans []spanEntry, queries []queryEntry) []Span {
	entries := append([]timed(nil), phases...)
	hasDB := false
	for _, s := range spans {
		attrs := make(map[string]string, len(s.attrs))
		for _, kv := range s.attrs {
			attrs[string(kv.Key)] = kv.Value.Emit()
		}
		kind := spanKind(s.name, s.kind, attrs)
		if kind == "db" {
			hasDB = true
		}
		entries = append(entries, timed{span: Span{Name: s.name, Kind: kind, Attrs: attrs}, start: s.start, end: s.end})
	}
	if !hasDB {
		for _, q := range queries {
			entries = append(entries, timed{
				span:  Span{Name: firstWords(q.sql), Kind: "db", Attrs: map[string]string{"db.query.text": q.sql, "db.connection": q.connection}},
				start: q.start, end: q.start.Add(q.duration),
			})
		}
	}
	for i := range entries {
		if entries[i].start.Before(c.start) {
			entries[i].start = c.start
		}
		if entries[i].end.Before(entries[i].start) {
			entries[i].end = entries[i].start
		}
	}
	// Earlier first; of two that start together, the longer contains the
	// other.
	sort.SliceStable(entries, func(i, j int) bool {
		if !entries[i].start.Equal(entries[j].start) {
			return entries[i].start.Before(entries[j].start)
		}
		return entries[i].end.After(entries[j].end)
	})

	timeline := []Span{{Name: name, Kind: "request", StartMS: 0, DurationMS: ms(end.Sub(c.start)), Depth: 0, Attrs: map[string]string{}}}
	var open []timed
	for _, e := range entries {
		for len(open) > 0 {
			top := open[len(open)-1]
			if !e.start.Before(top.start) && !e.end.After(top.end) {
				break
			}
			open = open[:len(open)-1]
		}
		span := e.span
		span.StartMS = ms(e.start.Sub(c.start))
		span.DurationMS = ms(e.end.Sub(e.start))
		span.Depth = len(open) + 1
		if span.Attrs == nil {
			span.Attrs = map[string]string{}
		}
		timeline = append(timeline, span)
		open = append(open, e)
	}

	return timeline
}

// spanKind sorts a span into one of the timeline's kinds.
func spanKind(name string, kind trace.SpanKind, attrs map[string]string) string {
	lower := strings.ToLower(name)
	switch {
	case attrs["db.system.name"] == "redis" || attrs["db.system"] == "redis":
		return "redis"
	case attrs["db.system.name"] != "" || attrs["db.system"] != "" || lower == "begin" || lower == "commit" || lower == "rollback":
		return "db"
	case strings.HasPrefix(lower, "cache."):
		return "cache"
	case strings.HasPrefix(lower, "mail.") || strings.HasPrefix(lower, "sms."):
		return "mail"
	case attrs["messaging.system"] != "" || strings.HasPrefix(lower, "queue") || strings.HasPrefix(lower, "job"):
		return "queue"
	case strings.HasPrefix(lower, "view") || strings.HasPrefix(lower, "render"):
		return "view"
	case kind == trace.SpanKindClient && (attrs["http.request.method"] != "" || attrs["url.full"] != ""):
		return "http"
	}

	return "other"
}

// firstWords returns the first words of sql, for a timeline entry's name.
func firstWords(sql string) string {
	fields := strings.Fields(sql)
	if len(fields) > 4 {
		fields = fields[:4]
	}

	return strings.Join(fields, " ")
}

// toMap returns v's JSON fields, with secrets masked.
func toMap(v any) map[string]any {
	encoded, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(encoded, &m) != nil {
		return nil
	}

	return maskMap(m)
}

// userFromID returns the user record for an id seen only as text.
func userFromID(id string) map[string]any {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return map[string]any{"id": n}
	}

	return map[string]any{"id": id}
}

// parseStack turns a runtime/debug stack into "file:line function" lines.
func parseStack(stack []byte, basePath string) []string {
	lines := strings.Split(strings.TrimSpace(string(stack)), "\n")
	out := []string{}
	for i := 1; i+1 < len(lines); i += 2 {
		function := strings.TrimSpace(lines[i])
		// A frame ends with its arguments, "created by" with a goroutine.
		if open := strings.LastIndex(function, "("); open > 0 && strings.HasSuffix(function, ")") {
			function = function[:open]
		}
		function, _, _ = strings.Cut(function, " in goroutine ")
		file := strings.TrimSpace(lines[i+1])
		if plus := strings.Index(file, " +0x"); plus >= 0 {
			file = file[:plus]
		}
		out = append(out, relative(file, basePath)+" "+function)
	}

	return out
}

// runtimeInfo returns the runtime's state at the end of the request.
func (c *collector) runtimeInfo() RuntimeInfo {
	allocs, gcs := runtimeCounters()

	return RuntimeInfo{
		GoVersion:   runtime.Version(),
		Goroutines:  runtime.NumGoroutine(),
		MemoryBytes: allocs - c.allocs,
		GCRuns:      gcs - c.gcs,
		AppEnv:      c.settings.appEnv,
	}
}
