import { History, RefreshCw } from "lucide-react";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";

const ranges = [
  { label: "15 min", minutes: 15, interval: "1m" },
  { label: "1 hour", minutes: 60, interval: "1m" },
  { label: "6 hours", minutes: 360, interval: "5m" },
  { label: "24 hours", minutes: 1440, interval: "15m" },
] as const;
type Range = (typeof ranges)[number];

type Traffic = {
  requests: number;
  errors: number;
  errorRatePercent: number | null;
  meanLatencyMs: number | null;
};
type Bucket = {
  from: string;
  local: Traffic | null;
  generated: Traffic | null;
  runtime: {
    meanGoroutines: number | null;
    meanHeapBytes: number | null;
  } | null;
};
type HistoryResult = {
  from: string;
  to: string;
  intervalSeconds: number;
  buckets: Bucket[];
};

async function readHistory(
  range: Range,
  signal: AbortSignal,
): Promise<HistoryResult | null> {
  const end = Math.floor(Date.now() / 10_000) * 10_000 + 10_000;
  const query = new URLSearchParams({
    service: "cloudpulse-api",
    interval: range.interval,
    from: new Date(end - range.minutes * 60_000).toISOString(),
    to: new Date(end).toISOString(),
  });
  const response = await fetch("/api/telemetry/history?" + query, { signal });
  if (response.status === 503) return null;
  if (!response.ok) throw new Error("Historical telemetry could not be read.");
  const result: HistoryResult = await response.json();
  if (
    result.intervalSeconds !== Number.parseInt(range.interval, 10) * 60 ||
    !Number.isFinite(Date.parse(result.from)) ||
    !Number.isFinite(Date.parse(result.to)) ||
    !Array.isArray(result.buckets)
  )
    throw new Error("Unexpected historical response.");
  return result;
}

const number = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 });
const utc = new Intl.DateTimeFormat("en-GB", {
  timeZone: "UTC",
  hour: "2-digit",
  minute: "2-digit",
});
function format(value: number | null | undefined, unit = "") {
  return value == null ? "—" : number.format(value) + unit;
}

const chartMetrics = {
  requests: "Requests",
  errorRatePercent: "Error rate (%)",
  meanLatencyMs: "Mean latency (ms)",
} as const;
type ChartMetric = keyof typeof chartMetrics;

function HistoryData({
  data,
  metric,
  asOf,
}: {
  data: HistoryResult;
  metric: ChartMetric;
  asOf: number;
}) {
  const byTime = new Map(
    data.buckets.map((bucket) => [Date.parse(bucket.from), bucket]),
  );
  const from = Date.parse(data.from);
  const to = Date.parse(data.to);
  const step = data.intervalSeconds * 1000;
  const plot = Array.from(
    { length: Math.min(240, Math.ceil((to - from) / step)) },
    (_, i) => {
      const time = from + i * step;
      const bucket = byTime.get(time);
      return {
        time,
        local: bucket?.local?.[metric] ?? null,
        generated: bucket?.generated?.[metric] ?? null,
      };
    },
  );
  const hasRequests = plot.some(
    (point) => point.local !== null || point.generated !== null,
  );
  const completed = plot.filter((point) => point.time + step <= asOf);
  const [previous, latest] = completed.slice(-2);
  const source =
    previous?.local != null && latest?.local != null ? "local" : "generated";
  const older = previous?.[source];
  const newer = latest?.[source];
  const change = older != null && newer != null ? newer - older : null;
  return (
    <>
      {hasRequests && (
        <>
          <figure
            className="history-chart"
            aria-label={`${chartMetrics[metric]} over time`}
          >
            <ResponsiveContainer width="100%" height="100%" minWidth={0}>
              <LineChart
                data={plot}
                margin={{ top: 12, right: 18, left: 0, bottom: 4 }}
              >
                <CartesianGrid
                  vertical={false}
                  stroke="var(--grid)"
                  strokeDasharray="3 5"
                />
                <XAxis
                  dataKey="time"
                  type="number"
                  domain={[from, to]}
                  tickFormatter={(time: number) => utc.format(time)}
                  tick={{ fill: "var(--muted)", fontSize: 11 }}
                />
                <YAxis
                  width={43}
                  allowDecimals={metric !== "requests"}
                  tick={{ fill: "var(--muted)", fontSize: 11 }}
                />
                <Tooltip
                  labelFormatter={(time) => utc.format(Number(time)) + " UTC"}
                  contentStyle={{
                    background: "var(--raised)",
                    border: "1px solid var(--border)",
                    borderRadius: 8,
                    color: "var(--text)",
                  }}
                  itemStyle={{ color: "var(--text)" }}
                />
                <Line
                  name="Local requests"
                  dataKey="local"
                  stroke="var(--accent)"
                  strokeWidth={2.25}
                  dot={{ r: 3 }}
                  isAnimationActive={false}
                />
                <Line
                  name="Generated test traffic"
                  dataKey="generated"
                  stroke="var(--blue)"
                  strokeWidth={2.25}
                  strokeDasharray="5 3"
                  dot={{ r: 3 }}
                  isAnimationActive={false}
                />
              </LineChart>
            </ResponsiveContainer>
          </figure>
          <div className="chart-footer">
            <span>
              <i style={{ backgroundColor: "var(--accent)" }} /> Local requests
            </span>
            <span>
              <i className="history-generated" /> Generated test traffic
            </span>
            <span className="chart-unit">{chartMetrics[metric]} · UTC</span>
          </div>
          {change !== null && (
            <p className="history-comparison">
              {source === "local" ? "Local requests" : "Generated test traffic"}{" "}
              · Last two complete buckets: {change > 0 ? "+" : ""}
              {format(
                change,
                metric === "errorRatePercent"
                  ? " pp"
                  : metric === "meanLatencyMs"
                    ? " ms"
                    : " requests",
              )}
            </p>
          )}
        </>
      )}
      <div
        className="table-scroll history-table"
        tabIndex={0}
        role="region"
        aria-label="Historical telemetry values"
      >
        <table>
          <thead>
            <tr>
              <th scope="col">Bucket start (UTC)</th>
              <th scope="col">Local requests</th>
              <th scope="col">Local error rate / latency</th>
              <th scope="col">Generated requests</th>
              <th scope="col">Generated error rate / latency</th>
              <th scope="col">Mean goroutines / heap</th>
            </tr>
          </thead>
          <tbody>
            {data.buckets.map((bucket) => (
              <tr key={bucket.from}>
                <th scope="row">
                  <time dateTime={bucket.from}>
                    {bucket.from.slice(0, 10)}{" "}
                    {utc.format(Date.parse(bucket.from))}
                  </time>
                </th>
                <td>{format(bucket.local?.requests)}</td>
                <td>
                  {format(bucket.local?.errorRatePercent, "%")} /{" "}
                  {format(bucket.local?.meanLatencyMs, " ms")}
                </td>
                <td>{format(bucket.generated?.requests)}</td>
                <td>
                  {format(bucket.generated?.errorRatePercent, "%")} /{" "}
                  {format(bucket.generated?.meanLatencyMs, " ms")}
                </td>
                <td>
                  {format(bucket.runtime?.meanGoroutines)} /{" "}
                  {format(
                    bucket.runtime?.meanHeapBytes == null
                      ? null
                      : bucket.runtime.meanHeapBytes / 1048576,
                    " MiB",
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

export function HistoryTelemetry({
  autoRefresh = true,
}: {
  autoRefresh?: boolean;
}) {
  const [range, setRange] = useState<Range>(ranges[0]);
  const [metric, setMetric] = useState<ChartMetric>("requests");
  const query = useQuery({
    queryKey: ["telemetry-history", range.minutes],
    queryFn: ({ signal }) => readHistory(range, signal),
    refetchInterval: autoRefresh ? 15_000 : false,
    retry: false,
  });
  return (
    <section className="panel history-panel" aria-labelledby="history-title">
      <div className="panel-header">
        <div>
          <h2 id="history-title">
            <History size={16} /> Historical telemetry
          </h2>
          <p>Stored measurements · CloudPulse API</p>
        </div>
        <div className="history-controls">
          <select
            aria-label="Historical chart metric"
            value={metric}
            onChange={(event) => {
              const key = event.target.value as ChartMetric;
              if (key in chartMetrics) setMetric(key);
            }}
          >
            {Object.entries(chartMetrics).map(([key, label]) => (
              <option key={key} value={key}>
                {label}
              </option>
            ))}
          </select>
          <select
            aria-label="Historical time range"
            value={range.minutes}
            onChange={(event) => {
              const next = ranges.find(
                (option) => option.minutes === Number(event.target.value),
              );
              if (next) setRange(next);
            }}
          >
            {ranges.map((option) => (
              <option key={option.minutes} value={option.minutes}>
                {option.label}
              </option>
            ))}
          </select>
          <button
            type="button"
            className="icon-button"
            aria-label="Refresh historical telemetry"
            onClick={() => void query.refetch({ cancelRefetch: false })}
            disabled={query.isFetching}
          >
            <RefreshCw size={15} />
          </button>
        </div>
      </div>
      {query.isPending ? (
        <p className="live-message" role="status">
          Loading stored measurements…
        </p>
      ) : query.isError ? (
        <p className="live-message" role="alert">
          Historical data could not be read. Try refreshing.
        </p>
      ) : query.data === null ? (
        <p className="live-message" role="status">
          Historical storage is unavailable. The preview will retry
          automatically.
        </p>
      ) : query.data.buckets.length === 0 ? (
        <p className="live-message" role="status">
          No stored measurements in this range.
        </p>
      ) : (
        <HistoryData
          data={query.data}
          metric={metric}
          asOf={query.dataUpdatedAt}
        />
      )}
    </section>
  );
}
