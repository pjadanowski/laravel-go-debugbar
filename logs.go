package debugbar

import (
	"context"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"strings"
)

// logHandler records each log line logged with a recorded request's context
// on that request, and passes every line on unchanged.
type logHandler struct {
	next   slog.Handler
	attrs  []slog.Attr
	groups []string
}

func (h *logHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if h.next.Enabled(ctx, level) {
		return true
	}
	// The bar shows info lines of a recorded request even when the log
	// channels are quieter.
	return level >= slog.LevelInfo && collectorFrom(ctx) != nil
}

func (h *logHandler) Handle(ctx context.Context, record slog.Record) error {
	if c := collectorFrom(ctx); c != nil && !fromDatabase(record.PC) {
		c.addLog(h.entry(c, record))
		c.observe(ctx)
	}
	if h.next.Enabled(ctx, record.Level) {
		return h.next.Handle(ctx, record)
	}

	return nil
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	prefixed := make([]slog.Attr, len(attrs))
	for i, attr := range attrs {
		prefixed[i] = h.grouped(attr)
	}

	return &logHandler{next: h.next.WithAttrs(attrs), attrs: slices.Concat(h.attrs, prefixed), groups: h.groups}
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	return &logHandler{next: h.next.WithGroup(name), attrs: h.attrs, groups: append(slices.Clip(h.groups), name)}
}

// grouped returns attr inside the handler's groups.
func (h *logHandler) grouped(attr slog.Attr) slog.Attr {
	if len(h.groups) == 0 {
		return attr
	}

	return slog.Attr{Key: strings.Join(h.groups, "."), Value: slog.GroupValue(attr)}
}

func (h *logHandler) entry(c *collector, record slog.Record) Log {
	attrs := map[string]any{}
	for _, attr := range h.attrs {
		addAttr(attrs, "", attr)
	}
	prefix := ""
	if len(h.groups) > 0 {
		prefix = strings.Join(h.groups, ".") + "."
	}
	record.Attrs(func(attr slog.Attr) bool {
		addAttr(attrs, prefix, attr)
		return true
	})

	return Log{
		Time:    formatTime(record.Time),
		Level:   levelName(record.Level),
		Message: record.Message,
		Attrs:   attrs,
		Source:  sourceOfPC(record.PC, c.settings.basePath),
	}
}

// addAttr adds attr to attrs under prefix, flattening groups and masking
// secrets.
func addAttr(attrs map[string]any, prefix string, attr slog.Attr) {
	value := attr.Value.Resolve()
	key := prefix + attr.Key
	if value.Kind() == slog.KindGroup {
		if attr.Key != "" {
			prefix = key + "."
		}
		for _, inner := range value.Group() {
			addAttr(attrs, prefix, inner)
		}
		return
	}
	if attr.Key == "" {
		return
	}
	if isSecret(key) {
		attrs[key] = masked
		return
	}
	switch value.Kind() {
	case slog.KindString:
		attrs[key] = value.String()
	case slog.KindInt64:
		attrs[key] = value.Int64()
	case slog.KindUint64:
		attrs[key] = value.Uint64()
	case slog.KindFloat64:
		// JSON has no NaN or infinity: one would make the record unreadable.
		if f := value.Float64(); math.IsNaN(f) || math.IsInf(f, 0) {
			attrs[key] = value.String()
		} else {
			attrs[key] = f
		}
	case slog.KindBool:
		attrs[key] = value.Bool()
	case slog.KindTime:
		attrs[key] = formatTime(value.Time())
	default:
		if err, ok := value.Any().(error); ok {
			attrs[key] = err.Error()
			return
		}
		attrs[key] = value.String()
	}
}

// levelName returns the nearest of DEBUG, INFO, WARN and ERROR.
func levelName(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "ERROR"
	case level >= slog.LevelWarn:
		return "WARN"
	case level >= slog.LevelInfo:
		return "INFO"
	}

	return "DEBUG"
}

// fromDatabase reports whether pc is in Laravel's database package, whose
// debug line for each query the Queries panel already shows.
func fromDatabase(pc uintptr) bool {
	if pc == 0 {
		return false
	}
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()

	return packageOf(frame.Function) == "go.laravel.com/db"
}
