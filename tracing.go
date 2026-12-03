package debugbar

import (
	"cmp"
	"context"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/embedded"
	"go.opentelemetry.io/otel/trace/noop"

	"go.laravel.com/config"
)

// processor hands each span that a request's code starts to that request's
// collector. Spans started outside a recorded request are ignored.
type processor struct {
	spans sync.Map // trace.SpanID -> *collector
}

func newProcessor() *processor {
	return &processor{}
}

func (p *processor) OnStart(parent context.Context, s sdktrace.ReadWriteSpan) {
	c := collectorFrom(parent)
	if c == nil {
		return
	}
	c.observe(parent)
	p.spans.Store(s.SpanContext().SpanID(), c)
}

func (p *processor) OnEnd(s sdktrace.ReadOnlySpan) {
	if c, ok := p.spans.LoadAndDelete(s.SpanContext().SpanID()); ok {
		c.(*collector).addSpan(s)
	}
}

func (p *processor) Shutdown(context.Context) error   { return nil }
func (p *processor) ForceFlush(context.Context) error { return nil }

// switchProvider is the tracer provider Install gives an application that
// has none. Register decides what it is, before Laravel asks it for a
// tracer:
//
//   - bar on, no OTLP endpoint: an SDK provider that records spans for the
//     bar and exports nothing;
//   - bar on, OTLP endpoint set: the same, plus the OTLP exporter Laravel
//     would have built, which exports only the spans its sampler keeps;
//   - bar off, OTLP endpoint set: the OTLP provider Laravel would have
//     built;
//   - bar off, no endpoint: no provider, so tracers do nothing.
type switchProvider struct {
	embedded.TracerProvider

	mu   sync.RWMutex
	real trace.TracerProvider
}

// Tracer returns the chosen provider's tracer, or one that records nothing.
func (p *switchProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	p.mu.RLock()
	real := p.real
	p.mu.RUnlock()
	if real == nil {
		return noop.NewTracerProvider().Tracer(name, opts...)
	}

	return real.Tracer(name, opts...)
}

// Shutdown exports the spans still waiting, when there is an exporter.
func (p *switchProvider) Shutdown(ctx context.Context) error {
	p.mu.RLock()
	real := p.real
	p.mu.RUnlock()
	if shutdown, ok := real.(interface{ Shutdown(context.Context) error }); ok {
		return shutdown.Shutdown(ctx)
	}

	return nil
}

// configure chooses the provider as the type's comment describes.
func (p *switchProvider) configure(cfg *config.Config, enabled bool, proc sdktrace.SpanProcessor) error {
	var opts []sdktrace.TracerProviderOption
	var sampler sdktrace.Sampler
	if cfg.Tracing.Endpoint != "" {
		exporter, err := otlptracehttp.New(context.Background(),
			otlptracehttp.WithEndpointURL(cfg.Tracing.Endpoint),
			otlptracehttp.WithHeaders(cfg.Tracing.Headers),
		)
		if err != nil {
			return err
		}
		opts = append(opts, sdktrace.WithBatcher(exporter), sdktrace.WithResource(serviceResource(cfg)))
		sampler = laravelSampler(cfg.Tracing)
	}
	if enabled {
		opts = append(opts, sdktrace.WithSpanProcessor(proc))
		if sampler == nil {
			sampler = sdktrace.AlwaysSample()
		} else {
			sampler = recordAll{sampler}
		}
	}
	if len(opts) == 0 {
		return nil
	}
	opts = append(opts, sdktrace.WithSampler(sampler))

	p.mu.Lock()
	p.real = sdktrace.NewTracerProvider(opts...)
	p.mu.Unlock()

	return nil
}

// recordAll records the spans its sampler drops without sampling them, so
// the bar sees every span while exporters see only the sampled ones.
type recordAll struct {
	sdktrace.Sampler
}

func (s recordAll) ShouldSample(params sdktrace.SamplingParameters) sdktrace.SamplingResult {
	result := s.Sampler.ShouldSample(params)
	if result.Decision == sdktrace.Drop {
		result.Decision = sdktrace.RecordOnly
	}

	return result
}

// laravelSampler is the sampler Laravel builds from OTEL_TRACES_SAMPLER.
func laravelSampler(cfg config.Tracing) sdktrace.Sampler {
	ratio := sdktrace.TraceIDRatioBased(cfg.SamplerRatio)
	switch cfg.Sampler {
	case "always_on":
		return sdktrace.AlwaysSample()
	case "always_off":
		return sdktrace.NeverSample()
	case "traceidratio":
		return ratio
	case "parentbased_always_off":
		return sdktrace.ParentBased(sdktrace.NeverSample())
	case "parentbased_traceidratio":
		return sdktrace.ParentBased(ratio)
	}

	return sdktrace.ParentBased(sdktrace.AlwaysSample())
}

// serviceResource is the resource Laravel describes its service with.
func serviceResource(cfg *config.Config) *resource.Resource {
	var attrs []attribute.KeyValue
	for key, value := range cfg.Tracing.ResourceAttributes {
		attrs = append(attrs, attribute.String(key, value))
	}
	name := cmp.Or(cfg.Tracing.ServiceName, cfg.Tracing.ResourceAttributes["service.name"], cfg.App.Name)
	custom := resource.NewSchemaless(append(attrs, attribute.String("service.name", name))...)
	merged, err := resource.Merge(resource.Default(), custom)
	if err != nil {
		return custom
	}

	return merged
}
