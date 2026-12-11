package telemetry

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

const batchSize = 32

func NewConsumer(brokers []string) (*kgo.Client, error) {
	return kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumeTopics(Topic),
		kgo.ConsumerGroup("cloudpulse-preview-v1"),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.FetchMaxWait(500*time.Millisecond),
		kgo.FetchMaxBytes(1<<20),
		kgo.FetchMaxPartitionBytes(MaxRecordBytes),
		kgo.MaxConcurrentFetches(1),
	)
}

type Reader interface {
	Ping(context.Context) error
	PollRecords(context.Context, int) kgo.Fetches
	CommitRecords(context.Context, ...*kgo.Record) error
	AllowRebalance()
}

type Measurement struct {
	At             time.Time
	Source, Metric string
	Count          uint64
	Sum            float64
}

type PersistRecord struct {
	Digest       [32]byte
	Measurements []Measurement
}

type Persister interface {
	Persist(context.Context, []PersistRecord) error
}

// Run holds one bounded batch until persistence succeeds or the consumer stops.
func Run(ctx context.Context, reader Reader, store *Store, persister Persister, logger *slog.Logger) {
	var probeAt, warnAt time.Time
	warn := func(message string) {
		if time.Since(warnAt) >= 5*time.Second {
			logger.Warn(message)
			warnAt = time.Now()
		}
	}
	for ctx.Err() == nil {
		if !time.Now().Before(probeAt) {
			probe, cancel := context.WithTimeout(ctx, time.Second)
			err := reader.Ping(probe)
			cancel()
			store.setConnected(err == nil)
			probeAt = time.Now().Add(3 * time.Second)
			if err != nil {
				warn("Kafka broker is unavailable; retrying")
			}
		}
		poll, cancel := context.WithTimeout(ctx, time.Second)
		fetches := reader.PollRecords(poll, batchSize)
		cancel()
		for _, failure := range fetches.Errors() {
			if !errors.Is(failure.Err, context.DeadlineExceeded) && !errors.Is(failure.Err, context.Canceled) {
				warn("Kafka fetch failed; retrying")
			}
		}
		records := fetches.Records()
		if len(records) > 0 && processBatch(ctx, records, store, persister, warn) {
			commit, cancel := context.WithTimeout(ctx, 3*time.Second)
			err := reader.CommitRecords(commit, records...)
			cancel()
			if err != nil && ctx.Err() == nil {
				warn("Kafka offset commit failed; a later poll may replay records")
			}
		}
		reader.AllowRebalance()
	}
	store.setConnected(false)
}

type decodedRecord struct {
	digest [32]byte
	points []point
}

func processBatch(ctx context.Context, records []*kgo.Record, store *Store, persister Persister, warn func(string)) bool {
	results := make([]decodedRecord, len(records))
	workers := min(4, len(records))
	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			for index := worker; index < len(records) && ctx.Err() == nil; index += workers {
				data := records[index].Value
				points, err := decode(data)
				if err == nil {
					results[index] = decodedRecord{digest: sha256.Sum256(data), points: points}
				}
			}
		})
	}
	group.Wait()
	if ctx.Err() != nil {
		return false
	}
	now := time.Now()
	var batch []PersistRecord
	for _, result := range results {
		if result.points == nil {
			warn("Discarding malformed or unsupported telemetry record")
		} else if persister != nil {
			measurements := make([]Measurement, 0, len(result.points))
			for _, p := range result.points {
				source := p.source
				if p.metric == Goroutines || p.metric == Heap {
					source = "runtime"
				}
				measurements = append(measurements, Measurement{At: p.at, Source: source, Metric: p.metric, Count: p.count, Sum: p.sum})
			}
			batch = append(batch, PersistRecord{Digest: result.digest, Measurements: measurements})
		}
		store.apply(now, result.digest, result.points)
	}
	for delay := 200 * time.Millisecond; len(batch) > 0 && ctx.Err() == nil; delay = min(delay*2, 3*time.Second) {
		write, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := persister.Persist(write, batch)
		cancel()
		if err == nil {
			return true
		}
		if ctx.Err() == nil {
			warn("Telemetry persistence failed; Kafka offsets are unchanged")
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	return ctx.Err() == nil
}
