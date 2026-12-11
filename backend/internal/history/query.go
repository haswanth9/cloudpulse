package history

import (
	"context"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

type Query struct {
	Service         string    `json:"service"`
	From            time.Time `json:"from"`
	To              time.Time `json:"to"`
	IntervalSeconds int       `json:"intervalSeconds"`
}

type RuntimeMean struct {
	Goroutines *float64 `json:"meanGoroutines"`
	HeapBytes  *float64 `json:"meanHeapBytes"`
}

type Bucket struct {
	From      time.Time          `json:"from"`
	Local     *telemetry.Traffic `json:"local"`
	Generated *telemetry.Traffic `json:"generated"`
	Runtime   *RuntimeMean       `json:"runtime"`
}

type Result struct {
	Query
	Buckets []Bucket `json:"buckets"`
}

// QueryHistory aggregates deltas and histogram sums before calculating rates and means.
func (d *Database) QueryHistory(ctx context.Context, query Query) (Result, error) {
	if !d.ready.Load() {
		return Result{}, ErrUnavailable
	}
	rows, err := d.pool.Query(ctx, `
		SELECT date_bin(make_interval(secs => $4), m.sampled_at, $2::timestamptz) AS bucket,
			m.source,
			COALESCE(sum(quantity) FILTER (WHERE metric = 'cloudpulse.http.requests'), 0)::bigint,
			COALESCE(sum(quantity) FILTER (WHERE metric = 'cloudpulse.http.errors'), 0)::bigint,
			COALESCE(sum(quantity) FILTER (WHERE metric = 'cloudpulse.http.duration'), 0)::bigint,
			COALESCE(sum(value_sum) FILTER (WHERE metric = 'cloudpulse.http.duration'), 0)::float8,
			avg(quantity) FILTER (WHERE metric = 'cloudpulse.runtime.goroutines')::float8,
			avg(quantity) FILTER (WHERE metric = 'cloudpulse.runtime.heap')::float8
		FROM cloudpulse_measurements AS m
		JOIN cloudpulse_services AS s ON s.id = m.service_id
		WHERE s.name = $1 AND m.sampled_at >= $2 AND m.sampled_at < $3 AND m.sampled_at >= $5
		GROUP BY bucket, m.source ORDER BY bucket, m.source`,
		query.Service, query.From, query.To, float64(query.IntervalSeconds), time.Now().Add(-d.retention))
	if err != nil {
		return Result{}, err
	}
	defer rows.Close()
	result := Result{Query: query, Buckets: []Bucket{}}
	for rows.Next() {
		var at time.Time
		var source string
		var requests, errors, samples int64
		var duration float64
		var runtime RuntimeMean
		if err := rows.Scan(&at, &source, &requests, &errors, &samples, &duration, &runtime.Goroutines, &runtime.HeapBytes); err != nil {
			return Result{}, err
		}
		if len(result.Buckets) == 0 || !result.Buckets[len(result.Buckets)-1].From.Equal(at) {
			result.Buckets = append(result.Buckets, Bucket{From: at.UTC()})
		}
		bucket := &result.Buckets[len(result.Buckets)-1]
		switch source {
		case "local":
			bucket.Local = traffic(requests, errors, samples, duration)
		case "generated":
			bucket.Generated = traffic(requests, errors, samples, duration)
		case "runtime":
			bucket.Runtime = &runtime
		}
	}
	return result, rows.Err()
}

func traffic(requests, errors, samples int64, duration float64) *telemetry.Traffic {
	result := &telemetry.Traffic{Requests: uint64(requests), Errors: uint64(errors)}
	if requests > 0 {
		rate := 100 * float64(errors) / float64(requests)
		result.ErrorRatePercent = &rate
	}
	if samples > 0 {
		mean := duration / float64(samples)
		result.MeanLatencyMs = &mean
	}
	return result
}
