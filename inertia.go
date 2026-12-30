package debugbar

import (
	"bytes"
	"encoding/json"
	"html"
	"mime"
	"regexp"

	"go.laravel.com/web"
)

// pageScript matches the script element that holds the Inertia page on a
// full page visit.
var pageScript = regexp.MustCompile(`(?s)<script[^>]*\sdata-page=["'][^"']*["'][^>]*>(.*?)</script>`)

// pageAttribute matches the older form, a data-page attribute holding the
// page as escaped JSON.
var pageAttribute = regexp.MustCompile(`\sdata-page="(\{[^"]*\})"`)

// inertiaPage returns the Inertia page res carries: the JSON body of an
// Inertia visit, or the page embedded in a full HTML visit. It is nil for
// any other response.
func inertiaPage(r *web.Request, res *web.Response) *InertiaInfo {
	if len(res.Body) == 0 {
		return nil
	}
	contentType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	var raw []byte
	switch {
	case res.Header.Get("X-Inertia") != "" && contentType == "application/json":
		raw = res.Body
	case contentType == "text/html" && bytes.Contains(res.Body, []byte("data-page")):
		if match := pageScript.FindSubmatch(res.Body); match != nil {
			raw = match[1]
		} else if match := pageAttribute.FindSubmatch(res.Body); match != nil {
			raw = []byte(html.UnescapeString(string(match[1])))
		}
	}
	if raw == nil {
		return nil
	}

	info := parsePage(raw)
	if info != nil {
		info.Partial = r.Header.Get("X-Inertia-Partial-Data")
	}

	return info
}

// parsePage reads an Inertia page object, or returns nil when raw isn't
// one.
func parsePage(raw []byte) *InertiaInfo {
	var page struct {
		Component     string              `json:"component"`
		URL           string              `json:"url"`
		Version       string              `json:"version"`
		Props         json.RawMessage     `json:"props"`
		DeferredProps map[string][]string `json:"deferredProps"`
	}
	if json.Unmarshal(raw, &page) != nil || page.Component == "" {
		return nil
	}
	info := &InertiaInfo{
		Component: page.Component,
		URL:       maskURL(page.URL),
		Version:   page.Version,
		Props:     append(json.RawMessage(nil), page.Props...),
		Deferred:  page.DeferredProps,
	}
	if len(info.Props) == 0 {
		info.Props = json.RawMessage("{}")
	}
	if info.Deferred == nil {
		info.Deferred = map[string][]string{}
	}

	return info
}
