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

// Run consumes bounded batches. Parsing runs concurrently, then results are applied
// in poll order before committing the batch (including rejected records).
func Run(ctx context.Context, reader Reader, store *Store, logger *slog.Logger) {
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
		if len(records) > 0 && processBatch(ctx, records, store, warn) {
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

func processBatch(ctx context.Context, records []*kgo.Record, store *Store, warn func(string)) bool {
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
	for _, result := range results {
		if result.points == nil {
			warn("Discarding malformed or unsupported telemetry record")
		}
		store.apply(now, result.digest, result.points)
	}
	return true
}
