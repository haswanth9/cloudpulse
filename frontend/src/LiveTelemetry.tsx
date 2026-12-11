import { RadioTower, RefreshCw } from "lucide-react";
import { useQuery } from "@tanstack/react-query";

type Traffic = {
  requests: number;
  errors: number;
  errorRatePercent: number | null;
  meanLatencyMs: number | null;
};

type Summary = {
  windowSeconds: number;
  asOf: string;
  local: Traffic;
  generated: Traffic;
  runtime: { goroutines: number; heapBytes: number } | null;
};

type Result =
  | { status: "ready"; summary: Summary }
  | { status: "starting" | "disconnected" | "disabled" };

function record(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function finite(value: unknown): value is number {
  return typeof value === "number" && Number.isFinite(value) && value >= 0;
}

function nullable(value: unknown): value is number | null {
  return value === null || finite(value);
}

function traffic(value: unknown): value is Traffic {
  return (
    record(value) &&
    finite(value.requests) &&
    finite(value.errors) &&
    nullable(value.errorRatePercent) &&
    nullable(value.meanLatencyMs)
  );
}

function summary(value: unknown): value is Summary {
  return (
    record(value) &&
    value.windowSeconds === 60 &&
    typeof value.asOf === "string" &&
    Number.isFinite(Date.parse(value.asOf)) &&
    traffic(value.local) &&
    traffic(value.generated) &&
    (value.runtime === null ||
      (record(value.runtime) &&
        finite(value.runtime.goroutines) &&
        finite(value.runtime.heapBytes)))
  );
}

async function readTelemetry(signal: AbortSignal): Promise<Result> {
  const response = await fetch("/api/telemetry/summary?window=60", { signal });
  const payload: unknown = await response.json();
  if (response.status === 503 && record(payload)) {
    if (
      payload.code === "starting" ||
      payload.code === "disconnected" ||
      payload.code === "disabled"
    ) {
      return { status: payload.code };
    }
  }
  if (!response.ok || !summary(payload))
    throw new Error("Live telemetry could not be read.");
  return { status: "ready", summary: payload };
}

const count = new Intl.NumberFormat();
const decimal = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 });

function TrafficMetrics({ title, data }: { title: string; data: Traffic }) {
  return (
    <div className="live-source">
      <h3>{title}</h3>
      <dl>
        <div>
          <dt>Requests</dt>
          <dd>{count.format(data.requests)}</dd>
        </div>
        <div>
          <dt>Throughput</dt>
          <dd>{decimal.format(data.requests / 60)} req/s</dd>
        </div>
        <div>
          <dt>HTTP error rate</dt>
          <dd>
            {data.errorRatePercent === null
              ? "—"
              : `${decimal.format(data.errorRatePercent)}%`}
          </dd>
        </div>
        <div>
          <dt>Mean latency</dt>
          <dd>
            {data.meanLatencyMs === null
              ? "—"
              : `${decimal.format(data.meanLatencyMs)} ms`}
          </dd>
        </div>
      </dl>
    </div>
  );
}

export function LiveTelemetry({
  autoRefresh,
  onAutoRefresh,
}: {
  autoRefresh: boolean;
  onAutoRefresh: (enabled: boolean) => void;
}) {
  const query = useQuery({
    queryKey: ["live-telemetry", 60],
    queryFn: ({ signal }) => readTelemetry(signal),
    retry: false,
    refetchInterval: autoRefresh ? 5000 : false,
  });
  const result = query.data;
  const current =
    !query.isError && result?.status === "ready" ? result.summary : undefined;
  const hasRequests =
    current && current.local.requests + current.generated.requests > 0;
  let status = "Connected";
  let message = "";
  if (query.isPending) {
    status = "Loading";
    message = "Checking the telemetry pipeline…";
  } else if (query.isError) {
    status = "Error";
    message =
      "Live telemetry could not be read. Check the local API and try again.";
  } else if (result?.status === "disconnected") {
    status = "Disconnected";
    message =
      "The telemetry stream is unavailable. This preview will reconnect automatically.";
  } else if (result?.status === "disabled") {
    status = "Disabled";
    message = "Start the local Docker Compose stack to enable live telemetry.";
  } else if (result?.status === "starting") {
    status = "Starting";
    message = "Waiting for the first metrics from the Collector and Kafka.";
  } else if (!hasRequests) {
    message = "No HTTP requests were collected in the last 60 seconds.";
  }

  return (
    <section
      className="panel live-panel"
      id="live-telemetry"
      aria-labelledby="live-title"
      tabIndex={-1}
    >
      <div className="panel-header">
        <div>
          <h1 id="live-title">
            <RadioTower size={16} /> Live telemetry preview
          </h1>
          <p>Measured HTTP activity from the local API · Rolling 60 seconds</p>
        </div>
        <div className="live-actions">
          <label className="live-auto">
            <input
              type="checkbox"
              checked={autoRefresh}
              onChange={(event) => onAutoRefresh(event.target.checked)}
            />{" "}
            Auto refresh
          </label>
          <span
            className={`status-chip ${current ? "success" : "warning"}`}
            role="status"
          >
            <i className="dot" />
            {status}
          </span>
          <button
            className="icon-button"
            type="button"
            aria-label="Refresh live telemetry"
            title="Refresh live telemetry"
            onClick={() => void query.refetch({ cancelRefetch: false })}
            disabled={query.isFetching}
          >
            <RefreshCw size={15} />
          </button>
        </div>
      </div>
      {query.isPending && (
        <div className="live-loading" aria-hidden="true">
          <span className="skeleton" />
          <span className="skeleton" />
        </div>
      )}
      {current && (
        <p className="live-timestamp">
          Last updated{" "}
          {new Date(current.asOf).toLocaleTimeString(undefined, {
            timeZone: "UTC",
          })}{" "}
          UTC
        </p>
      )}
      {message && (
        <div
          className="live-message"
          role={query.isError ? "alert" : undefined}
        >
          {message}
        </div>
      )}
      {hasRequests && (
        <div className="live-grid">
          <TrafficMetrics title="Local requests" data={current.local} />
          <TrafficMetrics
            title="Generated test traffic"
            data={current.generated}
          />
        </div>
      )}
      {current?.runtime && (
        <dl className="live-runtime">
          <div>
            <dt>Go goroutines</dt>
            <dd>{count.format(current.runtime.goroutines)}</dd>
          </div>
          <div>
            <dt>Go heap objects</dt>
            <dd>
              {decimal.format(current.runtime.heapBytes / 1024 / 1024)} MiB
            </dd>
          </div>
        </dl>
      )}
    </section>
  );
}
