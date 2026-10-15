import { useMemo } from "react";
import { cssColorToHex } from "@/lib/colors";
import { useIsDark } from "@/lib/theme";

export interface ChartTheme {
  dark: boolean;
  fg: string;
  fgMuted: string;
  fgSubtle: string;
  border: string;
  surface: string;
  surface3: string;
  accent: string;
  levels: Record<string, string>;
}

function token(name: string): string {
  return cssColorToHex(getComputedStyle(document.documentElement).getPropertyValue(name));
}

/** Chart colors read from the CSS design tokens, recomputed when the theme flips. */
export function useChartTheme(): ChartTheme {
  const dark = useIsDark();
  return useMemo(() => {
    // The theme class is applied in an effect; make sure tokens reflect the resolved theme.
    document.documentElement.classList.toggle("dark", dark);
    const error = token("--error");
    const debug = token("--debug");
    return {
      dark,
      fg: token("--fg"),
      fgMuted: token("--fg-muted"),
      fgSubtle: token("--fg-subtle"),
      border: token("--border"),
      surface: token("--surface-1"),
      surface3: token("--surface-3"),
      accent: token("--accent"),
      levels: {
        fatal: dark ? "#ff8a80" : "#a3001b",
        error,
        warn: token("--warn"),
        info: token("--info"),
        debug,
        trace: debug,
        unknown: token("--border-strong"),
      },
    };
  }, [dark]);
}

export const LEVEL_ORDER = ["fatal", "error", "warn", "info", "debug", "trace", "unknown"];
