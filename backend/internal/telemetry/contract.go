package telemetry

const (
	Topic           = "cloudpulse.metrics.v1"
	Service         = "cloudpulse-api"
	VersionKey      = "cloudpulse.telemetry.schema_version"
	SourceKey       = "cloudpulse.traffic.source"
	Version         = "1"
	GeneratedHeader = "X-CloudPulse-Traffic"
	Generated       = "generated"
	Local           = "local"
	RequestCount    = "cloudpulse.http.requests"
	ErrorCount      = "cloudpulse.http.errors"
	Duration        = "cloudpulse.http.duration"
	Goroutines      = "cloudpulse.runtime.goroutines"
	Heap            = "cloudpulse.runtime.heap"
)
