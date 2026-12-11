package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"

	"github.com/haswanth9/cloudpulse/backend/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	target := flag.String("url", "http://127.0.0.1:8080", "loopback or Compose API URL")
	duration := flag.Duration("duration", 20*time.Second, "traffic duration")
	concurrency := flag.Int("workers", 4, "concurrent request workers")
	flag.Parse()

	base, err := url.Parse(*target)
	if err != nil || !localTarget(base) || *duration < time.Second || *duration > 10*time.Minute || *concurrency < 1 || *concurrency > 32 {
		return fmt.Errorf("use a local API URL, a duration of 1s to 10m, and 1 to 32 workers")
	}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(signals, *duration)
	defer cancel()
	client := &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	start := time.Now()
	var success, missing, failures, elapsed atomic.Int64
	var workers sync.WaitGroup
	for range *concurrency {
		workers.Go(func() {
			for ctx.Err() == nil {
				path := "/api/health"
				// Mix successful requests with a small proportion of real 404s.
				if rand.IntN(20) == 0 {
					path = "/api/workload-missing"
				}
				request, _ := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath(path).String(), nil)
				request.Header.Set(telemetry.GeneratedHeader, telemetry.Generated)
				sent := time.Now()
				response, err := client.Do(request)
				if err != nil {
					if ctx.Err() == nil {
						failures.Add(1)
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
					_ = response.Body.Close()
					switch {
					case response.StatusCode == http.StatusOK && path == "/api/health":
						success.Add(1)
						elapsed.Add(time.Since(sent).Nanoseconds())
					case response.StatusCode == http.StatusNotFound && path != "/api/health":
						missing.Add(1)
						elapsed.Add(time.Since(sent).Nanoseconds())
					default:
						failures.Add(1)
					}
				}
				if !wait(ctx, pacing(time.Since(start))) {
					return
				}
			}
		})
	}
	workers.Wait()
	ok, notFound := success.Load(), missing.Load()
	mean := float64(elapsed.Load()) / float64(max(1, ok+notFound)) / float64(time.Millisecond)
	fmt.Printf("Generated traffic: %d successful, %d expected HTTP 404, %d unexpected, %.2f ms mean response latency, %.1f s elapsed\n",
		ok, notFound, failures.Load(), mean, time.Since(start).Seconds())
	if ok == 0 || failures.Load() > 0 {
		return fmt.Errorf("local workload failed")
	}
	return nil
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func pacing(elapsed time.Duration) time.Duration {
	if elapsed.Truncate(3*time.Second)%(9*time.Second) == 3*time.Second {
		return time.Duration(30+rand.IntN(90)) * time.Millisecond
	}
	return time.Duration(80+rand.IntN(190)) * time.Millisecond
}

func localTarget(base *url.URL) bool {
	host := base.Hostname()
	ip := net.ParseIP(host)
	return (base.Scheme == "http" || base.Scheme == "https") &&
		(host == "localhost" || host == "api" || ip.IsLoopback()) &&
		base.User == nil && base.RawQuery == "" && !base.ForceQuery &&
		base.Fragment == "" && (base.Path == "" || base.Path == "/")
}
