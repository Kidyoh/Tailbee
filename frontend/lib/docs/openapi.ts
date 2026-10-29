import GithubSlugger from "github-slugger";
import spec from "@/content/openapi.json";
import { API_TAGS } from "./nav";

/* A small reader over Tailbee's OpenAPI document (content/openapi.json, a copy of api/openapi.json). */

export interface Schema {
  type?: string | string[];
  $ref?: string;
  description?: string;
  properties?: Record<string, Schema>;
  required?: string[];
  items?: Schema;
  enum?: unknown[];
  format?: string;
  default?: unknown;
  examples?: unknown[];
  minimum?: number;
  maximum?: number;
  additionalProperties?: Schema | boolean;
  oneOf?: Schema[];
  const?: unknown;
  title?: string;
}

export interface Param {
  name: string;
  in: "query" | "path" | "header" | "cookie";
  required?: boolean;
  description?: string;
  schema?: Schema;
  explode?: boolean;
}

export type Access = "public" | "user" | "admin";

export interface Operation {
  tag: string;
  tagTitle: string;
  method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  path: string;
  summary: string;
  description: string;
  operationId: string;
  anchor: string;
  params: Param[];
  body?: Schema;
  responses: { status: string; description: string; schema?: Schema; stream: boolean }[];
  access: Access;
}

const S = spec as unknown as {
  paths: Record<string, Record<string, Record<string, unknown>>>;
  components: { schemas: Record<string, Schema> };
};

export function resolve(s: Schema | undefined): Schema | undefined {
  if (!s?.$ref) return s;
  return S.components.schemas[s.$ref.split("/").pop()!];
}

export function refName(s: Schema | undefined): string | undefined {
  return s?.$ref?.split("/").pop();
}

// Mirrors internal/auth/middleware.go: which calls are public, and which need the admin role.
function access(method: string, path: string): Access {
  if (["/api/v1/auth/status", "/api/v1/auth/login", "/api/v1/auth/setup"].includes(path)) return "public";
  const unsafe = !["GET", "HEAD", "OPTIONS"].includes(method);
  const viewerWrites = path.startsWith("/api/v1/auth/") || path === "/api/v1/searches" || path.startsWith("/api/v1/searches/");
  const adminReads = path === "/api/v1/users" || path.startsWith("/api/v1/users/");
  return (unsafe && !viewerWrites) || adminReads ? "admin" : "user";
}

const ORDER = ["get", "post", "put", "patch", "delete"];

let cached: Operation[] | null = null;

export function operations(): Operation[] {
  if (cached) return cached;
  const titles = Object.fromEntries(API_TAGS.map((t) => [t.tag, t.title]));
  const slugger = new GithubSlugger();
  const out: Operation[] = [];
  for (const [path, ops] of Object.entries(S.paths)) {
    for (const m of ORDER) {
      const o = ops[m] as
        | { tags?: string[]; summary?: string; description?: string; operationId?: string; parameters?: Param[]; requestBody?: { content?: Record<string, { schema?: Schema }> }; responses?: Record<string, { description?: string; content?: Record<string, { schema?: Schema }> }> }
        | undefined;
      if (!o) continue;
      const tag = o.tags?.[0] ?? "other";
      const responses = Object.entries(o.responses ?? {}).map(([status, r]) => {
        const [type, c] = Object.entries(r.content ?? {})[0] ?? [];
        return { status, description: r.description ?? "", ...(c?.schema ? { schema: c.schema } : {}), stream: type === "text/event-stream" };
      });
      const body = o.requestBody?.content?.["application/json"]?.schema;
      out.push({
        tag,
        tagTitle: titles[tag] ?? tag,
        method: m.toUpperCase() as Operation["method"],
        path,
        summary: o.summary ?? path,
        description: o.description ?? "",
        operationId: o.operationId ?? `${m}-${path}`,
        anchor: slugger.slug(o.operationId ?? `${m}-${path}`),
        params: o.parameters ?? [],
        ...(body ? { body } : {}),
        responses,
        access: access(m.toUpperCase(), path),
      });
    }
  }
  return (cached = out);
}

export function operationsFor(tag: string): Operation[] {
  return operations().filter((o) => o.tag === tag);
}

/** A short type label such as "string", "integer[]" or "LogEntry". */
export function typeLabel(s: Schema | undefined): string {
  if (!s) return "any";
  const name = refName(s);
  if (name) return name.replace(/Body$/, "");
  if (s.oneOf) return s.oneOf.map(typeLabel).join(" | ");
  const t = Array.isArray(s.type) ? s.type.filter((x) => x !== "null").join(" | ") : s.type;
  if (t === "array") return `${typeLabel(s.items)}[]`;
  if (t === "object" && s.additionalProperties && typeof s.additionalProperties === "object") return `map<string, ${typeLabel(s.additionalProperties)}>`;
  return (t ?? "any") + (s.format && s.format !== "int64" ? ` (${s.format})` : "");
}

/** A small example value for a schema, used by the request builder and response previews. */
export function example(s: Schema | undefined, depth = 0): unknown {
  const r = resolve(s);
  if (!r || depth > 4) return null;
  if (r.examples?.length) return r.examples[0];
  if (r.default !== undefined) return r.default;
  if (r.enum?.length) return r.enum[0];
  const t = Array.isArray(r.type) ? r.type.find((x) => x !== "null") : r.type;
  switch (t) {
    case "string":
      return r.format === "date-time" ? "2026-10-29T14:05:12Z" : "string";
    case "integer":
      return 0;
    case "number":
      return 0;
    case "boolean":
      return false;
    case "array":
      return [example(r.items, depth + 1)];
    case "object": {
      const o: Record<string, unknown> = {};
      for (const [k, v] of Object.entries(r.properties ?? {})) {
        if (k === "$schema") continue;
        o[k] = example(v, depth + 1);
      }
      return o;
    }
  }
  return null;
}
