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

const routeTree = rootRoute.addChildren([overviewRoute, logsRoute, exploreRoute]);

export const router = createRouter({ routeTree, defaultPreload: "intent", scrollRestoration: true });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
