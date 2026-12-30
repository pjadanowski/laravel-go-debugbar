package debugbar

import (
	"net/http"
	"net/url"
	"strings"
)

// masked replaces a secret value.
const masked = "***"

// secretHeaders are headers whose values are always masked.
var secretHeaders = map[string]bool{
	"Cookie":              true,
	"Set-Cookie":          true,
	"Authorization":       true,
	"Proxy-Authorization": true,
	"X-Csrf-Token":        true,
	"X-Xsrf-Token":        true,
}

// secretWords mark a field, session key or header as secret.
var secretWords = []string{
	"password", "passwd", "secret", "token", "api_key", "apikey", "api-key",
	"authorization", "cvc", "cvv", "card_number", "cardnumber", "ssn",
	"fingerprint", "private_key",
}

// isSecret reports whether a field named name holds a secret.
func isSecret(name string) bool {
	lower := strings.ToLower(name)
	for _, word := range secretWords {
		if strings.Contains(lower, word) {
			return true
		}
	}

	return false
}

// urlHeaders are headers whose values are URLs, which may carry secrets in
// their query.
var urlHeaders = map[string]bool{
	"Content-Location":   true,
	"Location":           true,
	"Referer":            true,
	"X-Inertia-Location": true,
}

// maskURL masks the secret parameters in the query of raw, such as the token
// of a password reset link, and leaves the rest of it as it is.
func maskURL(raw string) string {
	base, query, ok := strings.Cut(raw, "?")
	if !ok {
		return raw
	}
	query, fragment, hasFragment := strings.Cut(query, "#")
	pairs := strings.Split(query, "&")
	for i, pair := range pairs {
		key, _, hasValue := strings.Cut(pair, "=")
		name, err := url.QueryUnescape(key)
		if err != nil {
			name = key
		}
		if hasValue && isSecret(name) {
			pairs[i] = key + "=" + masked
		}
	}
	out := base + "?" + strings.Join(pairs, "&")
	if hasFragment {
		out += "#" + fragment
	}

	return out
}

// maskHeaders returns a copy of h with secret values masked.
func maskHeaders(h http.Header) map[string][]string {
	out := make(map[string][]string, len(h))
	for name, values := range h {
		canonical := http.CanonicalHeaderKey(name)
		if secretHeaders[canonical] || isSecret(name) {
			hidden := make([]string, len(values))
			for i := range hidden {
				hidden[i] = masked
			}
			out[canonical] = hidden
			continue
		}
		copied := append([]string(nil), values...)
		if urlHeaders[canonical] {
			for i := range copied {
				copied[i] = maskURL(copied[i])
			}
		}
		out[canonical] = copied
	}

	return out
}

// maskValues returns a copy of form or query values with secret fields
// masked.
func maskValues(values map[string][]string) map[string][]string {
	out := make(map[string][]string, len(values))
	for key, list := range values {
		if isSecret(key) {
			hidden := make([]string, len(list))
			for i := range hidden {
				hidden[i] = masked
			}
			out[key] = hidden
			continue
		}
		out[key] = append([]string(nil), list...)
	}

	return out
}

// maskMap masks secret keys at any depth of m, in place, and returns m.
func maskMap(m map[string]any) map[string]any {
	for key, value := range m {
		if isSecret(key) {
			m[key] = masked
			continue
		}
		m[key] = maskAny(value)
	}

	return m
}

// maskAny masks the secret keys of the maps inside v.
func maskAny(v any) any {
	switch value := v.(type) {
	case map[string]any:
		return maskMap(value)
	case []any:
		for i := range value {
			value[i] = maskAny(value[i])
		}
		return value
	}

	return v
}
