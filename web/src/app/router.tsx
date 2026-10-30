import { createRootRoute, createRoute, createRouter, lazyRouteComponent } from "@tanstack/react-router";
import { OverviewPage } from "@/features/overview/overview-page";
import { AppShell } from "./shell/app-shell";

const rootRoute = createRootRoute({ component: AppShell });

const overviewRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: OverviewPage, // the landing page loads eagerly; other pages are split
});

export interface LogsSearch {
  /** comma-separated container names */
  c?: string;
  /** extra filter in query syntax */
  q?: string;
  split?: boolean;
}

const logsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/logs",
  validateSearch: (s: Record<string, unknown>): LogsSearch => ({
    ...(typeof s.c === "string" && s.c ? { c: s.c } : {}),
    ...(typeof s.q === "string" && s.q ? { q: s.q } : {}),
    ...(s.split === true || s.split === "true" ? { split: true } : {}),
  }),
  component: lazyRouteComponent(() => import("@/features/logs/live-logs-page"), "LiveLogsPage"),
});

export interface ExploreSearch {
  q?: string;
}

const exploreRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/explore",
  validateSearch: (s: Record<string, unknown>): ExploreSearch => (typeof s.q === "string" && s.q ? { q: s.q } : {}),
  component: lazyRouteComponent(() => import("@/features/explore/explore-page"), "ExplorePage"),
});

export interface PatternsSearch {
  q?: string;
  t?: number;
  view?: "treemap" | "sunburst" | "table";
  compare?: boolean;
}

const patternsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/patterns",
  validateSearch: (s: Record<string, unknown>): PatternsSearch => ({
    ...(typeof s.q === "string" && s.q ? { q: s.q } : {}),
    ...(typeof s.t === "number" || (typeof s.t === "string" && /^\d+$/.test(s.t)) ? { t: Number(s.t) } : {}),
    ...(s.view === "treemap" || s.view === "sunburst" || s.view === "table" ? { view: s.view } : {}),
    ...(s.compare === true || s.compare === "true" ? { compare: true } : {}),
  }),
  component: lazyRouteComponent(() => import("@/features/patterns/patterns-page"), "PatternsPage"),
});

export interface AnomaliesSearch {
  status?: "open" | "all";
  a?: number;
}

const anomaliesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/anomalies",
  validateSearch: (s: Record<string, unknown>): AnomaliesSearch => ({
    ...(s.status === "open" || s.status === "all" ? { status: s.status } : {}),
    ...(typeof s.a === "number" || (typeof s.a === "string" && /^\d+$/.test(s.a)) ? { a: Number(s.a) } : {}),
  }),
  component: lazyRouteComponent(() => import("@/features/anomalies/anomalies-page"), "AnomaliesPage"),
});

const incidentRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/incidents/$id",
  component: lazyRouteComponent(() => import("@/features/anomalies/incident-page"), "IncidentPage"),
});

export interface AlertsSearch {
  tab?: "rules" | "channels" | "history";
  /** Opens the rule builder prefilled with this query. */
  newQuery?: string;
  /** Opens the rule builder for an anomaly rule. */
  newAnomaly?: boolean;
}

const alertsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/alerts",
  validateSearch: (s: Record<string, unknown>): AlertsSearch => ({
    ...(s.tab === "rules" || s.tab === "channels" || s.tab === "history" ? { tab: s.tab } : {}),
    ...(typeof s.newQuery === "string" && s.newQuery ? { newQuery: s.newQuery } : {}),
    ...(s.newAnomaly === true || s.newAnomaly === "true" ? { newAnomaly: true } : {}),
  }),
  component: lazyRouteComponent(() => import("@/features/alerts/alerts-page"), "AlertsPage"),
});

export interface SettingsSearch {
  tab?: "account" | "tokens" | "users";
}

const settingsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/settings",
  validateSearch: (s: Record<string, unknown>): SettingsSearch => (s.tab === "account" || s.tab === "tokens" || s.tab === "users" ? { tab: s.tab } : {}),
  component: lazyRouteComponent(() => import("@/features/settings/settings-page"), "SettingsPage"),
});

const hostsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/hosts",
  component: lazyRouteComponent(() => import("@/features/hosts/hosts-page"), "HostsPage"),
});

const routeTree = rootRoute.addChildren([settingsRoute, hostsRoute, overviewRoute, logsRoute, exploreRoute, patternsRoute, anomaliesRoute, incidentRoute, alertsRoute]);

export const router = createRouter({ routeTree, defaultPreload: "intent", scrollRestoration: true });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
