import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { iso } from "../time-range";
import { api, unwrap, type ChannelInput, type RuleInput } from "./client";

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

export function useSearch({ q = "", from, to }: RangeArgs, pageSize = 200, enabled = true) {
  return useInfiniteQuery({
    enabled,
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

// ---- patterns ----

export function useTemplates(args: RangeArgs & { buckets?: number; limit?: number; minLevel?: "warn" | "error" }, opts: { enabled?: boolean } = {}) {
  const { q = "", from, to, buckets = 30, limit = 500, minLevel } = args;
  return useQuery({
    queryKey: ["templates", q, from, to, buckets, limit, minLevel],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/api/v1/templates", {
          params: { query: { q, from: iso(from), to: iso(to), buckets, limit, ...(minLevel ? { minLevel } : {}) } },
          signal,
        }),
      ),
    placeholderData: keepPreviousData,
    enabled: opts.enabled ?? true,
    retry: false,
  });
}

export function useTemplate(id: number | null, { from, to }: RangeArgs) {
  return useQuery({
    queryKey: ["template", id, from, to],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/api/v1/templates/{id}", { params: { path: { id: id! }, query: { from: iso(from), to: iso(to), buckets: 60 } }, signal })),
    enabled: id !== null,
    placeholderData: keepPreviousData,
  });
}

export function useCompareTemplates(args: { q?: string; a: [number, number]; b: [number, number] }, enabled: boolean) {
  const { q = "", a, b } = args;
  return useQuery({
    queryKey: ["compare", q, a, b],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/api/v1/templates/compare", {
          params: { query: { q, aFrom: iso(a[0]), aTo: iso(a[1]), bFrom: iso(b[0]), bTo: iso(b[1]), limit: 200 } },
          signal,
        }),
      ),
    enabled,
    placeholderData: keepPreviousData,
  });
}

// ---- anomalies & incidents ----

export function useAnomalies({ from, to }: RangeArgs, status = "", refreshMs = 15_000) {
  return useQuery({
    queryKey: ["anomalies", from, to, status],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/api/v1/anomalies", { params: { query: { from: iso(from), to: iso(to), limit: 1000, ...(status ? { status } : {}) } }, signal })) ?? [],
    placeholderData: keepPreviousData,
    refetchInterval: refreshMs || false,
  });
}

export function useIncidents({ from, to }: RangeArgs, status = "", refreshMs = 15_000) {
  return useQuery({
    queryKey: ["incidents", from, to, status],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/api/v1/incidents", { params: { query: { from: iso(from), to: iso(to), limit: 500, ...(status ? { status } : {}) } }, signal })) ?? [],
    placeholderData: keepPreviousData,
    refetchInterval: refreshMs || false,
  });
}

export function useIncident(id: number) {
  return useQuery({
    queryKey: ["incident", id],
    queryFn: async ({ signal }) => unwrap(await api.GET("/api/v1/incidents/{id}", { params: { path: { id } }, signal })),
    refetchInterval: 15_000,
  });
}

export function useEvents({ q = "", from, to }: RangeArgs, kind = "") {
  return useQuery({
    queryKey: ["events", q, from, to, kind],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/api/v1/events", { params: { query: { q, from: iso(from), to: iso(to), limit: 1000, ...(kind ? { kind } : {}) } }, signal })) ?? [],
    placeholderData: keepPreviousData,
    retry: false,
  });
}

function invalidateIntel(qc: ReturnType<typeof useQueryClient>) {
  for (const k of ["anomalies", "incidents", "incident", "overview"]) void qc.invalidateQueries({ queryKey: [k] });
}

export function useMarkExpected() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, ...body }: { id: number; for?: string; note?: string }) =>
      unwrap(await api.POST("/api/v1/anomalies/{id}/expected", { params: { path: { id } }, body })),
    onSuccess: () => invalidateIntel(qc),
  });
}

export function useResolveAnomaly() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.POST("/api/v1/anomalies/{id}/resolve", { params: { path: { id } } })),
    onSuccess: () => invalidateIntel(qc),
  });
}

export function useResolveIncident() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.POST("/api/v1/incidents/{id}/resolve", { params: { path: { id } } })),
    onSuccess: () => invalidateIntel(qc),
  });
}

// ---- alerts ----

export function useChannelTypes() {
  return useQuery({
    queryKey: ["channel-types"],
    queryFn: async () => unwrap(await api.GET("/api/v1/alerts/channel-types")) ?? [],
    staleTime: Infinity,
  });
}

export function useChannels() {
  return useQuery({ queryKey: ["channels"], queryFn: async () => unwrap(await api.GET("/api/v1/alerts/channels")) ?? [] });
}

export function useRules() {
  return useQuery({ queryKey: ["rules"], queryFn: async () => unwrap(await api.GET("/api/v1/alerts/rules")) ?? [], refetchInterval: 30_000 });
}

export function useAlertHistory({ from, to }: RangeArgs, rule?: number) {
  return useQuery({
    queryKey: ["alert-history", from, to, rule],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/api/v1/alerts/history", { params: { query: { from: iso(from), to: iso(to), limit: 500, ...(rule ? { rule } : {}) } }, signal })) ?? [],
    placeholderData: keepPreviousData,
    refetchInterval: 30_000,
  });
}

export function useRulePreview(body: RuleInput | null) {
  return useQuery({
    queryKey: ["rule-preview", body],
    queryFn: async ({ signal }) => unwrap(await api.POST("/api/v1/alerts/preview", { body: body!, signal })),
    enabled: body !== null,
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useSaveChannel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, ...body }: ChannelInput & { id?: number }) =>
      id
        ? unwrap(await api.PUT("/api/v1/alerts/channels/{id}", { params: { path: { id } }, body }))
        : unwrap(await api.POST("/api/v1/alerts/channels", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["channels"] }),
  });
}

export function useDeleteChannel() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.DELETE("/api/v1/alerts/channels/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["channels"] }),
  });
}

export function useTestChannel() {
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.POST("/api/v1/alerts/channels/{id}/test", { params: { path: { id } } })),
  });
}

export function useSaveRule() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, ...body }: RuleInput & { id?: number }) =>
      id ? unwrap(await api.PUT("/api/v1/alerts/rules/{id}", { params: { path: { id } }, body })) : unwrap(await api.POST("/api/v1/alerts/rules", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["rules"] }),
  });
}

export function useDeleteRule() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => unwrap(await api.DELETE("/api/v1/alerts/rules/{id}", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["rules"] }),
  });
}
