package telemetry

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	collection "go.opentelemetry.io/proto/slim/otlp/collector/metrics/v1"
	common "go.opentelemetry.io/proto/slim/otlp/common/v1"
	wire "go.opentelemetry.io/proto/slim/otlp/metrics/v1"
	resource "go.opentelemetry.io/proto/slim/otlp/resource/v1"
	"google.golang.org/protobuf/proto"
)

func TestHTTPMetricsRoundTrip(t *testing.T) {
	received := make(chan []byte, 8)
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/metrics" {
			t.Error("unexpected OTLP route")
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- data
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	defer collector.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	provider, err := StartMetrics(ctx, collector.URL+"/v1/metrics", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := provider.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	handler, err := Instrument(provider.Meter("test"), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct{ path, method, source string }{
		{"/api/health", "GET", ""},
		{"/missing", "GET", Generated},
		{"/api/health", "GET", Generated},
		{"/api/health", "GET", "probe"},
		{"/api/health", "HEAD", ""},
		{"/api/telemetry/summary", "GET", ""},
	} {
		r := httptest.NewRequest(request.method, request.path, nil)
		r.Header.Set(GeneratedHeader, request.source)
		handler.ServeHTTP(httptest.NewRecorder(), r)
	}
	if err := provider.ForceFlush(ctx); err != nil {
		t.Fatal(err)
	}
	var data []byte
	select {
	case data = <-received:
	case <-ctx.Done():
		t.Fatal("no OTLP export received")
	}
	points, err := decode(data)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	store := NewStore(true, now)
	store.setConnected(true)
	store.apply(now, sha256.Sum256(data), points)
	h, s := store.Snapshot(now, 60)
	if h.Status != "healthy" || s.Local.Requests != 1 || s.Generated.Requests != 2 || s.Generated.Errors != 1 ||
		s.Generated.ErrorRatePercent == nil || *s.Generated.ErrorRatePercent != 50 ||
		s.Generated.MeanLatencyMs == nil || *s.Generated.MeanLatencyMs < 0 || s.Runtime == nil ||
		s.Runtime.HeapBytes == 0 || s.Runtime.Goroutines == 0 {
		t.Fatalf("unexpected aggregation: %+v %+v", h, s)
	}
}

func TestBatchRejectsMalformedAndDeduplicates(t *testing.T) {
	now := time.Now()
	store := NewStore(true, now)
	store.setConnected(true)
	var records []*kgo.Record
	for i := range batchSize - 2 {
		records = append(records, &kgo.Record{Value: counterRecord(t, Version, now.Add(-time.Duration(i+1)*time.Millisecond), 2)})
	}
	records = append(records, records[0], &kgo.Record{Value: []byte{0xff, 0xff}})
	if !processBatch(context.Background(), records, store, nil, func(string) {}) {
		t.Fatal("batch was canceled")
	}
	h, s := store.Snapshot(now, 60)
	if h.ProcessedRecords != 30 || h.DuplicateRecords != 1 || h.RejectedRecords != 1 || s.Generated.Requests != 60 {
		t.Fatalf("unexpected batch result: %+v %+v", h, s)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if processBatch(ctx, records, store, nil, func(string) {}) {
		t.Fatal("canceled batch succeeded")
	}
	for _, data := range [][]byte{
		counterRecord(t, "2", now, 1),
		counterRecord(t, Version, now, -1),
		make([]byte, MaxRecordBytes+1),
	} {
		if _, err := decode(data); err == nil {
			t.Fatal("invalid record accepted")
		}
	}
}

func TestRollingWindowAndRecovery(t *testing.T) {
	now := time.Now()
	store := NewStore(true, now)
	if status, _ := store.Snapshot(now, 60); status.Status != "starting" {
		t.Fatal(status)
	}
	store.setConnected(true)
	for i := range recentRecords + 1 {
		digest := sha256.Sum256([]byte(fmt.Sprint(i)))
		store.apply(now, digest, []point{{metric: RequestCount, source: Local, at: now, count: 1}})
	}
	if len(store.seen) != recentRecords {
		t.Fatal("deduplication cache grew past limit")
	}
	_, s := store.Snapshot(now.Add(time.Second), 1)
	if s.Local.Requests != 0 || s.Local.MeanLatencyMs != nil || s.Local.ErrorRatePercent != nil {
		t.Fatal(s)
	}

	store.setConnected(false)
	if status, _ := store.Snapshot(now, 60); status.Status != "disconnected" {
		t.Fatal(status)
	}
	store.setConnected(true)
	later := now.Add(time.Minute)
	if status, s := store.Snapshot(later, 60); status.Status != "disconnected" || s.Local.Requests != 0 {
		t.Fatal(status, s)
	}
	store.apply(later, sha256.Sum256([]byte("recovered")), []point{{metric: RequestCount, source: Local, at: later, count: 2}})
	if status, s := store.Snapshot(later, 60); status.Status != "healthy" || s.Local.Requests != 2 {
		t.Fatal(status, s)
	}
}

func counterRecord(t *testing.T, version string, now time.Time, value int64) []byte {
	t.Helper()
	attr := func(key, value string) *common.KeyValue {
		return &common.KeyValue{Key: key, Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: value}}}
	}
	counter := &wire.Metric{Name: RequestCount, Data: &wire.Metric_Sum{Sum: &wire.Sum{
		IsMonotonic:            true,
		AggregationTemporality: wire.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA,
		DataPoints: []*wire.NumberDataPoint{{
			Attributes:   []*common.KeyValue{attr(SourceKey, Generated)},
			TimeUnixNano: uint64(now.UnixNano()),
			Value:        &wire.NumberDataPoint_AsInt{AsInt: value},
		}},
	}}}
	payload, err := proto.Marshal(&collection.ExportMetricsServiceRequest{ResourceMetrics: []*wire.ResourceMetrics{{
		Resource:     &resource.Resource{Attributes: []*common.KeyValue{attr("service.name", Service), attr(VersionKey, version)}},
		ScopeMetrics: []*wire.ScopeMetrics{{Metrics: []*wire.Metric{counter}}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}
