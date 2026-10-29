import { create } from "zustand";
import { persist } from "zustand/middleware";
import type { Highlight } from "@/components/log/message";

export interface HighlightRule {
  id: string;
  pattern: string;
  hue: number;
  enabled: boolean;
}

export const RULE_HUES = [290, 75, 160, 25, 240, 330];

interface RulesState {
  rules: HighlightRule[];
  add: (pattern: string, hue: number) => void;
  remove: (id: string) => void;
  toggle: (id: string) => void;
}

export const useHighlightRules = create<RulesState>()(
  persist(
    (set) => ({
      rules: [],
      add: (pattern, hue) => set((s) => ({ rules: [...s.rules, { id: crypto.randomUUID(), pattern, hue, enabled: true }] })),
      remove: (id) => set((s) => ({ rules: s.rules.filter((r) => r.id !== id) })),
      toggle: (id) => set((s) => ({ rules: s.rules.map((r) => (r.id === id ? { ...r, enabled: !r.enabled } : r)) })),
    }),
    { name: "tailbee-highlight-rules" },
  ),
);

export function compileRule(pattern: string): RegExp | null {
  try {
    return new RegExp(pattern, "gi");
  } catch {
    return null;
  }
}

export function useCompiledHighlights(): Highlight[] {
  const rules = useHighlightRules((s) => s.rules);
  const out: Highlight[] = [];
  for (const r of rules) {
    if (!r.enabled) continue;
    const re = compileRule(r.pattern);
    if (re) out.push({ re, color: `oklch(0.72 0.16 ${r.hue})` });
  }
  return out;
}
