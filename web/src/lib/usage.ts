import { useQuery } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "./api/client";

export type Usage = Schemas["UsageBody"];
export type HostUsage = Schemas["HostUsage"];
export type ContainerUsage = Schemas["ContainerUsage"];

/** Live CPU, memory, network and disk use (sampled every 5 s on the hub and agents). */
export function useUsage() {
  return useQuery({
    queryKey: ["usage"],
    queryFn: async () => unwrap(await api.GET("/api/v1/stats")),
    refetchInterval: 5_000,
  });
}
