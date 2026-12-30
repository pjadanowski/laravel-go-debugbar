package debugbar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/session"
	"go.laravel.com/web"
)

// Middleware records each request and injects the toolbar into HTML pages.
// The package adds it at the start of the global middleware, so it sees
// every response, including those of API and bare routes and errors.
type Middleware struct {
	bar *Debugbar
}

// neverRecorded are the paths whose requests are never recorded: the bar's
// own API and assets, and the usual health route.
var neverRecorded = []string{basePath, "/vendor/" + assetNamespace, "/up"}

// maxBody is the most of a request body the bar reads.
const maxBody = 64 << 10

// Handle implements [web.Middleware].
func (m Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	b := m.bar
	if b == nil || !b.active.Load() {
		return next(r)
	}
	s, st := b.current()
	if st == nil || skipped(r.URL.Path, s.except) {
		return next(r)
	}

	c := newCollector(b, s)
	request := captureRequest(r)

	res := next(r.WithContext(context.WithValue(r.Context(), collectorKey{}, c)))
	if res == nil {
		return res
	}
	if res.Header == nil {
		res.Header = http.Header{}
	}
	answered := time.Now()
	// A test's ActingAs, or a global middleware, authenticates the whole
	// request.
	c.observe(r)

	rec := c.record(r, res, request, answered)
	if !b.booted.Swap(true) {
		boot := b.bootInfo(answered, true)
		rec.Boot = &boot
		// The boot happened before any request: its own lane, not an
		// offset in this request.
		rec.Timeline = slices.Insert(rec.Timeline, 1, Span{
			Name: "Application boot (once per process)", Kind: "boot", StartMS: 0, DurationMS: boot.ReadyMS, Depth: 1,
			Attrs: map[string]string{"before_request": "true", "started_at": boot.StartedAt},
		})
	} else {
		boot := b.bootInfo(answered, false)
		rec.Boot = &boot
	}
	client := r.IP() + "\x00" + r.Header.Get("User-Agent")
	rec.RedirectFrom = b.redirects.follow(client, r.URL.Path, c.start)
	st.add(rec, func(id string) {
		if rec.Kind == "redirect" {
			b.redirects.remember(client, rec.Response.Redirect, id, time.Now())
		}
		res.Header.Set("X-Debugbar-Id", id)
		inject(res, id)
		rec.Response.SizeBytes = len(res.Body)
		rec.Response.Headers["X-Debugbar-Id"] = []string{id}
		// The bar's own work: building the record and injecting the bar.
		rec.Timeline = append(rec.Timeline, Span{
			Name: "debugbar", Kind: "other", StartMS: ms(answered.Sub(c.start)), DurationMS: ms(time.Since(answered)), Depth: 1,
			Attrs: map[string]string{"overhead": "true"},
		})
	})

	return res
}

// skipped reports whether requests to path aren't recorded.
func skipped(path string, except []string) bool {
	for _, prefix := range neverRecorded {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	for _, prefix := range except {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}

	return false
}

// captureRequest reads what the bar shows of the request before the
// application runs. The body is peeked, so the handler still reads all of
// it.
func captureRequest(r *web.Request) RequestInfo {
	info := RequestInfo{
		URL:     maskURL(r.Root() + r.URL.RequestURI()),
		Headers: maskHeaders(r.Header),
		Query:   maskValues(r.URL.Query()),
		Form:    map[string][]string{},
		IP:      r.IP(),
	}
	if r.Body == nil || r.Body == http.NoBody {
		return info
	}
	mediaType, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	isJSON := mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
	if !isJSON && mediaType != "application/x-www-form-urlencoded" && mediaType != "multipart/form-data" {
		return info
	}
	body, err := r.PeekBody(maxBody + 1)
	if err != nil || len(body) == 0 {
		return info
	}

	switch {
	case isJSON:
		if len(body) > maxBody {
			return info
		}
		var parsed any
		if json.Unmarshal(body, &parsed) == nil {
			info.JSON = maskAny(parsed)
		}
	case mediaType == "application/x-www-form-urlencoded":
		if len(body) > maxBody {
			// Drop the field cut off at the end.
			if amp := bytes.LastIndexByte(body, '&'); amp >= 0 {
				body = body[:amp]
			}
		}
		if values, err := url.ParseQuery(string(body)); err == nil || len(values) > 0 {
			info.Form = maskValues(values)
		}
	case mediaType == "multipart/form-data":
		info.Form = maskValues(multipartFields(body, params["boundary"]))
	}

	return info
}

// multipartFields returns the text fields in the start of a multipart body,
// and the names of its files.
func multipartFields(body []byte, boundary string) map[string][]string {
	fields := map[string][]string{}
	if boundary == "" {
		return fields
	}
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	for {
		part, err := reader.NextPart()
		if err != nil {
			return fields
		}
		name := part.FormName()
		if name == "" {
			continue
		}
		if filename := part.FileName(); filename != "" {
			fields[name] = append(fields[name], "(file) "+filename)
			continue
		}
		value, err := io.ReadAll(io.LimitReader(part, maxBody))
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return fields
		}
		fields[name] = append(fields[name], string(value))
	}
}

// record builds the request's record once the response is ready.
func (c *collector) record(r *web.Request, res *web.Response, request RequestInfo, answered time.Time) *Record {
	duration := answered.Sub(c.start)
	route := r.Route()
	routeNames := withoutMarks(route.Middleware)
	routeInfo := RouteInfo{Name: route.Name, Handler: route.Handler, Middleware: routeNames}
	if route.URI != "" {
		routeInfo.Pattern = r.Method + " " + route.URI
	}

	status := res.Status
	if status == 0 {
		status = http.StatusOK
	}
	if cause := res.Cause(); cause != nil {
		c.addError(cause, status)
	}

	rec := &Record{
		Request: request,
		Response: ResponseInfo{
			Headers:   maskHeaders(res.Header),
			SizeBytes: len(res.Body),
			Redirect:  maskURL(res.Header.Get("Location")),
		},
		Route:   routeInfo,
		Session: sessionData(r),
		Inertia: inertiaPage(r, res),
	}
	if cookies := res.Cookies(); len(cookies) > 0 {
		hidden := make([]string, len(cookies))
		for i, cookie := range cookies {
			hidden[i] = cookie.Name + "=" + masked
		}
		rec.Response.Headers["Set-Cookie"] = hidden
	}

	queries, spans, logs, errs := c.finish()
	rec.Queries, rec.NPlusOne, rec.Summary.QueryMS = c.buildQueries(queries)
	name := r.Method + " " + r.URL.Path
	if route.URI != "" {
		name = r.Method + " " + route.URI
	}
	phases := c.phaseEntries(c.finishedPhases(), route.Handler, routeNames, answered)
	rec.Timeline = c.buildTimeline(name, answered, phases, spans, queries)
	rec.Logs = append([]Log{}, logs...)
	rec.Errors = append([]ErrorInfo{}, errs...)
	rec.Runtime = c.runtimeInfo()
	rec.Runtime.LaravelVersion = laravel.Version

	switch {
	case c.user != nil:
		rec.User = c.user
	case c.userID != "":
		rec.User = userFromID(c.userID)
	case rec.Session != nil:
		if id, ok := rec.Session[session.UserIDKey]; ok && id != nil && id != masked {
			rec.User = userFromID(toText(id))
		}
	}

	rec.Summary = Summary{
		Time:        formatTime(c.start),
		Method:      r.Method,
		Path:        maskURL(r.URL.RequestURI()),
		Status:      status,
		DurationMS:  ms(duration),
		Route:       cmpOr(routeInfo.Name, routeInfo.Pattern),
		Kind:        kindOf(res, rec.Inertia != nil),
		Queries:     len(rec.Queries),
		QueryMS:     rec.Summary.QueryMS,
		Errors:      len(rec.Errors),
		Logs:        len(rec.Logs),
		MemoryBytes: rec.Runtime.MemoryBytes,
	}

	return rec
}

func cmpOr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func toText(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	encoded, _ := json.Marshal(v)

	return string(encoded)
}

// sessionData returns the request's session data with secrets masked, or
// nil when the route has no session. It never starts one.
func sessionData(r *web.Request) map[string]any {
	if !r.HasSession() {
		return nil
	}

	s := r.Session()
	data := maskMap(s.All())
	// The CSRF token and previous URL live beside the data, as Laravel
	// PHP's _token and _previous.url do inside it.
	if s.Token() != "" {
		data["_token"] = masked
	}
	if previous := s.PreviousURL(); previous != "" {
		data["_previous.url"] = maskURL(previous)
	}

	return data
}

// kindOf names the kind of response.
func kindOf(res *web.Response, inertia bool) string {
	status := res.Status
	contentType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	switch {
	case inertia:
		return "inertia"
	case status >= 300 && status < 400 && res.Header.Get("Location") != "":
		return "redirect"
	case contentType == "application/json" || strings.HasSuffix(contentType, "+json"):
		return "json"
	case contentType == "text/html":
		return "page"
	}

	return "other"
}

// snippet is what the bar adds to an HTML page.
func snippet(id string) string {
	return `<link rel="stylesheet" href="/vendor/debugbar/debugbar.css">` + "\n" +
		`<script src="/vendor/debugbar/debugbar.js" data-id="` + id + `" data-base="` + basePath + `" defer></script>` + "\n"
}

// inject adds the toolbar right before the last </body> of a full HTML
// page, and fixes Content-Length. A streamed, file or compressed body is
// left alone.
func inject(res *web.Response, id string) {
	if len(res.Body) == 0 {
		return
	}
	if encoding := res.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return
	}
	if res.Header.Get("X-Inertia") != "" {
		return
	}
	contentType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if contentType != "text/html" {
		return
	}
	at := bytes.LastIndex(res.Body, []byte("</body>"))
	if at < 0 {
		at = bytes.LastIndex(res.Body, []byte("</BODY>"))
	}
	if at < 0 {
		return
	}

	add := snippet(id)
	body := make([]byte, 0, len(res.Body)+len(add))
	body = append(body, res.Body[:at]...)
	body = append(body, add...)
	body = append(body, res.Body[at:]...)
	res.Body = body
	if res.Header.Get("Content-Length") != "" {
		res.Header.Set("Content-Length", strconv.Itoa(len(body)))
	}
}

// redirectWindow is how long a recorded redirect waits for its client to
// follow it.
const redirectWindow = 10 * time.Second

// redirects remembers the last recorded redirect of each client.
type redirects struct {
	mu      sync.Mutex
	pending map[string]pendingRedirect
}

type pendingRedirect struct {
	id, path string
	at       time.Time
}

// remember notes that client was sent to location by the record id.
func (rs *redirects) remember(client, location, id string, now time.Time) {
	target, err := url.Parse(location)
	if err != nil || location == "" {
		return
	}
	path := target.Path
	if path == "" {
		path = "/"
	}

	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.pending == nil {
		rs.pending = map[string]pendingRedirect{}
	}
	for key, p := range rs.pending {
		if now.Sub(p.at) > redirectWindow {
			delete(rs.pending, key)
		}
	}
	rs.pending[client] = pendingRedirect{id: id, path: path, at: now}
}

// follow returns the id of the redirect that sent client to path, started
// at start, or "".
func (rs *redirects) follow(client, path string, start time.Time) string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	p, ok := rs.pending[client]
	if !ok || p.path != path || start.Sub(p.at) > redirectWindow || start.Before(p.at.Add(-time.Second)) {
		return ""
	}
	delete(rs.pending, client)

	return p.id
}
