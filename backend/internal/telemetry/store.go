package telemetry

import (
	"sync"
	"time"
)

const (
	windowLimit   = 60
	freshness     = 18 * time.Second
	recentRecords = 512
)

type count struct {
	requests     uint64
	errors       uint64
	latencyCount uint64
	latencySum   float64
}

type bucket struct {
	second    int64
	local     count
	generated count
}

type Traffic struct {
	Requests         uint64   `json:"requests"`
	Errors           uint64   `json:"errors"`
	ErrorRatePercent *float64 `json:"errorRatePercent"`
	MeanLatencyMs    *float64 `json:"meanLatencyMs"`
}

type Runtime struct {
	Goroutines uint64 `json:"goroutines"`
	HeapBytes  uint64 `json:"heapBytes"`
}

type Summary struct {
	WindowSeconds int       `json:"windowSeconds"`
	AsOf          time.Time `json:"asOf"`
	Local         Traffic   `json:"local"`
	Generated     Traffic   `json:"generated"`
	Runtime       *Runtime  `json:"runtime"`
}

type Health struct {
	Status           string     `json:"status"`
	KafkaConnected   bool       `json:"kafkaConnected"`
	LastSampleAt     *time.Time `json:"lastSampleAt"`
	ProcessedRecords uint64     `json:"processedRecords"`
	RejectedRecords  uint64     `json:"rejectedRecords"`
	DuplicateRecords uint64     `json:"duplicateRecords"`
}

type Store struct {
	mu                              sync.RWMutex
	enabled                         bool
	started                         time.Time
	connected                       bool
	latest                          time.Time
	processed, rejected, duplicates uint64
	buckets                         [windowLimit]bucket
	runtime                         Runtime
	heapAt, goroutinesAt            time.Time
	seen                            map[[32]byte]struct{}
	history                         [recentRecords][32]byte
	next                            int
}

func NewStore(enabled bool, now time.Time) *Store {
	return &Store{enabled: enabled, started: now, seen: make(map[[32]byte]struct{}, recentRecords)}
}

func (s *Store) setConnected(connected bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.connected = connected
}

func (s *Store) apply(now time.Time, digest [32]byte, points []point) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(points) == 0 {
		s.rejected++
		return
	}
	if _, exists := s.seen[digest]; exists {
		s.duplicates++
		return
	}
	delete(s.seen, s.history[s.next])
	s.history[s.next] = digest
	s.next = (s.next + 1) % len(s.history)
	s.seen[digest] = struct{}{}
	s.processed++

	for _, p := range points {
		if p.at.After(now) || p.at.Unix() <= now.Unix()-windowLimit {
			continue
		}
		if p.at.After(s.latest) {
			s.latest = p.at
		}
		switch p.metric {
		case Goroutines:
			if !p.at.Before(s.goroutinesAt) {
				s.runtime.Goroutines, s.goroutinesAt = p.count, p.at
			}
		case Heap:
			if !p.at.Before(s.heapAt) {
				s.runtime.HeapBytes, s.heapAt = p.count, p.at
			}
		default:
			second := p.at.Unix()
			b := &s.buckets[second%windowLimit]
			if b.second != second {
				*b = bucket{second: second}
			}
			c := &b.local
			if p.source == Generated {
				c = &b.generated
			}
			switch p.metric {
			case RequestCount:
				c.requests += p.count
			case ErrorCount:
				c.errors += p.count
			case Duration:
				c.latencyCount += p.count
				c.latencySum += p.sum
			}
		}
	}
}

func (s *Store) Snapshot(now time.Time, seconds int) (Health, Summary) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	health := Health{
		KafkaConnected:   s.connected,
		ProcessedRecords: s.processed,
		RejectedRecords:  s.rejected,
		DuplicateRecords: s.duplicates,
	}
	if !s.latest.IsZero() {
		latest := s.latest.UTC()
		health.LastSampleAt = &latest
	}
	switch {
	case !s.enabled:
		health.Status = "disabled"
	case s.connected && !s.latest.IsZero() && now.Sub(s.latest) <= freshness:
		health.Status = "healthy"
	case s.latest.IsZero() && now.Sub(s.started) <= freshness:
		health.Status = "starting"
	default:
		health.Status = "disconnected"
	}

	var local, generated count
	for _, b := range s.buckets {
		if b.second > now.Unix()-int64(seconds) && b.second <= now.Unix() {
			local.add(b.local)
			generated.add(b.generated)
		}
	}
	summary := Summary{WindowSeconds: seconds, AsOf: now.UTC(), Local: local.traffic(), Generated: generated.traffic()}
	if !s.heapAt.IsZero() && !s.goroutinesAt.IsZero() && now.Sub(s.heapAt) <= freshness && now.Sub(s.goroutinesAt) <= freshness {
		current := s.runtime
		summary.Runtime = &current
	}
	return health, summary
}

func (c *count) add(other count) {
	c.requests += other.requests
	c.errors += other.errors
	c.latencyCount += other.latencyCount
	c.latencySum += other.latencySum
}

func (c count) traffic() Traffic {
	result := Traffic{Requests: c.requests, Errors: c.errors}
	if c.requests > 0 {
		rate := 100 * float64(min(c.errors, c.requests)) / float64(c.requests)
		result.ErrorRatePercent = &rate
	}
	if c.latencyCount > 0 {
		latency := c.latencySum / float64(c.latencyCount)
		result.MeanLatencyMs = &latency
	}
	return result
}
