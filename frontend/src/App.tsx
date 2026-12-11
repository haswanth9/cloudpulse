import {
  Activity,
  ArrowDownRight,
  ArrowUpRight,
  Bell,
  ChartNoAxesCombined,
  ChevronRight,
  CircleAlert,
  FlaskConical,
  Gauge,
  LayoutDashboard,
  ListFilter,
  Menu,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  RadioTower,
  RefreshCw,
  Server,
  Search,
  Sun,
  X,
} from "lucide-react";
import {
  lazy,
  Suspense,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  getSamples,
  operationalCount,
  services,
  type Metric,
  type Range,
} from "./demo";
import { useHealth } from "./health";
import { LiveTelemetry } from "./LiveTelemetry";
import {
  AlertWorkspace,
  EventExplorer,
  Infrastructure,
  MonitoringHealth,
  ServiceMonitoring,
} from "./Operations";
import { CommandPalette } from "./CommandPalette";
import { ServiceHealth, ServiceTable } from "./Services";

const TrafficChart = lazy(() =>
  import("./TrafficChart").then(({ TrafficChart }) => ({
    default: TrafficChart,
  })),
);

const HistoryTelemetry = lazy(() =>
  import("./HistoryTelemetry").then(({ HistoryTelemetry }) => ({
    default: HistoryTelemetry,
  })),
);

const metrics = [
  {
    id: "requests",
    label: "Requests / sec",
    value: "1.24k",
    delta: "+8.2%",
    trend: "up",
    icon: ChartNoAxesCombined,
  },
  {
    id: "latency",
    label: "P95 latency",
    value: "68 ms",
    delta: "−4.6%",
    trend: "down",
    icon: Gauge,
  },
  {
    id: "errors",
    label: "Error rate",
    value: "0.22%",
    delta: "+0.04 pp",
    trend: "warning",
    icon: CircleAlert,
  },
  {
    id: "health",
    label: "Healthy services",
    value: `${operationalCount} / ${services.length}`,
    delta: "1 degraded",
    trend: "warning",
    icon: Server,
  },
] as const;

const navigation = [
  { id: "overview", label: "Overview", icon: LayoutDashboard, demo: true },
  { id: "traffic", label: "Traffic", icon: Activity, demo: true },
  { id: "services", label: "Services", icon: Server, demo: true },
  {
    id: "live-telemetry",
    label: "Live telemetry",
    icon: RadioTower,
    demo: false,
  },
  {
    id: "service-monitoring",
    label: "Service monitoring",
    icon: Server,
    demo: false,
  },
  { id: "alerts", label: "Alerts", icon: Bell, demo: false },
  { id: "events", label: "Event explorer", icon: ListFilter, demo: false },
  {
    id: "infrastructure",
    label: "Infrastructure health",
    icon: Activity,
    demo: false,
  },
] as const;
const serviceDetail = {
  id: "service-detail",
  label: "cloudpulse-api",
  demo: false,
} as const;

const hourSamples = getSamples("1H");
const healthyServiceSamples = [6, 6, 6, 5, 6, 6, 6, 6, 5, operationalCount];

function currentSection() {
  if (window.location.hash === "#service-detail") return serviceDetail;
  return (
    navigation.find(({ id }) => window.location.hash === `#${id}`) ??
    navigation[0]
  );
}

function Sparkline({ metric }: { metric: Metric }) {
  const values =
    metric === "health"
      ? healthyServiceSamples
      : hourSamples.map((sample) => sample[metric]);
  const min = Math.min(...values);
  const span = Math.max(...values) - min || 1;
  const points = values.map(
    (value, index) =>
      `${2 + (index / (values.length - 1)) * 76},${24 - ((value - min) / span) * 20}`,
  );
  const [lastX, lastY] = points.at(-1)!.split(",");
  return (
    <svg
      className={`metric-sparkline sparkline-${metric}`}
      viewBox="0 0 81 28"
      aria-hidden="true"
      focusable="false"
    >
      <polyline points={points.join(" ")} />
      <circle cx={lastX} cy={lastY} r="1.8" />
    </svg>
  );
}

function initialTheme() {
  try {
    return localStorage.getItem("cloudpulse-theme") === "light"
      ? "light"
      : "dark";
  } catch {
    return "dark";
  }
}

export function App() {
  const [theme, setTheme] = useState<"dark" | "light">(initialTheme);
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [section, setSection] = useState(currentSection);
  const live = section.id === "live-telemetry";
  const [commandOpen, setCommandOpen] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const wasWorkspace = useRef(false);
  const menuButton = useRef<HTMLButtonElement>(null);
  const [metric, setMetric] = useState<Exclude<Metric, "health">>("requests");
  const [range, setRange] = useState<Range>("1H");
  const [toast, setToast] = useState("");
  const health = useHealth();

  useEffect(() => {
    function syncSection() {
      setSection(currentSection());
    }
    window.addEventListener("hashchange", syncSection);
    return () => window.removeEventListener("hashchange", syncSection);
  }, []);

  useLayoutEffect(() => {
    if (!section.demo) {
      window.scrollTo({ top: 0, behavior: "instant" });
      document.getElementById("main")?.focus({ preventScroll: true });
    } else if (wasWorkspace.current) {
      const target = document.getElementById(section.id);
      target?.scrollIntoView({ behavior: "instant" });
      target?.focus({ preventScroll: true });
    }
    wasWorkspace.current = !section.demo;
  }, [section.demo, section.id]);

  useEffect(() => {
    function shortcut(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setCommandOpen(true);
      } else if (
        !commandOpen &&
        event.altKey &&
        event.shiftKey &&
        (event.code === "Digit1" || event.code === "Digit2")
      ) {
        event.preventDefault();
        window.location.hash =
          event.code === "Digit1" ? "live-telemetry" : "alerts";
      }
    }
    window.addEventListener("keydown", shortcut);
    return () => window.removeEventListener("keydown", shortcut);
  }, [commandOpen]);

  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    try {
      localStorage.setItem("cloudpulse-theme", theme);
    } catch {
      /* Storage can be unavailable. */
    }
  }, [theme]);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(""), 3500);
    return () => window.clearTimeout(timer);
  }, [toast]);

  async function refresh() {
    const result = await health.refetch();
    setToast(
      result.isSuccess ? "API health verified." : "API health check failed.",
    );
  }

  return (
    <div
      className={`app-shell${collapsed ? " collapsed" : ""}${mobileOpen ? " mobile-open" : ""}`}
      onKeyDown={(event) => {
        if (event.key === "Escape" && mobileOpen) {
          setMobileOpen(false);
          menuButton.current?.focus();
        }
      }}
    >
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      {mobileOpen && (
        <button
          className="nav-overlay"
          aria-label="Dismiss navigation"
          onClick={() => {
            setMobileOpen(false);
            menuButton.current?.focus();
          }}
        />
      )}
      <aside className="sidebar" id="sidebar">
        <a
          className="brand"
          href="#overview"
          onClick={() => setMobileOpen(false)}
          aria-label="CloudPulse overview"
        >
          <span className="brand-symbol">
            <Activity size={21} strokeWidth={2.4} />
          </span>
          <span className="sidebar-text">CloudPulse</span>
        </a>
        <div className="workspace">
          <div className="workspace-icon">
            <Server size={16} />
          </div>
          <div className="sidebar-text">
            <strong>Infrastructure</strong>
            <small>Monitoring workspace</small>
          </div>
        </div>
        <nav aria-label="Main navigation">
          {[false, true].map((demo) => (
            <div className="nav-group" key={String(demo)}>
              <p className="sidebar-text nav-caption">
                {demo ? "DEMONSTRATION" : "MONITOR"}
              </p>
              {navigation
                .filter((item) => item.demo === demo)
                .map(({ id, label, icon: Icon }) => (
                  <a
                    key={id}
                    href={`#${id}`}
                    aria-label={label}
                    title={label}
                    aria-current={
                      section.id === id ||
                      (section.id === "service-detail" &&
                        id === "service-monitoring")
                        ? "location"
                        : undefined
                    }
                    onClick={() => setMobileOpen(false)}
                  >
                    <Icon size={18} />
                    <span className="sidebar-text">{label}</span>
                  </a>
                ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className="sidebar-health" aria-live="polite">
            {health.isPending ? (
              <>
                <span className="skeleton status-skeleton" />
                <span className="sr-only">Checking API</span>
              </>
            ) : (
              <>
                <i
                  className={`dot ${health.isError ? "warning" : "success"}`}
                />
                <span className="sidebar-text">
                  {health.isError ? "API unreachable" : "API connected"}
                </span>
                <span className="sr-only collapsed-status">
                  {health.isError ? "API unreachable" : "API connected"}
                </span>
              </>
            )}
          </div>
          <button
            className="collapse-button"
            aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
            onClick={() => setCollapsed(!collapsed)}
          >
            {collapsed ? (
              <PanelLeftOpen size={17} />
            ) : (
              <PanelLeftClose size={17} />
            )}
            <span className="sidebar-text">Collapse</span>
          </button>
        </div>
      </aside>

      <div className="main-shell">
        <header className="topbar">
          <button
            type="button"
            className="icon-button mobile-toggle"
            ref={menuButton}
            aria-label={mobileOpen ? "Close navigation" : "Open navigation"}
            aria-controls="sidebar"
            aria-expanded={mobileOpen}
            onClick={() => setMobileOpen(!mobileOpen)}
          >
            {mobileOpen ? <X size={19} /> : <Menu size={19} />}
          </button>
          <nav className="breadcrumbs" aria-label="Breadcrumb">
            <span>{section.demo ? "Demonstration" : "Monitoring"}</span>
            <ChevronRight size={13} aria-hidden="true" />
            <strong aria-current="location">{section.label}</strong>
          </nav>
          <div className="toolbar">
            <span className="demo-label">
              {!section.demo ? (
                <>
                  <RadioTower size={14} /> Live data
                </>
              ) : (
                <>
                  <FlaskConical size={14} /> Simulated data
                </>
              )}
            </span>
            <button
              className="icon-button command-trigger"
              aria-label="Open command palette"
              title="Open command palette (Ctrl or Command + K)"
              onClick={() => setCommandOpen(true)}
            >
              <Search size={17} />
            </button>
            <button
              className="icon-button"
              aria-label={
                theme === "dark"
                  ? "Switch to light theme"
                  : "Switch to dark theme"
              }
              onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
              title="Toggle theme"
            >
              {theme === "dark" ? <Sun size={18} /> : <Moon size={18} />}
            </button>
          </div>
        </header>

        <main id="main" tabIndex={-1}>
          {live ? (
            <>
              <LiveTelemetry
                autoRefresh={autoRefresh}
                onAutoRefresh={setAutoRefresh}
              />
              <MonitoringHealth />
              <Suspense
                fallback={
                  <p className="live-message" role="status">
                    Loading historical preview…
                  </p>
                }
              >
                <HistoryTelemetry autoRefresh={autoRefresh} />
              </Suspense>
            </>
          ) : section.id === "service-monitoring" ? (
            <ServiceMonitoring />
          ) : section.id === "service-detail" ? (
            <ServiceMonitoring detail />
          ) : section.id === "alerts" ? (
            <AlertWorkspace />
          ) : section.id === "events" ? (
            <EventExplorer />
          ) : section.id === "infrastructure" ? (
            <Infrastructure />
          ) : (
            <>
              <section className="intro" id="overview" tabIndex={-1}>
                <div>
                  <h1>Infrastructure overview</h1>
                  <p>
                    Monitor service health, traffic, and performance across your
                    fleet.
                  </p>
                </div>
                <button
                  className="outline-button"
                  onClick={() => void refresh()}
                  disabled={health.isFetching}
                >
                  <RefreshCw
                    size={15}
                    className={health.isFetching ? "spinning" : undefined}
                  />{" "}
                  Refresh API status
                </button>
              </section>

              {health.isError && (
                <div className="error-banner" role="alert">
                  <CircleAlert size={17} />
                  <span>
                    <strong>CloudPulse API is unreachable.</strong> Start the
                    backend, then refresh API status. The dashboard below uses
                    simulated data.
                  </span>
                </div>
              )}

              <div className="metric-grid" aria-label="Simulated key metrics">
                {metrics.map(
                  ({ id, label, value, delta, trend, icon: Icon }) => {
                    const content = (
                      <>
                        <span className="metric-top">
                          <span>{label}</span>
                          <Icon size={17} />
                        </span>
                        <span className="metric-reading">
                          <strong className="metric-value">{value}</strong>
                          <Sparkline metric={id} />
                        </span>
                        <span
                          className={`metric-delta ${trend === "warning" ? "warning" : "success"}`}
                        >
                          {id !== "health" &&
                            (trend === "down" ? (
                              <ArrowDownRight size={14} />
                            ) : (
                              <ArrowUpRight size={14} />
                            ))}
                          {delta}
                          <small>
                            {id === "health"
                              ? "in this fleet"
                              : "vs previous window"}
                          </small>
                        </span>
                      </>
                    );
                    return id === "health" ? (
                      <article className="metric-card" key={id}>
                        {content}
                      </article>
                    ) : (
                      <button
                        type="button"
                        className="metric-card"
                        key={id}
                        aria-pressed={metric === id}
                        aria-controls="traffic"
                        onClick={() => setMetric(id)}
                      >
                        {content}
                      </button>
                    );
                  },
                )}
              </div>

              <div className="insights-grid">
                <Suspense
                  fallback={
                    <section
                      className="panel chart-loading"
                      id="traffic"
                      tabIndex={-1}
                      aria-busy="true"
                      aria-label="Loading chart"
                    >
                      <div className="skeleton" />
                    </section>
                  }
                >
                  <TrafficChart
                    metric={metric}
                    range={range}
                    onRange={setRange}
                  />
                </Suspense>
                <ServiceHealth />
              </div>
              <ServiceTable />
              <footer>
                CloudPulse <span>·</span> Demonstration telemetry
              </footer>
            </>
          )}
        </main>
      </div>
      {commandOpen && (
        <CommandPalette
          open
          commands={navigation}
          onClose={() => setCommandOpen(false)}
          onNavigate={(id) => {
            setMobileOpen(false);
            window.location.hash = id;
          }}
        />
      )}
      {toast && (
        <div className="toast" role="status">
          <span>{toast}</span>
          <button
            className="icon-button"
            aria-label="Dismiss notification"
            onClick={() => setToast("")}
          >
            <X size={15} />
          </button>
        </div>
      )}
    </div>
  );
}
