package telemetry

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
)

func StartMetrics(ctx context.Context, endpoint string, logger *slog.Logger) (*sdkmetric.MeterProvider, error) {
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {
		logger.Warn("OpenTelemetry metric export or collection failed")
	}))
	exporter, err := otlpmetrichttp.New(ctx,
		otlpmetrichttp.WithEndpointURL(endpoint),
		otlpmetrichttp.WithHTTPClient(&http.Client{
			Timeout:       3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}),
		otlpmetrichttp.WithTimeout(3*time.Second),
		otlpmetrichttp.WithTemporalitySelector(func(kind sdkmetric.InstrumentKind) metricdata.Temporality {
			if kind == sdkmetric.InstrumentKindCounter || kind == sdkmetric.InstrumentKindHistogram {
				return metricdata.DeltaTemporality
			}
			return metricdata.CumulativeTemporality
		}),
		otlpmetrichttp.WithAggregationSelector(sdkmetric.DefaultAggregationSelector),
	)
	if err != nil {
		return nil, err
	}
	return sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(resource.NewSchemaless(
			attribute.String("service.name", Service),
			attribute.String(VersionKey, Version),
		)),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exporter,
			sdkmetric.WithInterval(3*time.Second), sdkmetric.WithTimeout(4*time.Second))),
	), nil
}

func ValidEndpoint(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") &&
		parsed.Hostname() != "" && parsed.User == nil && parsed.RawQuery == "" &&
		!parsed.ForceQuery && parsed.Fragment == "" && parsed.Path == "/v1/metrics"
}

func Instrument(meter metric.Meter, next http.Handler) (http.Handler, error) {
	requests, err := meter.Int64Counter(RequestCount, metric.WithUnit("{request}"))
	if err != nil {
		return nil, err
	}
	errors, err := meter.Int64Counter(ErrorCount, metric.WithUnit("{request}"))
	if err != nil {
		return nil, err
	}
	duration, err := meter.Float64Histogram(Duration, metric.WithUnit("ms"))
	if err != nil {
		return nil, err
	}
	goroutines, err := meter.Int64ObservableGauge(Goroutines, metric.WithUnit("{goroutine}"))
	if err != nil {
		return nil, err
	}
	heap, err := meter.Int64ObservableGauge(Heap, metric.WithUnit("By"))
	if err != nil {
		return nil, err
	}
	_, err = meter.RegisterCallback(func(_ context.Context, observer metric.Observer) error {
		samples := []metrics.Sample{{Name: "/sched/goroutines:goroutines"}, {Name: "/memory/classes/heap/objects:bytes"}}
		metrics.Read(samples)
		observer.ObserveInt64(goroutines, int64(samples[0].Value.Uint64()))
		observer.ObserveInt64(heap, int64(samples[1].Value.Uint64()))
		return nil
	}, goroutines, heap)
	if err != nil {
		return nil, err
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Polling the preview and checking container health must not create workload metrics.
		if strings.HasPrefix(r.URL.Path, "/api/telemetry/") || r.Method == http.MethodHead ||
			(r.URL.Path == "/api/health" && r.Header.Get(GeneratedHeader) == "probe") {
			next.ServeHTTP(w, r)
			return
		}
		source := Local
		if r.Header.Get(GeneratedHeader) == Generated {
			source = Generated
		}
		start := time.Now()
		response := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(response, r)
		attributes := metric.WithAttributes(attribute.String(SourceKey, source))
		requests.Add(r.Context(), 1, attributes)
		duration.Record(r.Context(), float64(time.Since(start))/float64(time.Millisecond), attributes)
		if response.status >= 400 {
			errors.Add(r.Context(), 1, attributes)
		}
	}), nil
}

type statusWriter struct {
	http.ResponseWriter
	status int
	final  bool
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) WriteHeader(status int) {
	if !w.final && (status >= 200 || status == http.StatusSwitchingProtocols) {
		w.status, w.final = status, true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if !w.final {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func ValidWindow(value string) (int, bool) {
	seconds, err := strconv.Atoi(value)
	return seconds, err == nil && seconds >= 1 && seconds <= 60
}
