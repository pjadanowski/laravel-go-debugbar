package debugbar

import (
	"net/http"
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
		out[canonical] = append([]string(nil), values...)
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
