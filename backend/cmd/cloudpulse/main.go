package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/api"
	"github.com/haswanth9/cloudpulse/backend/internal/history"
	"github.com/haswanth9/cloudpulse/backend/internal/ops"
	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("HTTP server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	address := os.Getenv("CLOUDPULSE_HTTP_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	endpoint := os.Getenv("CLOUDPULSE_OTLP_METRICS_URL")
	brokers := strings.TrimSpace(os.Getenv("CLOUDPULSE_KAFKA_BROKERS"))
	enabled := endpoint != "" || brokers != ""
	store := telemetry.NewStore(enabled, time.Now())
	cache := history.NewCache(os.Getenv("CLOUDPULSE_REDIS_ADDR"))
	defer cache.Close()
	var db *history.Database
	var persister telemetry.Persister
	if dsn := os.Getenv("CLOUDPULSE_DATABASE_URL"); dsn != "" {
		hours := 168
		if setting := os.Getenv("CLOUDPULSE_RETENTION_HOURS"); setting != "" {
			value, err := strconv.Atoi(setting)
			if err != nil || value < 1 || value > 720 {
				return errors.New("retention hours must be an integer from 1 to 720")
			}
			hours = value
		}
		var err error
		db, err = history.Open(ctx, dsn, time.Duration(hours)*time.Hour)
		if err != nil {
			return err
		}
		maintenance, cancelMaintenance := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			db.Maintain(maintenance, logger)
		}()
		defer func() { cancelMaintenance(); <-done; db.Close() }()
		persister = db
	}
	collector := os.Getenv("CLOUDPULSE_COLLECTOR_HEALTH_URL")
	if !ops.ValidCollector(collector) {
		return errors.New("collector health URL must point to the local Collector")
	}
	retention := 168
	if setting := os.Getenv("CLOUDPULSE_OPERATIONS_RETENTION_HOURS"); setting != "" {
		value, err := strconv.Atoi(setting)
		if err != nil || value < 1 || value > 720 {
			return errors.New("operations retention must be from 1 to 720 hours")
		}
		retention = value
	}
	var operations *ops.Store
	if db != nil {
		operations = ops.NewStore(db.Pool())
	}
	monitor := ops.NewMonitor(store, db, cache, collector)
	monitorCtx, cancelMonitor := context.WithCancel(ctx)
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		monitor.Run(monitorCtx, operations, time.Duration(retention)*time.Hour, logger)
	}()
	defer func() { cancelMonitor(); <-monitorDone }()
	router := api.Handler(store, db, cache)
	api.RegisterOperations(router, monitor, operations, store)
	var handler http.Handler = api.LocalOnly(router)
	if enabled {
		if !telemetry.ValidEndpoint(endpoint) || brokers == "" {
			return errors.New("configure a valid OTLP /v1/metrics URL and Kafka brokers together")
		}
		provider, err := telemetry.StartMetrics(ctx, endpoint, logger)
		if err != nil {
			return err
		}
		defer func() {
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := provider.Shutdown(shutdown); err != nil {
				logger.Warn("OpenTelemetry shutdown did not complete")
			}
		}()
		handler, err = telemetry.Instrument(provider.Meter("cloudpulse"), handler)
		if err != nil {
			return err
		}
		client, err := telemetry.NewConsumer(strings.Split(brokers, ","))
		if err != nil {
			return err
		}
		consumerCtx, cancelConsumer := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			telemetry.Run(consumerCtx, client, store, persister, logger)
		}()
		defer func() {
			cancelConsumer()
			<-done
			leave, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := client.LeaveGroupContext(leave); err != nil {
				logger.Warn("Kafka group leave did not complete")
			}
			client.CloseAllowingRebalance()
		}()
		logger.Info("telemetry pipeline enabled", "topic", telemetry.Topic)
	}

	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	result := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "address", address)
		result <- server.ListenAndServe()
	}()

	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		err := <-result
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
