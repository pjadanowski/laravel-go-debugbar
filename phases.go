package debugbar

import (
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/web"
)

// A mark is a middleware the bar puts between the application's middleware
// to time them. Laravel matches middleware by type (Remove, Replace, a
// route's Without, laraveltest's session detection), so the bar never wraps
// a middleware: it adds marks of its own type next to them instead. A mark
// times everything its next does, which is the middleware after it.
type mark struct {
	role markRole
	// name is the middleware the mark times, as web.Stack.Names gives it.
	name string
}

type markRole uint8

const (
	// globalMark times one global middleware.
	globalMark markRole = iota
	// globalEnd times what follows the global middleware: routing, the
	// route's middleware and handler.
	globalEnd
	// groupMark times one middleware of the web or API group.
	groupMark
	// groupEnd times what follows the group: the route's own middleware
	// and its handler.
	groupEnd
)

// markName is how marks appear in Route().Middleware, which the bar hides.
const markName = thisPackage + ".mark"

func (m mark) Handle(r *web.Request, next web.Next) *web.Response {
	c := collectorFrom(r.Context())
	if c == nil {
		return next(r)
	}
	start := time.Now()
	res := next(r)
	c.addPhase(phaseEntry{role: m.role, name: m.name, start: start, end: time.Now()})

	return res
}

// phaseEntry is what one mark timed.
type phaseEntry struct {
	role       markRole
	name       string
	start, end time.Time
}

func (c *collector) addPhase(p phaseEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.done {
		c.phases = append(c.phases, p)
	}
}

// noteRender notes the start of a view render, the first one only.
func (c *collector) noteRender(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.done && c.renderStart.IsZero() {
		c.renderStart = at
	}
}

// insertMarks puts marks around the middleware the application ends up
// with. It runs after the application's own Middleware option, so the
// stacks are final.
func (b *Debugbar) insertMarks(m *laravel.Middleware) {
	if !b.active.Load() {
		return
	}
	ours := slices.IndexFunc(m.Global, func(mw web.Middleware) bool {
		_, ok := mw.(Middleware)
		return ok
	})
	if ours >= 0 {
		m.Global = interleave(m.Global, ours+1, globalMark, globalEnd)
	}
	m.Web = interleave(m.Web, 0, groupMark, groupEnd)
	m.API = interleave(m.API, 0, groupMark, groupEnd)
}

// interleave returns stack with a mark before each middleware from index
// from on, and one at the end.
func interleave(stack web.Stack, from int, each, end markRole) web.Stack {
	names := stack.Names()
	out := make(web.Stack, 0, 2*len(stack)+1)
	out = append(out, stack[:from]...)
	for i := from; i < len(stack); i++ {
		out = append(out, mark{role: each, name: names[i]}, stack[i])
	}

	return append(out, mark{role: end})
}

// withoutMarks returns the route's middleware names without the bar's
// marks.
func withoutMarks(names []string) []string {
	out := []string{}
	for _, name := range names {
		if name != markName {
			out = append(out, name)
		}
	}

	return out
}

// shortName shortens a middleware's qualified name, such as
// go.laravel.com/auth.Session[app/models.User] to auth.Session.
func shortName(name string) string {
	if bracket := strings.IndexByte(name, '['); bracket >= 0 {
		name = name[:bracket]
	}
	if slash := strings.LastIndexByte(name, '/'); slash >= 0 {
		name = name[slash+1:]
	}

	return name
}

// timed is a timeline entry before its depth and offsets are known.
type timed struct {
	span       Span
	start, end time.Time
}

// phaseEntries turns the marks' timings into timeline entries: each
// middleware, routing, the handler and the response. routeNames are the
// route's middleware, so marks of middleware the route goes Without are
// dropped. answered is when the bar's middleware got the response back.
func (c *collector) phaseEntries(phases []phaseEntry, handlerName string, routeNames []string, answered time.Time) []timed {
	var out []timed
	var global, group *phaseEntry
	var groupStart time.Time
	for i := range phases {
		p := &phases[i]
		if (p.role == groupMark || p.role == groupEnd) && (groupStart.IsZero() || p.start.Before(groupStart)) {
			groupStart = p.start
		}
		switch p.role {
		case globalEnd:
			global = p
		case groupEnd:
			group = p
		case groupMark:
			if !slices.Contains(routeNames, p.name) {
				continue
			}
			fallthrough
		case globalMark:
			out = append(out, timed{
				span:  Span{Name: shortName(p.name), Kind: "middleware", Attrs: map[string]string{"type": p.name, "timing": "inclusive"}},
				start: p.start, end: p.end,
			})
		}
	}

	handler := group
	handlerAttrs := map[string]string{}
	if global != nil && !groupStart.IsZero() {
		out = append(out, timed{span: Span{Name: "Routing", Kind: "routing", Attrs: map[string]string{}}, start: global.start, end: groupStart})
	} else if global != nil && handler == nil {
		// A bare route has no group, so its handler's time includes routing.
		handler = global
		handlerAttrs["includes"] = "routing"
	}
	if handler == nil {
		return out
	}
	// The route's own middleware run after the group's marks, inside the
	// handler's time.
	if own := ownMiddleware(routeNames, phases); len(own) > 0 {
		handlerAttrs["route_middleware"] = strings.Join(own, ", ")
	}
	handlerAttrs["handler"] = handlerName
	out = append(out, timed{span: Span{Name: cmpOr(handlerName, "handler"), Kind: "handler", Attrs: handlerAttrs}, start: handler.start, end: handler.end})

	if !c.renderStart.IsZero() && !c.renderStart.Before(handler.start) && c.renderStart.Before(handler.end) {
		out = append(out, timed{
			span:  Span{Name: "View render", Kind: "render", Attrs: map[string]string{"end": "approximate: the handler's end"}},
			start: c.renderStart, end: handler.end,
		})
	}
	if answered.After(handler.end) {
		out = append(out, timed{span: Span{Name: "Response", Kind: "response", Attrs: map[string]string{}}, start: handler.end, end: answered})
	}

	return out
}

// ownMiddleware returns the route middleware that the group's marks don't
// time: the route's own.
func ownMiddleware(routeNames []string, phases []phaseEntry) []string {
	timed := map[string]int{}
	for _, p := range phases {
		if p.role == groupMark {
			timed[p.name]++
		}
	}
	var own []string
	for _, name := range routeNames {
		if timed[name] > 0 {
			timed[name]--
			continue
		}
		own = append(own, shortName(name))
	}

	return own
}
