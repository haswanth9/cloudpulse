import {
  Activity,
  ArrowRight,
  Bell,
  CircleCheck,
  Clock,
  Database,
  Filter,
  ListFilter,
  RadioTower,
  RefreshCw,
  Search,
  Server,
  ShieldAlert,
} from "lucide-react";
import {
  lazy,
  Suspense,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

const HistoryTelemetry = lazy(() =>
  import("./HistoryTelemetry").then(({ HistoryTelemetry }) => ({
    default: HistoryTelemetry,
  })),
);

type Status = "healthy" | "degraded" | "unavailable" | "unknown";
type Traffic = {
  requests: number;
  errors: number;
  errorRatePercent: number | null;
  meanLatencyMs: number | null;
};
type Service = {
  name: string;
  status: Status;
  pipeline: string;
  lastSampleAt: string | null;
  summary?: { windowSeconds: number; local: Traffic; generated: Traffic };
};
type Component = { id: string; name: string; status: Status; detail: string };
type Health = {
  checkedAt: string;
  components: Component[];
  pipeline: {
    status?: string;
    lastSampleAt?: string | null;
    processedRecords?: number;
    rejectedRecords?: number;
    duplicateRecords?: number;
  };
  cache: { status: string; hits: number; misses: number; failures: number };
};
type Config = {
  name: string;
  metric: string;
  source: string;
  severity: string;
  operator: string;
  threshold: number;
  intervalSeconds: number;
  sustainSeconds: number;
  cooldownSeconds: number;
  enabled: boolean;
};
type Rule = Config & { id: number };
type Alert = {
  id: number;
  ruleId: number;
  name: string;
  metric: string;
  source: string;
  severity: string;
  observed: number;
  openedAt: string;
  acknowledgedAt: string | null;
  resolvedAt: string | null;
  resolution: string | null;
};
type Event = {
  id: number;
  at: string;
  severity: string;
  source: string;
  type: string;
  message: string;
  detail: Record<string, string | number | boolean>;
};
type EventPage = { events: Event[]; nextBefore?: number };

const number = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 });
const clock = new Intl.DateTimeFormat(undefined, {
  timeZone: "UTC",
  dateStyle: "medium",
  timeStyle: "medium",
});
const metricLabels: Record<string, string> = {
  error_rate: "HTTP error rate (%)",
  latency: "Mean latency (ms)",
  throughput: "Throughput (req/s)",
  postgres: "PostgreSQL health",
  redis: "Redis health",
  kafka: "Kafka health",
  collector: "Collector health",
};
const sources = [
  "api",
  "postgres",
  "redis",
  "kafka",
  "collector",
  "pipeline",
  "alerts",
];
const types = [
  "health_changed",
  "records_rejected",
  "alert_triggered",
  "alert_acknowledged",
  "alert_resolved",
  "rule_saved",
];
const initialRule: Config = {
  name: "",
  metric: "error_rate",
  source: "generated",
  severity: "warning",
  operator: "above",
  threshold: 5,
  intervalSeconds: 10,
  sustainSeconds: 20,
  cooldownSeconds: 60,
  enabled: true,
};
const display = (value: string) => value.replaceAll("_", " ");
const timestamp = (value?: string | null) =>
  value && Number.isFinite(Date.parse(value)) && Date.parse(value) > 0
    ? clock.format(new Date(value)) + " UTC"
    : "—";
const value = (n?: number | null, suffix = "") =>
  n == null ? "—" : number.format(n) + suffix;

async function api<T>(
  path: string,
  signal?: AbortSignal,
  mutation?: { method: string; body: unknown },
): Promise<T> {
  const response = await fetch("/api/operations/" + path, {
    signal,
    method: mutation?.method,
    headers: mutation ? { "Content-Type": "application/json" } : undefined,
    body: mutation ? JSON.stringify(mutation.body) : undefined,
  });
  if (!response.ok) {
    if (response.status === 400)
      throw new Error("Check the selected filters or rule settings.");
    if (response.status === 409)
      throw new Error("This workspace already has 50 rules.");
    throw new Error("This workspace is temporarily unavailable. Please retry.");
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

function useOperation<T>(path: string, refresh: number | false = 10_000) {
  return useQuery({
    queryKey: ["operations", path],
    queryFn: ({ signal }) => api<T>(path, signal),
    refetchInterval: refresh,
    retry: false,
  });
}

function Badge({ state }: { state: string }) {
  const tone = ["healthy", "enabled", "acknowledged"].includes(state)
    ? "ok"
    : ["unavailable", "critical", "firing"].includes(state)
      ? "bad"
      : ["degraded", "warning"].includes(state)
        ? "warn"
        : "neutral";
  return (
    <span className={`ops-badge ops-${tone}`}>
      <i />
      {display(state)}
    </span>
  );
}

function Heading({
  title,
  detail,
  actions,
}: {
  title: string;
  detail: string;
  actions?: ReactNode;
}) {
  return (
    <header className="ops-heading">
      <div>
        <h1>{title}</h1>
        <p>{detail}</p>
      </div>
      {actions}
    </header>
  );
}

function State({
  loading,
  message,
  empty,
}: {
  loading: boolean;
  message?: string;
  empty?: string;
}) {
  if (loading)
    return (
      <div className="ops-state" role="status">
        <span className="skeleton ops-skeleton" />
        <span>Loading measured data…</span>
      </div>
    );
  if (message)
    return (
      <div className="ops-state" role="alert">
        <ShieldAlert size={18} />
        <span>{message}</span>
      </div>
    );
  return empty ? (
    <div className="ops-state" role="status">
      <span>{empty}</span>
    </div>
  ) : null;
}

function Reload({
  disabled,
  onClick,
}: {
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button className="ops-button" disabled={disabled} onClick={onClick}>
      <RefreshCw size={15} /> Refresh
    </button>
  );
}

export function MonitoringHealth() {
  const query = useOperation<Health>("health");
  if (!query.data || query.isError) return null;
  return (
    <section className="ops-health-strip" aria-label="Infrastructure status">
      {query.data.components.slice(0, 5).map((component) => (
        <div key={component.id}>
          <span>{component.name}</span>
          <Badge state={component.status} />
        </div>
      ))}
      <a href="#infrastructure">
        Infrastructure details <ArrowRight size={14} />
      </a>
    </section>
  );
}

export function Infrastructure() {
  const query = useOperation<Health>("health");
  const data = !query.isError ? query.data : undefined;
  const icons: Record<string, typeof Server> = {
    api: Server,
    postgres: Database,
    redis: Database,
    kafka: Activity,
    collector: RadioTower,
    pipeline: Activity,
  };
  return (
    <div className="ops-workspace">
      <Heading
        title="Infrastructure health"
        detail="Connectivity and telemetry freshness for the local stack."
        actions={
          <Reload
            disabled={query.isFetching}
            onClick={() => void query.refetch({ cancelRefetch: false })}
          />
        }
      />
      <State loading={query.isPending} message={query.error?.message} />
      {data && (
        <>
          <p className="ops-updated">
            <Clock size={14} /> Last checked {timestamp(data.checkedAt)}
          </p>
          <div className="ops-component-grid">
            {data.components.map((c) => {
              const Icon = icons[c.id] ?? Server;
              return (
                <section className="panel ops-component" key={c.id}>
                  <div>
                    <span className="ops-component-icon">
                      <Icon size={18} />
                    </span>
                    <Badge state={c.status} />
                  </div>
                  <h2>{c.name}</h2>
                  <p>{c.detail}</p>
                </section>
              );
            })}
          </div>
          <div className="ops-pair">
            <section className="panel ops-box">
              <h2>Redis query cache</h2>
              <dl className="ops-values">
                <div>
                  <dt>Hits</dt>
                  <dd>{value(data.cache.hits)}</dd>
                </div>
                <div>
                  <dt>Misses</dt>
                  <dd>{value(data.cache.misses)}</dd>
                </div>
                <div>
                  <dt>Failures</dt>
                  <dd>{value(data.cache.failures)}</dd>
                </div>
              </dl>
            </section>
            <section className="panel ops-box">
              <h2>Kafka consumer counters</h2>
              <dl className="ops-values">
                <div>
                  <dt>Processed</dt>
                  <dd>{value(data.pipeline.processedRecords)}</dd>
                </div>
                <div>
                  <dt>Rejected</dt>
                  <dd>{value(data.pipeline.rejectedRecords)}</dd>
                </div>
                <div>
                  <dt>Duplicates</dt>
                  <dd>{value(data.pipeline.duplicateRecords)}</dd>
                </div>
              </dl>
              <p>Last sample {timestamp(data.pipeline.lastSampleAt)}</p>
            </section>
          </div>
        </>
      )}
    </div>
  );
}

function ServiceMetrics({
  traffic,
  label,
  seconds,
}: {
  traffic: Traffic;
  label: string;
  seconds: number;
}) {
  return (
    <section className="panel ops-box">
      <h2>{label}</h2>
      <dl className="ops-values">
        <div>
          <dt>Requests per second</dt>
          <dd>
            {traffic.requests
              ? value(traffic.requests / seconds, " req/s")
              : "—"}
          </dd>
        </div>
        <div>
          <dt>HTTP error rate</dt>
          <dd>{value(traffic.errorRatePercent, "%")}</dd>
        </div>
        <div>
          <dt>Mean latency</dt>
          <dd>{value(traffic.meanLatencyMs, " ms")}</dd>
        </div>
        <div>
          <dt>HTTP errors</dt>
          <dd>{value(traffic.errors)}</dd>
        </div>
      </dl>
    </section>
  );
}

export function ServiceMonitoring({ detail = false }: { detail?: boolean }) {
  const result = useOperation<Service[]>("services");
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState("");
  const data = result.isError ? [] : (result.data ?? []);
  const visible = data.filter(
    (service) =>
      service.name.includes(search.trim().toLowerCase()) &&
      (!status || service.status === status),
  );
  const service = data.find((entry) => entry.name === "cloudpulse-api");
  if (detail)
    return (
      <div className="ops-workspace">
        <a className="ops-back" href="#service-monitoring">
          ← Service monitoring
        </a>
        <Heading
          title="cloudpulse-api"
          detail="Measured HTTP traffic for the instrumented Go service."
          actions={service && <Badge state={service.status} />}
        />
        <State
          loading={result.isPending}
          message={result.error?.message}
          empty={
            !result.isPending && !service?.summary
              ? "Current service measurements are unavailable."
              : undefined
          }
        />
        {service?.summary && (
          <>
            <p className="ops-updated">
              <Clock size={14} /> Last sample {timestamp(service.lastSampleAt)}
            </p>
            <div className="ops-pair">
              <ServiceMetrics
                traffic={service.summary.local}
                label="Local requests"
                seconds={service.summary.windowSeconds}
              />
              <ServiceMetrics
                traffic={service.summary.generated}
                label="Generated test traffic"
                seconds={service.summary.windowSeconds}
              />
            </div>
          </>
        )}
        <Suspense fallback={<State loading />}>
          <HistoryTelemetry />
        </Suspense>
      </div>
    );
  return (
    <div className="ops-workspace">
      <Heading
        title="Service monitoring"
        detail="Explore the instrumented services in this workspace."
      />
      <section className="panel ops-box" aria-label="Instrumented services">
        <div className="ops-filter-bar">
          <label className="ops-search">
            <Search size={16} />
            <input
              aria-label="Search monitored services"
              placeholder="Search monitored services…"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </label>
          <select
            aria-label="Service health filter"
            value={status}
            onChange={(event) => setStatus(event.target.value)}
          >
            <option value="">All health states</option>
            {["healthy", "degraded", "unavailable", "unknown"].map((item) => (
              <option key={item}>{item}</option>
            ))}
          </select>
        </div>
        <State
          loading={result.isPending}
          message={result.error?.message}
          empty={!visible.length ? "No matching services." : undefined}
        />
        {visible.map((service) => (
          <a
            key={service.name}
            href="#service-detail"
            className="ops-service-row"
          >
            <span className="ops-component-icon">
              <Server size={19} />
            </span>
            <span>
              <strong>{service.name}</strong>
              <small>
                Go HTTP API · Last sample {timestamp(service.lastSampleAt)}
              </small>
            </span>
            <Badge state={service.status} />
            <ArrowRight size={16} />
          </a>
        ))}
      </section>
    </div>
  );
}

export function AlertWorkspace() {
  const rules = useOperation<Rule[]>("rules");
  const alerts = useOperation<Alert[]>("alerts");
  const client = useQueryClient();
  const [editing, setEditing] = useState<number | null>(null);
  const [form, setForm] = useState<Config>(initialRule);
  const [filter, setFilter] = useState("open");
  const [severity, setSeverity] = useState("");
  const [source, setSource] = useState("");
  const [notice, setNotice] = useState("");
  const save = useMutation({
    mutationFn: ({ id, config }: { id: number; config: Config }) =>
      api<Rule>(id ? "rules/" + id : "rules", undefined, {
        method: id ? "PUT" : "POST",
        body: config,
      }),
    onSuccess: () => {
      setNotice("Rule saved.");
      setEditing(null);
      void client.invalidateQueries({ queryKey: ["operations"] });
    },
  });
  const acknowledge = useMutation({
    mutationFn: (id: number) =>
      api<void>(`alerts/${id}/acknowledge`, undefined, {
        method: "POST",
        body: {},
      }),
    onSuccess: () => {
      setNotice("Alert acknowledged.");
      void client.invalidateQueries({ queryKey: ["operations", "alerts"] });
    },
  });
  const system = !["error_rate", "latency", "throughput"].includes(form.metric);
  const visible = (alerts.isError ? [] : (alerts.data ?? [])).filter(
    (alert) => {
      const status = alert.resolvedAt
        ? "resolved"
        : alert.acknowledgedAt
          ? "acknowledged"
          : "firing";
      return (
        (!filter ||
          (filter === "open" ? status !== "resolved" : status === filter)) &&
        (!severity || alert.severity === severity) &&
        (!source || alert.source === source)
      );
    },
  );
  function edit(rule?: Rule) {
    save.reset();
    setNotice("");
    if (!rule) {
      setForm(initialRule);
      setEditing(0);
      return;
    }
    const {
      name,
      metric,
      source,
      severity,
      operator,
      threshold,
      intervalSeconds,
      sustainSeconds,
      cooldownSeconds,
      enabled,
    } = rule;
    setForm({
      name,
      metric,
      source,
      severity,
      operator,
      threshold,
      intervalSeconds,
      sustainSeconds,
      cooldownSeconds,
      enabled,
    });
    setEditing(rule.id);
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (editing !== null)
      save.mutate({ id: editing, config: { ...form, name: form.name.trim() } });
  }
  return (
    <div className="ops-workspace">
      <Heading
        title="Alerts"
        detail="Review active incidents and configure local threshold rules."
        actions={
          <button className="ops-button ops-primary" onClick={() => edit()}>
            <Bell size={15} /> New rule
          </button>
        }
      />
      {notice && (
        <p className="ops-notice" role="status">
          <CircleCheck size={16} />
          {notice}
        </p>
      )}
      {editing !== null && (
        <section className="panel ops-box" aria-label="Alert rule editor">
          <h2>{editing ? "Edit alert rule" : "Create an alert rule"}</h2>
          <form className="ops-form" onSubmit={submit}>
            <label>
              Rule name
              <input
                required
                maxLength={60}
                value={form.name}
                onChange={(event) =>
                  setForm({ ...form, name: event.target.value })
                }
              />
            </label>
            <label>
              Measured metric
              <select
                value={form.metric}
                onChange={(event) => {
                  const metric = event.target.value;
                  const operating = [
                    "postgres",
                    "redis",
                    "kafka",
                    "collector",
                  ].includes(metric);
                  setForm({
                    ...form,
                    metric,
                    source: operating ? "system" : "generated",
                    operator: operating ? "below" : "above",
                    threshold: operating ? 1 : 5,
                  });
                }}
              >
                {Object.entries(metricLabels).map(([key, label]) => (
                  <option key={key} value={key}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Traffic source
              <select
                value={form.source}
                disabled={system}
                onChange={(event) =>
                  setForm({ ...form, source: event.target.value })
                }
              >
                {system ? (
                  <option value="system">Infrastructure probe</option>
                ) : (
                  <>
                    <option value="local">Local requests</option>
                    <option value="generated">Generated test traffic</option>
                  </>
                )}
              </select>
            </label>
            <label>
              Severity
              <select
                value={form.severity}
                onChange={(event) =>
                  setForm({ ...form, severity: event.target.value })
                }
              >
                <option value="warning">Warning</option>
                <option value="critical">Critical</option>
              </select>
            </label>
            <label>
              Condition
              <select
                value={form.operator}
                disabled={system}
                onChange={(event) =>
                  setForm({ ...form, operator: event.target.value })
                }
              >
                <option value="above">Above</option>
                <option value="below">Below</option>
              </select>
            </label>
            <label>
              Threshold
              <input
                type="number"
                required
                min={0}
                max={form.metric === "error_rate" ? 100 : 1000000}
                step="any"
                disabled={system}
                value={form.threshold}
                onChange={(event) =>
                  setForm({ ...form, threshold: event.target.valueAsNumber })
                }
              />
            </label>
            <label>
              Evaluation interval (s)
              <input
                type="number"
                required
                min={5}
                max={300}
                value={form.intervalSeconds}
                onChange={(event) =>
                  setForm({
                    ...form,
                    intervalSeconds: event.target.valueAsNumber,
                  })
                }
              />
            </label>
            <label>
              Sustain for (s)
              <input
                type="number"
                required
                min={0}
                max={3600}
                value={form.sustainSeconds}
                onChange={(event) =>
                  setForm({
                    ...form,
                    sustainSeconds: event.target.valueAsNumber,
                  })
                }
              />
            </label>
            <label>
              Cooldown (s)
              <input
                type="number"
                required
                min={0}
                max={86400}
                value={form.cooldownSeconds}
                onChange={(event) =>
                  setForm({
                    ...form,
                    cooldownSeconds: event.target.valueAsNumber,
                  })
                }
              />
            </label>
            <label className="ops-check">
              <input
                type="checkbox"
                checked={form.enabled}
                onChange={(event) =>
                  setForm({ ...form, enabled: event.target.checked })
                }
              />{" "}
              Evaluate this rule
            </label>
            {save.error && (
              <p className="ops-form-error" role="alert">
                {save.error.message}
              </p>
            )}
            <div className="ops-form-actions">
              <button
                type="button"
                className="ops-button"
                onClick={() => setEditing(null)}
              >
                Cancel
              </button>
              <button
                className="ops-button ops-primary"
                disabled={save.isPending}
              >
                Save rule
              </button>
            </div>
          </form>
        </section>
      )}
      <section className="panel ops-box" aria-label="Alert incidents">
        <div className="ops-panel-title">
          <h2>Alert incidents</h2>
          <div className="ops-filter-bar">
            <select
              aria-label="Alert status"
              value={filter}
              onChange={(event) => setFilter(event.target.value)}
            >
              <option value="">All statuses</option>
              <option value="open">Open alerts</option>
              <option value="firing">Firing</option>
              <option value="acknowledged">Acknowledged</option>
              <option value="resolved">Resolved</option>
            </select>
            <select
              aria-label="Alert severity"
              value={severity}
              onChange={(event) => setSeverity(event.target.value)}
            >
              <option value="">All severities</option>
              <option>warning</option>
              <option>critical</option>
            </select>
            <select
              aria-label="Alert source"
              value={source}
              onChange={(event) => setSource(event.target.value)}
            >
              <option value="">All sources</option>
              <option value="generated">Generated test traffic</option>
              <option value="local">Local requests</option>
              <option value="system">Infrastructure</option>
            </select>
          </div>
        </div>
        <State
          loading={alerts.isPending}
          message={alerts.error?.message ?? acknowledge.error?.message}
          empty={!visible.length ? "No alerts match these filters." : undefined}
        />
        {visible.length > 0 && (
          <div
            className="table-scroll"
            role="region"
            aria-label="Incident list"
            tabIndex={0}
          >
            <table className="ops-table">
              <thead>
                <tr>
                  <th>Rule</th>
                  <th>Severity</th>
                  <th>Status</th>
                  <th>Observed</th>
                  <th>Opened (UTC)</th>
                  <th>Action</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((a) => (
                  <tr key={a.id}>
                    <th scope="row">
                      {a.name}
                      <small>
                        {a.source === "generated"
                          ? "Generated test traffic"
                          : a.source === "local"
                            ? "Local requests"
                            : "Infrastructure"}
                      </small>
                    </th>
                    <td>
                      <Badge state={a.severity} />
                    </td>
                    <td>
                      <Badge
                        state={
                          a.resolvedAt
                            ? "resolved"
                            : a.acknowledgedAt
                              ? "acknowledged"
                              : "firing"
                        }
                      />
                      {a.resolvedAt && <small>{timestamp(a.resolvedAt)}</small>}
                    </td>
                    <td>{value(a.observed)}</td>
                    <td>{timestamp(a.openedAt)}</td>
                    <td>
                      {!a.resolvedAt && !a.acknowledgedAt && (
                        <button
                          className="ops-button"
                          aria-label={`Acknowledge ${a.name}`}
                          disabled={acknowledge.isPending}
                          onClick={() => acknowledge.mutate(a.id)}
                        >
                          Acknowledge
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
      <section className="panel ops-box" aria-label="Alert rules">
        <div className="ops-panel-title">
          <h2>Rules</h2>
        </div>
        <State
          loading={rules.isPending}
          message={rules.error?.message}
          empty={
            !rules.data?.length
              ? "No rules configured. Create a rule to evaluate measured telemetry."
              : undefined
          }
        />
        {!rules.isError &&
          (rules.data ?? []).map((r) => (
            <div className="ops-rule-row" key={r.id}>
              <span>
                <strong>{r.name}</strong>
                <small>
                  {metricLabels[r.metric]} ·{" "}
                  {r.source === "generated"
                    ? "Generated test traffic"
                    : r.source === "local"
                      ? "Local requests"
                      : "Infrastructure"}{" "}
                  · {r.operator} {value(r.threshold)}
                </small>
              </span>
              <Badge state={r.enabled ? "enabled" : "disabled"} />
              <button
                className="ops-button"
                onClick={() => edit(r)}
                aria-label={`Edit ${r.name}`}
              >
                Edit
              </button>
            </div>
          ))}
      </section>
    </div>
  );
}

export function EventExplorer() {
  const [severity, setSeverity] = useState("");
  const [source, setSource] = useState("");
  const [type, setType] = useState("");
  const [hours, setHours] = useState("24");
  const [search, setSearch] = useState("");
  const [term, setTerm] = useState("");
  const [cursors, setCursors] = useState([0]);
  const before = cursors.at(-1) ?? 0;
  const query = new URLSearchParams({ hours, limit: "20" });
  if (severity) query.set("severity", severity);
  if (source) query.set("source", source);
  if (type) query.set("type", type);
  if (term) query.set("q", term);
  if (before) query.set("before", String(before));
  const result = useOperation<EventPage>(
    "events?" + query,
    before ? false : 12_000,
  );
  const data = result.isError ? undefined : result.data;
  return (
    <div className="ops-workspace">
      <Heading
        title="Event explorer"
        detail="Search structured health changes, rejected telemetry, and alert activity."
        actions={
          <Reload
            disabled={result.isFetching}
            onClick={() => void result.refetch({ cancelRefetch: false })}
          />
        }
      />
      <section className="panel ops-box" aria-label="Operational events">
        <form
          className="ops-filter-bar"
          onSubmit={(event) => {
            event.preventDefault();
            setTerm(search.trim());
            setCursors([0]);
          }}
        >
          <label className="ops-search">
            <Search size={16} />
            <input
              aria-label="Search event messages"
              placeholder="Search event messages…"
              maxLength={80}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </label>
          <button className="ops-button">
            <Filter size={15} /> Search
          </button>
          <select
            aria-label="Event severity"
            value={severity}
            onChange={(event) => {
              setSeverity(event.target.value);
              setCursors([0]);
            }}
          >
            <option value="">All severities</option>
            {["info", "warning", "critical"].map((item) => (
              <option key={item}>{item}</option>
            ))}
          </select>
          <select
            aria-label="Event source"
            value={source}
            onChange={(event) => {
              setSource(event.target.value);
              setCursors([0]);
            }}
          >
            <option value="">All sources</option>
            {sources.map((item) => (
              <option key={item}>{item}</option>
            ))}
          </select>
          <select
            aria-label="Event type"
            value={type}
            onChange={(event) => {
              setType(event.target.value);
              setCursors([0]);
            }}
          >
            <option value="">All event types</option>
            {types.map((item) => (
              <option key={item} value={item}>
                {display(item)}
              </option>
            ))}
          </select>
          <select
            aria-label="Event time range"
            value={hours}
            onChange={(event) => {
              setHours(event.target.value);
              setCursors([0]);
            }}
          >
            <option value="1">Last hour</option>
            <option value="24">Last 24 hours</option>
            <option value="168">Last 7 days</option>
          </select>
        </form>
        <State
          loading={result.isPending}
          message={result.error?.message}
          empty={
            !data?.events.length
              ? "No operational events match these filters."
              : undefined
          }
        />
        {data?.events.map((event) => (
          <details className="ops-event" key={event.id}>
            <summary>
              <ListFilter size={15} />
              <span>
                <strong>{event.message}</strong>
                <small>
                  {display(event.type)} · {event.source}
                </small>
              </span>
              <Badge state={event.severity} />
              <time dateTime={event.at}>{timestamp(event.at)}</time>
            </summary>
            <dl>
              {Object.entries(event.detail).map(([key, detail]) => (
                <div key={key}>
                  <dt>{key.replace(/([A-Z])/g, " $1")}</dt>
                  <dd>{String(detail)}</dd>
                </div>
              ))}
            </dl>
          </details>
        ))}
        {(before !== 0 || data?.nextBefore) && (
          <div className="ops-pagination">
            <button
              className="ops-button"
              disabled={cursors.length === 1}
              onClick={() => setCursors(cursors.slice(0, -1))}
            >
              Previous
            </button>
            <span>Page {cursors.length}</span>
            <button
              className="ops-button"
              disabled={!data?.nextBefore}
              onClick={() => {
                if (data?.nextBefore) setCursors([...cursors, data.nextBefore]);
              }}
            >
              Next
            </button>
          </div>
        )}
      </section>
    </div>
  );
}
