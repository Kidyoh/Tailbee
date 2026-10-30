import { create } from "zustand";
import { persist } from "zustand/middleware";

interface UIState {
  sidebarCollapsed: boolean;
  mobileNavOpen: boolean;
  paletteOpen: boolean;
  shortcutsOpen: boolean;
  /** Global host filter (null = all hosts); added to every query. */
  host: string | null;
  /** Entry shown in the context drawer. */
  contextEntryId: number | null;
  toggleSidebar: () => void;
  setMobileNav: (open: boolean) => void;
  setPalette: (open: boolean) => void;
  setShortcuts: (open: boolean) => void;
  setHost: (h: string | null) => void;
  openContext: (id: number | null) => void;
}

export const useUI = create<UIState>()(
  persist(
    (set) => ({
      sidebarCollapsed: false,
      mobileNavOpen: false,
      paletteOpen: false,
      shortcutsOpen: false,
      host: null,
      contextEntryId: null,
      toggleSidebar: () => set((s) => ({ sidebarCollapsed: !s.sidebarCollapsed })),
      setMobileNav: (mobileNavOpen) => set({ mobileNavOpen }),
      setPalette: (paletteOpen) => set({ paletteOpen }),
      setShortcuts: (shortcutsOpen) => set({ shortcutsOpen }),
      setHost: (host) => set({ host }),
      openContext: (contextEntryId) => set({ contextEntryId }),
    }),
    { name: "tailbee-ui", partialize: (s) => ({ sidebarCollapsed: s.sidebarCollapsed, host: s.host }) },
  ),
);

/** Prepends the global host filter to a query. */
export function withHost(q: string, host: string | null): string {
  return host ? `host:${host} ${q}`.trim() : q;
}

/** Event used by "/" to focus the active page's search box. */
export const FOCUS_SEARCH_EVENT = "tailbee:focus-search";
