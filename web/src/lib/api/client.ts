import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
export type Entry = Schemas["Entry"];
export type Container = Schemas["Container"];
export type SavedSearch = Schemas["SavedSearch"];
export type FieldStat = Schemas["FieldStat"];
export type RatePoint = Schemas["RatePoint"];
export type LogsEvent = Schemas["LogsEvent"];
export type MetricsEvent = Schemas["MetricsEvent"];
export type ContainersEvent = Schemas["ContainersEvent"];
export type HistogramBody = Schemas["HistogramOutputBody"];
export type OverviewBody = Schemas["OverviewOutputBody"];
export type InfoBody = Schemas["InfoOutputBody"];

export const api = createClient<paths>({ baseUrl: "" });

/** Error raised for non-2xx API responses, carrying the RFC 7807 body. */
export class ApiError extends Error {
  status: number;
  /** For query syntax errors: span of the problem in the query string. */
  queryError?: { pos: number; end: number; message: string };

  constructor(status: number, body: unknown) {
    const b = (body ?? {}) as Schemas["ErrorModel"];
    const detail = b.errors?.[0];
    super(detail?.message ?? b.detail ?? `Request failed (${status})`);
    this.status = status;
    const v = detail?.value as { pos?: number; end?: number } | undefined;
    if (detail?.location === "query.q" && typeof v?.pos === "number") {
      this.queryError = { pos: v.pos, end: v.end ?? v.pos + 1, message: detail.message ?? "invalid query" };
    }
  }
}

/** Unwraps an openapi-fetch result, throwing ApiError on failure. */
export function unwrap<T>(res: { data?: T; error?: unknown; response: Response }): T {
  if (res.error !== undefined || !res.response.ok) throw new ApiError(res.response.status, res.error);
  return res.data as T;
}
export type Template = Schemas["Template"];
export type CompareItem = Schemas["CompareItem"];
export type Anomaly = Schemas["Anomaly"];
export type Incident = Schemas["Incident"];
export type IncidentDetail = Schemas["IncidentDetailOutputBody"];
export type LogEvent = Schemas["Event"];
export type AlertRule = Schemas["AlertRule"];
export type RuleInput = Schemas["RuleInput"];
export type Channel = Schemas["Channel"];
export type ChannelInput = Schemas["ChannelInput"];
export type ChannelSpec = Schemas["ChannelSpec"];
export type AlertEvent = Schemas["AlertEvent"];
export type RulePreview = Schemas["Preview"];
export type AnomalyEvent = Schemas["AnomalyEvent"];
export type IncidentEvent = Schemas["IncidentEvent"];
