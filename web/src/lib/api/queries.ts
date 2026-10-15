import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { iso } from "../time-range";
import { api, unwrap } from "./client";

export interface RangeArgs {
  q?: string;
  from: number;
  to: number;
}

export function useInfo() {
  return useQuery({
    queryKey: ["info"],
    queryFn: async () => unwrap(await api.GET("/api/v1/info")),
    refetchInterval: 10_000,
  });
}

export function useOverview({ from, to }: RangeArgs, refreshMs: number) {
  return useQuery({
    queryKey: ["overview", from, to],
    queryFn: async ({ signal }) => unwrap(await api.GET("/api/v1/overview", { params: { query: { from: iso(from), to: iso(to) } }, signal })),
    placeholderData: keepPreviousData,
    refetchInterval: refreshMs || false,
  });
}

export function useHistogram(args: RangeArgs & { buckets?: number; groupBy?: "level" | "source" }, opts: { enabled?: boolean } = {}) {
  const { q = "", from, to, buckets = 120, groupBy = "level" } = args;
  return useQuery({
    queryKey: ["histogram", q, from, to, buckets, groupBy],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/api/v1/logs/histogram", {
          params: { query: { q, from: iso(from), to: iso(to), buckets, groupBy } },
          signal,
        }),
      ),
    placeholderData: keepPreviousData,
    enabled: opts.enabled ?? true,
    retry: false,
  });
}

export function useSearch({ q = "", from, to }: RangeArgs, pageSize = 200) {
  return useInfiniteQuery({
    queryKey: ["search", q, from, to, pageSize],
    initialPageParam: "",
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/api/v1/logs/search", {
          params: { query: { q, from: iso(from), to: iso(to), limit: pageSize, ...(pageParam ? { cursor: pageParam } : {}) } },
          signal,
        }),
      ),
    getNextPageParam: (last) => last.next || undefined,
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useFields({ q = "", from, to }: RangeArgs) {
  return useQuery({
    queryKey: ["fields", q, from, to],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/api/v1/logs/fields", { params: { query: { q, from: iso(from), to: iso(to), sample: 1000 } }, signal })),
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useLogContext(id: number | null, scope: "all" | "container") {
  return useQuery({
    queryKey: ["context", id, scope],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/api/v1/logs/{id}/context", { params: { path: { id: id! }, query: { before: 40, after: 40, scope } }, signal })),
    enabled: id !== null,
    retry: 2,
    retryDelay: 300,
  });
}

export function useSavedSearches() {
  return useQuery({
    queryKey: ["searches"],
    queryFn: async () => unwrap(await api.GET("/api/v1/searches")) ?? [],
  });
}

export function useCreateSavedSearch() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (body: { name: string; query: string }) => unwrap(await api.POST("/api/v1/searches", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["searches"] }),
  });
}

export function useDeleteSavedSearch() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.DELETE("/api/v1/searches/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["searches"] }),
  });
}

export function useSetDemo() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (enabled: boolean) => unwrap(await api.POST("/api/v1/demo", { body: { enabled } })),
    onSuccess: () => {
      // History is backfilled in the background; refresh charts as it lands.
      void qc.invalidateQueries();
      setTimeout(() => void qc.invalidateQueries(), 2500);
      setTimeout(() => void qc.invalidateQueries(), 6000);
    },
  });
}
