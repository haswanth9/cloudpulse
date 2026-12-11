package telemetry

import (
	"errors"
	"math"
	"time"

	collection "go.opentelemetry.io/proto/slim/otlp/collector/metrics/v1"
	common "go.opentelemetry.io/proto/slim/otlp/common/v1"
	wire "go.opentelemetry.io/proto/slim/otlp/metrics/v1"
	"google.golang.org/protobuf/proto"
)

const MaxRecordBytes = 256 * 1024

var invalidRecord = errors.New("invalid CloudPulse v1 metrics record")

type point struct {
	metric string
	source string
	at     time.Time
	count  uint64
	sum    float64
}

func attributeValue(attributes []*common.KeyValue, key string) string {
	for _, attribute := range attributes {
		if attribute.GetKey() == key {
			return attribute.GetValue().GetStringValue()
		}
	}
	return ""
}

func decode(data []byte) ([]point, error) {
	if len(data) == 0 || len(data) > MaxRecordBytes {
		return nil, invalidRecord
	}
	var request collection.ExportMetricsServiceRequest
	if err := (proto.UnmarshalOptions{RecursionLimit: 32}).Unmarshal(data, &request); err != nil {
		return nil, invalidRecord
	}
	points := make([]point, 0, 12)
	for _, resource := range request.GetResourceMetrics() {
		attributes := resource.GetResource().GetAttributes()
		if attributeValue(attributes, "service.name") != Service || attributeValue(attributes, VersionKey) != Version {
			continue
		}
		for _, scope := range resource.GetScopeMetrics() {
			for _, metric := range scope.GetMetrics() {
				next, err := decodeMetric(metric, points)
				if err != nil {
					return nil, err
				}
				points = next
			}
		}
	}
	if len(points) == 0 || len(points) > 128 {
		return nil, invalidRecord
	}
	return points, nil
}

func decodeMetric(metric *wire.Metric, points []point) ([]point, error) {
	name := metric.GetName()
	switch name {
	case RequestCount, ErrorCount:
		counter := metric.GetSum()
		if counter.GetAggregationTemporality() != wire.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA || !counter.GetIsMonotonic() {
			return nil, invalidRecord
		}
		for _, dp := range counter.GetDataPoints() {
			p, err := numberPoint(name, dp, true)
			if err != nil {
				return nil, err
			}
			points = append(points, p)
		}
	case Duration:
		histogram := metric.GetHistogram()
		if histogram.GetAggregationTemporality() != wire.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA {
			return nil, invalidRecord
		}
		for _, dp := range histogram.GetDataPoints() {
			source := attributeValue(dp.GetAttributes(), SourceKey)
			count, sum := dp.GetCount(), dp.GetSum()
			if !validSource(source) || !validTime(dp.GetTimeUnixNano()) || count == 0 || count > 1e9 || dp.Sum == nil ||
				sum < 0 || sum > float64(count)*120000 || math.IsNaN(sum) {
				return nil, invalidRecord
			}
			points = append(points, point{metric: name, source: source, at: time.Unix(0, int64(dp.GetTimeUnixNano())), count: count, sum: sum})
		}
	case Heap, Goroutines:
		if metric.GetGauge() == nil {
			return nil, invalidRecord
		}
		for _, dp := range metric.GetGauge().GetDataPoints() {
			p, err := numberPoint(name, dp, false)
			if err != nil {
				return nil, err
			}
			points = append(points, p)
		}
	}
	return points, nil
}

func numberPoint(name string, dp *wire.NumberDataPoint, counter bool) (point, error) {
	number, ok := dp.GetValue().(*wire.NumberDataPoint_AsInt)
	source := attributeValue(dp.GetAttributes(), SourceKey)
	if !ok || number.AsInt < 0 || !validTime(dp.GetTimeUnixNano()) ||
		(counter && (!validSource(source) || number.AsInt > 1e9)) {
		return point{}, invalidRecord
	}
	return point{metric: name, source: source, at: time.Unix(0, int64(dp.GetTimeUnixNano())), count: uint64(number.AsInt)}, nil
}

func validSource(source string) bool { return source == Local || source == Generated }
func validTime(nanos uint64) bool    { return nanos > 0 && nanos <= math.MaxInt64 }
