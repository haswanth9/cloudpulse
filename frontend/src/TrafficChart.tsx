import { Activity } from "lucide-react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  type TooltipContentProps,
  XAxis,
  YAxis,
} from "recharts";
import { formatUTC, getSamples, type Metric, type Range } from "./demo";

const chartMetrics = {
  requests: {
    title: "Request volume",
    unit: "req/s",
    color: "var(--accent)",
    detail: "Throughput across all monitored services",
  },
  latency: {
    title: "P95 latency",
    unit: "ms",
    color: "var(--blue)",
    detail: "95th percentile request duration",
  },
  errors: {
    title: "Error rate",
    unit: "%",
    color: "var(--amber)",
    detail: "Percentage of requests returning errors",
  },
};

type ChartMetric = Exclude<Metric, "health">;
const metricNumber = new Intl.NumberFormat("en-US");

function formatValue(value: number, metric: ChartMetric) {
  if (metric === "errors") return `${value.toFixed(2)}%`;
  return `${metricNumber.format(value)} ${chartMetrics[metric].unit}`;
}

function ChartTooltip({
  active,
  payload,
  label,
  metric,
}: TooltipContentProps & { metric: ChartMetric }) {
  if (!active || label === undefined || !payload.length) return null;
  const utcMinute = Number(label);
  const current = payload.find((entry) => entry.dataKey === metric)?.value;
  const previous = payload.find((entry) => entry.dataKey === "previous")?.value;
  const { color, title } = chartMetrics[metric];

  return (
    <div className="chart-tooltip" role="status">
      <div className="tooltip-heading">
        <strong>{formatUTC(utcMinute)} UTC</strong>
        {utcMinute < 0 && <span>Previous day</span>}
      </div>
      <dl>
        {typeof current === "number" && (
          <div>
            <dt>
              <i style={{ color }} />
              {title}
            </dt>
            <dd>{formatValue(current, metric)}</dd>
          </div>
        )}
        {typeof previous === "number" && (
          <div>
            <dt>
              <i className="tooltip-comparison" />
              Previous window
            </dt>
            <dd>{formatValue(previous, metric)}</dd>
          </div>
        )}
      </dl>
    </div>
  );
}

export function TrafficChart({
  metric,
  range,
  onRange,
}: {
  metric: ChartMetric;
  range: Range;
  onRange: (range: Range) => void;
}) {
  const { title, unit, color, detail } = chartMetrics[metric];
  const samples = getSamples(range);
  const latest = samples.at(-1)?.[metric];
  return (
    <section
      className="panel traffic-panel"
      id="traffic"
      tabIndex={-1}
      aria-labelledby="traffic-title"
    >
      <div className="panel-header">
        <div>
          <h2 id="traffic-title">
            <Activity size={16} /> {title}
          </h2>
          <p>{detail}</p>
        </div>
        <div className="segments" role="group" aria-label="Chart time range">
          {(["1H", "6H", "24H"] as const).map((option) => (
            <button
              type="button"
              key={option}
              aria-pressed={option === range}
              onClick={() => onRange(option)}
            >
              {option}
            </button>
          ))}
        </div>
      </div>
      <figure className="chart">
        <figcaption className="sr-only">
          Simulated {title.toLowerCase()} over the last {range}. Latest value{" "}
          {latest} {unit}. Times in UTC.
        </figcaption>
        <div className="chart-plot">
          <ResponsiveContainer width="100%" height="100%" minWidth={0}>
            <AreaChart
              data={samples}
              margin={{ top: 12, right: 18, left: -6, bottom: 0 }}
            >
              <defs>
                <linearGradient id="metric-fill" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor={color} stopOpacity={0.23} />
                  <stop offset="100%" stopColor={color} stopOpacity={0.015} />
                </linearGradient>
              </defs>
              <CartesianGrid
                stroke="var(--grid)"
                vertical={false}
                strokeDasharray="3 5"
              />
              <XAxis
                dataKey="utcMinute"
                tickFormatter={formatUTC}
                tick={{ fill: "var(--muted)", fontSize: 12 }}
                minTickGap={30}
                axisLine={false}
                tickLine={false}
                tickMargin={9}
              />
              <YAxis
                width={55}
                tick={{ fill: "var(--muted)", fontSize: 12 }}
                axisLine={false}
                tickLine={false}
                tickFormatter={(value: number) =>
                  metric === "errors"
                    ? `${value.toFixed(2)}%`
                    : value >= 1000
                      ? `${(value / 1000).toFixed(1)}k`
                      : String(value)
                }
              />
              <Tooltip
                content={(props) => <ChartTooltip {...props} metric={metric} />}
                cursor={{ stroke: "var(--comparison)", strokeDasharray: "3 4" }}
                isAnimationActive={false}
                allowEscapeViewBox={{ x: false, y: false }}
              />
              {metric === "requests" && (
                <Area
                  name="Previous window"
                  dataKey="previous"
                  type="monotone"
                  stroke="var(--comparison)"
                  fill="none"
                  strokeWidth={1.5}
                  strokeDasharray="4 5"
                  isAnimationActive={false}
                />
              )}
              <Area
                name={title}
                unit={` ${unit}`}
                dataKey={metric}
                type="monotone"
                stroke={color}
                strokeWidth={2.25}
                fill="url(#metric-fill)"
                activeDot={{ r: 4, strokeWidth: 2, stroke: "var(--panel)" }}
                isAnimationActive={false}
              />
            </AreaChart>
          </ResponsiveContainer>
        </div>
      </figure>
      <div className="chart-footer">
        <span>
          <i style={{ backgroundColor: color }} /> Current window
        </span>
        {metric === "requests" && (
          <span>
            <i className="comparison" /> Previous window
          </span>
        )}
        <span className="chart-unit">{unit} · UTC</span>
      </div>
    </section>
  );
}
