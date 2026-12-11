export type Range = "1H" | "6H" | "24H";
export type Metric = "requests" | "latency" | "errors" | "health";
export type ServiceStatus = "Operational" | "Degraded";

export const services = [
  {
    name: "api-gateway",
    team: "Edge",
    latency: 38,
    rate: "1.24k",
    status: "Operational",
  },
  {
    name: "identity-service",
    team: "Platform",
    latency: 52,
    rate: "486",
    status: "Operational",
  },
  {
    name: "events-worker",
    team: "Data",
    latency: 184,
    rate: "312",
    status: "Degraded",
  },
  {
    name: "telemetry-ingest",
    team: "Observability",
    latency: 64,
    rate: "892",
    status: "Operational",
  },
  {
    name: "query-engine",
    team: "Data",
    latency: 71,
    rate: "208",
    status: "Operational",
  },
  {
    name: "notification-api",
    team: "Platform",
    latency: 43,
    rate: "96",
    status: "Operational",
  },
] as const satisfies ReadonlyArray<{
  name: string;
  team: string;
  latency: number;
  rate: string;
  status: ServiceStatus;
}>;

export const operationalCount = services.filter(
  (service) => service.status === "Operational",
).length;

const requestSamples = [
  650, 730, 685, 760, 715, 890, 975, 850, 935, 1110, 990, 1195, 1110, 1050,
  1290, 1180, 1390, 1210, 1300, 1450, 1270, 1360, 1235, 1240,
];
const endMinutes = 12 * 60;
const rangeMinutes: Record<Range, number> = {
  "1H": 60,
  "6H": 360,
  "24H": 1440,
};

export function getSamples(range: Range) {
  return requestSamples.map((sample, index) => {
    const offset = Math.round(
      (index / (requestSamples.length - 1)) * rangeMinutes[range],
    );
    const utcMinute = endMinutes - rangeMinutes[range] + offset;
    const requests =
      sample +
      (range === "1H"
        ? 0
        : Math.round(Math.sin(index * 1.5) * (range === "6H" ? 110 : 230)));
    return {
      utcMinute,
      requests,
      previous: Math.round(requests * 0.67 + Math.cos(index) * 72),
      latency: Math.round(47 + requests / 40 + Math.sin(index) * 15),
      errors: Number((0.14 + (index % 5) * 0.025).toFixed(2)),
    };
  });
}

export function formatUTC(utcMinute: number) {
  const minute = (utcMinute + 1440) % 1440;
  return `${String(Math.floor(minute / 60)).padStart(2, "0")}:${String(minute % 60).padStart(2, "0")}`;
}
