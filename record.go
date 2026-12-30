package debugbar

import (
	"encoding/json"
	"math"
	"time"
)

// Summary is one request in the history list.
type Summary struct {
	ID          string  `json:"id"`
	Time        string  `json:"time"`
	Method      string  `json:"method"`
	Path        string  `json:"path"`
	Status      int     `json:"status"`
	DurationMS  float64 `json:"duration_ms"`
	Route       string  `json:"route"`
	Kind        string  `json:"kind"`
	Queries     int     `json:"queries"`
	QueryMS     float64 `json:"query_ms"`
	Errors      int     `json:"errors"`
	Logs        int     `json:"logs"`
	MemoryBytes uint64  `json:"memory_bytes"`
}

// Record is everything the bar collected about one request. It carries the
// Summary's fields, except that "route" is the route object: the summary's
// route string is Route.Name, or else Route.Pattern.
type Record struct {
	Summary

	Request  RequestInfo    `json:"request"`
	Response ResponseInfo   `json:"response"`
	Route    RouteInfo      `json:"route"`
	Session  map[string]any `json:"session"`
	User     map[string]any `json:"user"`
	Inertia  *InertiaInfo   `json:"inertia"`
	Queries  []Query        `json:"queries"`
	NPlusOne []NPlusOne     `json:"n_plus_one"`
	Timeline []Span         `json:"timeline"`
	Logs     []Log          `json:"logs"`
	Errors   []ErrorInfo    `json:"errors"`
	Runtime  RuntimeInfo    `json:"runtime"`

	// RedirectFrom is the id of the recorded redirect that sent the browser
	// here, when the same client (IP and User-Agent) followed it within
	// redirectWindow. The browser follows redirects silently, so this links
	// a POST to the GET it led to.
	RedirectFrom string `json:"redirect_from,omitempty"`

	// Boot is the process's start, once per process rather than per
	// request.
	Boot *BootInfo `json:"boot,omitempty"`
}

// RequestInfo is the incoming request.
type RequestInfo struct {
	URL     string              `json:"url"`
	Headers map[string][]string `json:"headers"`
	Query   map[string][]string `json:"query"`
	Form    map[string][]string `json:"form"`
	JSON    any                 `json:"json"`
	IP      string              `json:"ip"`
}

// ResponseInfo is the response sent.
type ResponseInfo struct {
	Headers   map[string][]string `json:"headers"`
	SizeBytes int                 `json:"size_bytes"`
	Redirect  string              `json:"redirect"`
}

// RouteInfo is the matched route.
type RouteInfo struct {
	Name       string   `json:"name"`
	Pattern    string   `json:"pattern"`
	Handler    string   `json:"handler"`
	Middleware []string `json:"middleware"`
}

// InertiaInfo is the Inertia page a response carried.
type InertiaInfo struct {
	Component string              `json:"component"`
	URL       string              `json:"url"`
	Version   string              `json:"version"`
	Props     json.RawMessage     `json:"props"`
	Deferred  map[string][]string `json:"deferred"`
	Partial   string              `json:"partial"`
}

// Query is one database query.
type Query struct {
	SQL         string  `json:"sql"`
	Bindings    []any   `json:"bindings"`
	DurationMS  float64 `json:"duration_ms"`
	StartMS     float64 `json:"start_ms"`
	Connection  string  `json:"connection"`
	Source      string  `json:"source"`
	DuplicateOf *int    `json:"duplicate_of"`
}

// NPlusOne is a query shape that ran many times on one connection in one
// request.
type NPlusOne struct {
	SQL        string  `json:"sql"`
	Connection string  `json:"connection"`
	Count      int     `json:"count"`
	TotalMS    float64 `json:"total_ms"`
	Source     string  `json:"source"`
}

// Span is one entry of the timeline.
type Span struct {
	Name       string            `json:"name"`
	Kind       string            `json:"kind"`
	StartMS    float64           `json:"start_ms"`
	DurationMS float64           `json:"duration_ms"`
	Depth      int               `json:"depth"`
	Attrs      map[string]string `json:"attrs"`
}

// Log is one log record.
type Log struct {
	Time    string         `json:"time"`
	Level   string         `json:"level"`
	Message string         `json:"message"`
	Attrs   map[string]any `json:"attrs"`
	Source  string         `json:"source"`
}

// ErrorInfo is one error or panic.
type ErrorInfo struct {
	Message string   `json:"message"`
	Type    string   `json:"type"`
	Status  int      `json:"status"`
	Stack   []string `json:"stack"`
	Panic   bool     `json:"panic"`
}

// RuntimeInfo is the Go runtime around the request.
type RuntimeInfo struct {
	GoVersion      string `json:"go_version"`
	Goroutines     int    `json:"goroutines"`
	MemoryBytes    uint64 `json:"memory_bytes"`
	GCRuns         uint64 `json:"gc_runs"`
	AppEnv         string `json:"app_env"`
	LaravelVersion string `json:"laravel_version"`
}

// timeFormat is RFC 3339 with milliseconds.
const timeFormat = "2006-01-02T15:04:05.000Z07:00"

func formatTime(t time.Time) string {
	return t.UTC().Format(timeFormat)
}

// ms returns d in milliseconds, rounded to microseconds.
func ms(d time.Duration) float64 {
	return math.Round(float64(d.Nanoseconds())/1e3) / 1e3
}
