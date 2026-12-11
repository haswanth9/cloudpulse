import { Box, Search, Server } from "lucide-react";
import { useState } from "react";
import { operationalCount, services, type ServiceStatus } from "./demo";

export function ServiceHealth() {
  const operationalPercent = (operationalCount / services.length) * 100;

  return (
    <section className="panel health-panel" aria-labelledby="health-title">
      <div className="panel-header">
        <div>
          <h2 id="health-title">
            <Server size={16} /> Fleet health
          </h2>
          <p>Simulated service availability</p>
        </div>
      </div>
      <div className="fleet">
        <div
          className="ring"
          style={{
            background: `conic-gradient(var(--accent) 0 ${operationalPercent}%, var(--amber) ${operationalPercent}% 100%)`,
          }}
          aria-hidden="true"
        >
          <div>
            <strong>{services.length}</strong>
            <span>Services</span>
          </div>
        </div>
        <dl className="fleet-legend">
          <div>
            <dt>
              <i className="dot success" /> Operational
            </dt>
            <dd>{operationalCount}</dd>
          </div>
          <div>
            <dt>
              <i className="dot warning" /> Degraded
            </dt>
            <dd>{services.length - operationalCount}</dd>
          </div>
        </dl>
      </div>
      <div className="health-footer">
        <i className="dot warning" /> {services.length - operationalCount}{" "}
        service showing elevated latency
      </div>
    </section>
  );
}

export function ServiceTable() {
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<ServiceStatus | "All statuses">(
    "All statuses",
  );
  const filter = search.trim().toLowerCase();
  const filtered = services.filter(
    (service) =>
      (status === "All statuses" || status === service.status) &&
      `${service.name} ${service.team}`.toLowerCase().includes(filter),
  );

  return (
    <section
      className="panel services-panel"
      id="services"
      tabIndex={-1}
      aria-labelledby="services-title"
    >
      <div className="panel-header">
        <div>
          <h2 id="services-title">
            <Box size={16} /> Services{" "}
            <span className="count">{services.length}</span>
          </h2>
          <p>Health and performance of monitored services</p>
        </div>
        <div className="table-controls">
          <label className="search-field">
            <Search size={15} />
            <input
              type="search"
              placeholder="Find a service…"
              aria-label="Find a service"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </label>
          <select
            aria-label="Filter service status"
            value={status}
            onChange={(event) =>
              setStatus(event.target.value as ServiceStatus | "All statuses")
            }
          >
            <option>All statuses</option>
            <option>Operational</option>
            <option>Degraded</option>
          </select>
        </div>
      </div>
      {filtered.length ? (
        <div
          className="table-scroll"
          tabIndex={0}
          role="region"
          aria-label="Simulated services"
        >
          <table>
            <thead>
              <tr>
                <th scope="col">Service</th>
                <th scope="col">Status</th>
                <th scope="col">P95 latency</th>
                <th scope="col">Requests / sec</th>
                <th scope="col">Team</th>
              </tr>
            </thead>
            <tbody>
              {filtered.map((service) => (
                <tr key={service.name}>
                  <th scope="row">
                    <span className="service-icon">
                      <Box size={15} />
                    </span>
                    {service.name}
                  </th>
                  <td>
                    <span
                      className={`status-chip ${service.status === "Operational" ? "success" : "warning"}`}
                    >
                      <i className="dot" />
                      {service.status}
                    </span>
                  </td>
                  <td>{service.latency} ms</td>
                  <td>{service.rate}</td>
                  <td className="muted">{service.team}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div className="empty" role="status">
          <Search size={23} />
          <strong>No matching services</strong>
          <p>Try a different name, team, or status.</p>
          <button
            className="outline-button"
            onClick={() => {
              setSearch("");
              setStatus("All statuses");
            }}
          >
            Clear filters
          </button>
        </div>
      )}
    </section>
  );
}
