import { useEffect, useSyncExternalStore } from "react";
import { create } from "zustand";

export type ThemePref = "system" | "dark" | "light";

const KEY = "tailbee-theme";
const media = typeof window !== "undefined" ? window.matchMedia("(prefers-color-scheme: dark)") : null;

function readPref(): ThemePref {
  try {
    const v = localStorage.getItem(KEY);
    return v === "dark" || v === "light" ? v : "system";
  } catch {
    return "system";
  }
}

export const useThemePref = create<{ pref: ThemePref; setPref: (p: ThemePref) => void }>((set) => ({
  pref: readPref(),
  setPref: (pref) => {
    try {
      localStorage.setItem(KEY, pref);
    } catch {
      /* storage unavailable */
    }
    set({ pref });
  },
}));

function systemDark(): boolean {
  return media?.matches ?? true;
}

function subscribeSystem(cb: () => void) {
  media?.addEventListener("change", cb);
  return () => media?.removeEventListener("change", cb);
}

/** Resolved theme; re-renders when the preference or the OS setting changes. */
export function useIsDark(): boolean {
  const pref = useThemePref((s) => s.pref);
  const sys = useSyncExternalStore(subscribeSystem, systemDark, () => true);
  return pref === "dark" || (pref === "system" && sys);
}

/** Applies the resolved theme class to <html>. Mount once. */
export function useApplyTheme() {
  const dark = useIsDark();
  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
  }, [dark]);
}

export function cycleTheme() {
  const { pref, setPref } = useThemePref.getState();
  const dark = pref === "dark" || (pref === "system" && systemDark());
  setPref(dark ? "light" : "dark");
}
