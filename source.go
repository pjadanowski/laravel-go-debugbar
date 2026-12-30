package debugbar

import (
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
)

// thisPackage is the import path of this package, whose frames a source
// skips.
const thisPackage = "github.com/pjadanowski/laravel-go-debugbar"

// mainModule is the running program's module path, such as app.
var mainModule = sync.OnceValue(func() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Path
	}

	return ""
})

// sourceOfCaller returns the file:line of the first frame on the calling
// goroutine's stack outside the standard library, Laravel, OpenTelemetry and
// this package, relative to basePath, or "".
func sourceOfCaller(basePath string) string {
	var pcs [48]uintptr
	n := runtime.Callers(3, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if frame.Function != "" && isAppFrame(frame.Function) {
			return relative(frame.File, basePath) + ":" + strconv.Itoa(frame.Line)
		}
		if !more {
			return ""
		}
	}
}

// sourceOfPC returns the file:line of pc, relative to basePath.
func sourceOfPC(pc uintptr, basePath string) string {
	if pc == 0 {
		return ""
	}
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	if frame.File == "" {
		return ""
	}

	return relative(frame.File, basePath) + ":" + strconv.Itoa(frame.Line)
}

// isAppFrame reports whether function belongs to the application rather
// than the standard library, Laravel, OpenTelemetry or this package.
func isAppFrame(function string) bool {
	pkg := packageOf(function)
	switch {
	case pkg == "" || pkg == "main" || strings.HasSuffix(pkg, "_test"):
		return true
	case pkg == thisPackage:
		return false
	case inModule(pkg, "go.laravel.com"), inModule(pkg, "go.opentelemetry.io"), inModule(pkg, "database/sql"):
		return false
	case mainModule() != "" && inModule(pkg, mainModule()):
		return true
	}
	first, _, _ := strings.Cut(pkg, "/")

	// The standard library's paths have no dot in their first element.
	return strings.Contains(first, ".")
}

func inModule(pkg, module string) bool {
	return pkg == module || strings.HasPrefix(pkg, module+"/")
}

// packageOf returns the import path of a function named as runtime names
// it, such as app/handlers/orders.(*Handler).Index.
func packageOf(function string) string {
	slash := strings.LastIndex(function, "/")
	dot := strings.Index(function[slash+1:], ".")
	if dot < 0 {
		return function
	}

	return function[:slash+1+dot]
}

// relative returns file relative to basePath when it lies inside it.
func relative(file, basePath string) string {
	if basePath == "" {
		return file
	}
	if rel, err := filepath.Rel(basePath, file); err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}

	return file
}

var (
	sqlStrings = regexp.MustCompile(`'(?:[^']|'')*'`)
	sqlNumbers = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
	// A named placeholder is not preceded by a colon: ::text is a Postgres
	// cast. The character before it is captured, to be kept.
	sqlPlaceholders = regexp.MustCompile(`\$\d+|\?|@p\d+|(^|[^:]):[A-Za-z_][A-Za-z0-9_]*`)
	sqlLists        = regexp.MustCompile(`\(\s*\?(?:\s*,\s*\?)*\s*\)`)
	sqlSpaces       = regexp.MustCompile(`\s+`)
)

// normalizeSQL returns the shape of sql: literals and placeholders become
// ?, lists of them one (?), and whitespace one space, lowercased.
func normalizeSQL(sql string) string {
	s := sqlStrings.ReplaceAllString(sql, "?")
	s = sqlPlaceholders.ReplaceAllString(s, "${1}?")
	s = sqlNumbers.ReplaceAllString(s, "?")
	s = sqlLists.ReplaceAllString(s, "(?)")
	s = sqlSpaces.ReplaceAllString(s, " ")

	return strings.ToLower(strings.TrimSpace(s))
}

// hasPlaceholders reports whether sql has bound parameters, outside quotes.
func hasPlaceholders(sql string) bool {
	return sqlPlaceholders.MatchString(sqlStrings.ReplaceAllString(sql, "''"))
}
