package debugbar

import (
	"net/http"
	"strconv"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// defaultLimit is how many summaries a list returns unless asked.
const defaultLimit = 50

// routes registers the JSON API as bare routes: no session, no CSRF.
func (b *Debugbar) routes(route *routing.Router, _ *config.Config) {
	route.Get(basePath+"/requests", b.list).Name("debugbar.requests")
	route.Get(basePath+"/requests/{id}", b.show).Name("debugbar.requests.show")
	route.Delete(basePath+"/requests", b.clear).Name("debugbar.requests.clear")
	// Laravel serves package assets only for requests no route matched, so an
	// application's catch-all route (such as /{shop}/{page}/{rest...}) would
	// hide them. This literal route wins over any wildcard.
	route.Get("/vendor/"+assetNamespace+"/{file}", asset).Name("debugbar.asset")
}

// asset serves the toolbar's script and stylesheet.
func asset(r *web.Request) *web.Response {
	name := r.PathValue("file")
	types := map[string]string{"debugbar.js": "text/javascript; charset=utf-8", "debugbar.css": "text/css; charset=utf-8"}
	kind, ok := types[name]
	body, err := public.ReadFile("public/" + name)
	if !ok || err != nil {
		return jsonResponse(http.StatusNotFound, map[string]string{"error": "not found"})
	}
	res := web.Text("")
	res.Body = body
	res.Header.Set("Content-Type", kind)
	res.Header.Set("Cache-Control", "no-cache")

	return res
}

// list answers GET /_debugbar/requests?after=<id>&limit=50.
func (b *Debugbar) list(r *web.Request) *web.Response {
	_, st := b.current()
	limit := defaultLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	requests := []Summary{}
	if st != nil {
		requests = st.list(r.URL.Query().Get("after"), limit)
	}

	return jsonResponse(http.StatusOK, map[string]any{"requests": requests})
}

// show answers GET /_debugbar/requests/{id}.
func (b *Debugbar) show(r *web.Request) *web.Response {
	_, st := b.current()
	if st != nil {
		if rec := st.get(r.PathValue("id")); rec != nil {
			return jsonResponse(http.StatusOK, rec)
		}
	}

	return jsonResponse(http.StatusNotFound, map[string]string{"error": "not found"})
}

// clear answers DELETE /_debugbar/requests.
func (b *Debugbar) clear(r *web.Request) *web.Response {
	if _, st := b.current(); st != nil {
		st.clear()
	}

	return web.NoContent().WithHeader("Cache-Control", "no-store")
}
