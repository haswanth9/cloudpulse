package history

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgreSQLHistory(t *testing.T) {
	dsn := os.Getenv("CLOUDPULSE_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set CLOUDPULSE_TEST_POSTGRES_URL for PostgreSQL integration")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("could not create integration pool")
	}
	defer admin.Close()

	schema := fmt.Sprintf("cloudpulse_check_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	address, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid integration database URL")
	}
	parameters := address.Query()
	parameters.Set("search_path", schema)
	address.RawQuery = parameters.Encode()

	db, err := Open(ctx, address.String(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var migrations int
	if err := db.pool.QueryRow(ctx, "SELECT count(*) FROM cloudpulse_schema_migrations").Scan(&migrations); err != nil || migrations != 1 {
		t.Fatalf("unexpected migration state: %d (%v)", migrations, err)
	}

	at := time.Now().UTC().Truncate(time.Minute).Add(-10 * time.Minute)
	record := func(key string, samples ...telemetry.Measurement) telemetry.PersistRecord {
		return telemetry.PersistRecord{Digest: sha256.Sum256([]byte(key)), Measurements: samples}
	}
	point := func(metric, source string, count uint64, sum float64) telemetry.Measurement {
		return telemetry.Measurement{At: at, Source: source, Metric: metric, Count: count, Sum: sum}
	}
	first := record("first", point(telemetry.RequestCount, "generated", 2, 0),
		point(telemetry.ErrorCount, "generated", 1, 0), point(telemetry.Duration, "generated", 1, 10),
		point(telemetry.Heap, "runtime", 1024, 0))
	second := record("second", point(telemetry.RequestCount, "generated", 8, 0),
		point(telemetry.ErrorCount, "generated", 1, 0), point(telemetry.Duration, "generated", 3, 90),
		point(telemetry.Heap, "runtime", 3072, 0), point(telemetry.RequestCount, "local", 4, 0))
	if err := db.Persist(ctx, []telemetry.PersistRecord{first, first, second}); err != nil {
		t.Fatal(err)
	}
	if err := db.Persist(ctx, []telemetry.PersistRecord{second}); err != nil {
		t.Fatal(err)
	}

	fresh, err := Open(ctx, address.String(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if err := fresh.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	query := Query{Service: telemetry.Service, From: at, To: at.Add(time.Minute), IntervalSeconds: 60}
	result, err := fresh.QueryHistory(ctx, query)
	if err != nil || len(result.Buckets) != 1 {
		t.Fatalf("history: %+v (%v)", result, err)
	}
	bucket := result.Buckets[0]
	if bucket.Local.Requests != 4 || bucket.Generated.Requests != 10 ||
		*bucket.Generated.MeanLatencyMs != 25 || *bucket.Generated.ErrorRatePercent != 20 ||
		*bucket.Runtime.HeapBytes != 2048 || bucket.Runtime.Goroutines != nil {
		t.Fatalf("weighted aggregates or source isolation failed: %+v", bucket)
	}
	if err := fresh.prune(ctx, at.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	result, err = db.QueryHistory(ctx, query)
	if err != nil || len(result.Buckets) != 0 {
		t.Fatalf("retention cleanup failed: %+v (%v)", result, err)
	}
}
