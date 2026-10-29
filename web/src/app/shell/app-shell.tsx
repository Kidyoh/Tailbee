import * as D from "@radix-ui/react-dialog";
import { Outlet } from "@tanstack/react-router";
import { lazy, Suspense, useEffect, useState } from "react";
import { Toaster } from "@/components/ui/toaster";
import { AuthGate } from "@/features/auth/auth-gate";
import { LogContextDrawer } from "@/features/logs/context-drawer";
import { useLiveConnection } from "@/lib/live";
import { useApplyTheme } from "@/lib/theme";
import { useUI } from "@/lib/ui-store";
import { cn } from "@/lib/utils";
import { ShortcutSheet, useGlobalShortcuts } from "./shortcuts";

const CommandPalette = lazy(() => import("./command-palette").then((m) => ({ default: m.CommandPalette })));

/** Loads the command palette (and cmdk) the first time it is opened. */
function LazyPalette() {
  const open = useUI((s) => s.paletteOpen);
  const [wanted, setWanted] = useState(false);
  useEffect(() => {
    if (open) setWanted(true);
  }, [open]);
  return wanted ? (
    <Suspense fallback={null}>
      <CommandPalette />
    </Suspense>
  ) : null;
}
import { SidebarContent } from "./sidebar";
import { DemoBanner } from "./demo-banner";
import { TopBar } from "./top-bar";

export function AppShell() {
  useApplyTheme();
  return (
    <AuthGate>
      <Shell />
    </AuthGate>
  );
}

function Shell() {
  useLiveConnection();
  useGlobalShortcuts();
  const collapsed = useUI((s) => s.sidebarCollapsed);
  const mobileOpen = useUI((s) => s.mobileNavOpen);
  const setMobileOpen = useUI((s) => s.setMobileNav);

  return (
    <div className="flex h-full overflow-hidden">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-2 focus:top-2 focus:z-50 focus:rounded-md focus:bg-surface-1 focus:px-3 focus:py-2">
        Skip to content
      </a>
      <aside
        className={cn(
          "hidden shrink-0 border-r border-border bg-surface-1/60 transition-[width] duration-200 ease-(--ease-soft) md:block",
          collapsed ? "w-14" : "w-14 lg:w-60",
        )}
      >
        {/* below lg the sidebar is always icon-only */}
        <div className="hidden h-full lg:block">
          <SidebarContent collapsed={collapsed} />
        </div>
        <div className="h-full lg:hidden">
          <SidebarContent collapsed />
        </div>
      </aside>

      <D.Root open={mobileOpen} onOpenChange={setMobileOpen}>
        <D.Portal>
          <D.Overlay className="fixed inset-0 z-40 bg-black/40 md:hidden" />
          <D.Content aria-describedby={undefined} className="fixed inset-y-0 left-0 z-50 w-72 border-r border-border bg-surface-1 shadow-pop md:hidden">
            <D.Title className="sr-only">Navigation</D.Title>
            <SidebarContent collapsed={false} onNavigate={() => setMobileOpen(false)} />
          </D.Content>
        </D.Portal>
      </D.Root>

      <div className="flex min-w-0 flex-1 flex-col">
        <DemoBanner />
        <TopBar />
        <main id="main" className="min-h-0 flex-1 overflow-y-auto">
          <Suspense fallback={null}>
            <Outlet />
          </Suspense>
        </main>
      </div>

      <LazyPalette />
      <ShortcutSheet />
      <LogContextDrawer />
      <Toaster />
    </div>
  );
}
