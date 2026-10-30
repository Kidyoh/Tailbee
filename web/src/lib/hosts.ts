import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "./api/client";

export type AgentHost = Schemas["Host"];
export type JoinToken = Schemas["JoinToken"];
export type JoinTokenCreated = Schemas["JoinTokenCreated"];

/** This server's Docker connection and every enrolled agent, refreshed every few seconds. */
export function useHosts(fast = false) {
  return useQuery({
    queryKey: ["hosts"],
    queryFn: async () => unwrap(await api.GET("/api/v1/hosts")),
    refetchInterval: fast ? 2_000 : 10_000,
  });
}

export function useJoinTokens(enabled: boolean) {
  return useQuery({ queryKey: ["join-tokens"], queryFn: async () => unwrap(await api.GET("/api/v1/hosts/tokens")) ?? [], enabled });
}

export function useCreateJoinToken() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { name?: string; uses?: number; expiresIn?: string }) => unwrap(await api.POST("/api/v1/hosts/tokens", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["join-tokens"] }),
  });
}

export function useDeleteJoinToken() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.DELETE("/api/v1/hosts/tokens/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["join-tokens"] }),
  });
}

export function useRemoveHost() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, forget }: { id: number; forget: boolean }) =>
      unwrap(await api.DELETE("/api/v1/hosts/{id}", { params: { path: { id }, query: { forget } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["hosts"] }),
  });
}
