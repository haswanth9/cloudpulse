import { useQuery } from "@tanstack/react-query";

export function useHealth() {
  return useQuery({
    queryKey: ["api-health"],
    queryFn: async ({ signal }) => {
      const response = await fetch("/api/health", { signal });
      if (!response.ok) throw new Error("Health check failed.");
      const health: unknown = await response.json();
      if (
        typeof health !== "object" ||
        health === null ||
        !("status" in health) ||
        health.status !== "ok" ||
        !("service" in health) ||
        health.service !== "cloudpulse-api"
      ) {
        throw new Error("Unexpected health response.");
      }
      return health;
    },
    retry: false,
    refetchInterval: 30_000,
  });
}
