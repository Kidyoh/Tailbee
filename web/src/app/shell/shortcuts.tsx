import { useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Kbd } from "@/components/ui/kbd";
import { cycleTheme } from "@/lib/theme";
import { FOCUS_SEARCH_EVENT, useUI } from "@/lib/ui-store";
import { isMac, isTypingTarget } from "@/lib/utils";

const SHORTCUTS: { keys: string[]; label: string }[] = [
  { keys: [isMac ? "⌘" : "Ctrl", "K"], label: "Command palette" },
  { keys: ["/"], label: "Focus search" },
  { keys: ["G", "O"], label: "Go to overview" },
  { keys: ["G", "L"], label: "Go to live logs" },
  { keys: ["G", "E"], label: "Go to explore" },
  { keys: ["G", "P"], label: "Go to patterns" },
  { keys: ["G", "A"], label: "Go to anomalies" },
  { keys: ["G", "R"], label: "Go to alert rules" },
  { keys: ["G", "H"], label: "Go to hosts" },
  { keys: ["["], label: "Toggle sidebar" },
  { keys: ["T"], label: "Toggle theme" },
  { keys: ["Space"], label: "Pause / resume live tail" },
  { keys: ["End"], label: "Jump to live" },
  { keys: ["?"], label: "Show this sheet" },
];

/** Global keyboard shortcuts, including two-key "g" sequences. */
export function useGlobalShortcuts() {
  const navigate = useNavigate();
  useEffect(() => {
    let pendingG = 0;
    const onKey = (e: KeyboardEvent) => {
      const ui = useUI.getState();
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        ui.setPalette(!ui.paletteOpen);
        return;
      }
      if (e.metaKey || e.ctrlKey || e.altKey || isTypingTarget(e.target) || ui.paletteOpen) return;
      if (document.querySelector("[role=dialog]")) return;
      const k = e.key;
      if (pendingG && Date.now() - pendingG < 1200) {
        pendingG = 0;
        const routes = { o: "/", l: "/logs", e: "/explore", p: "/patterns", a: "/anomalies", r: "/alerts", h: "/hosts" } as const;
        const to = routes[k as keyof typeof routes] ?? null;
        if (to) {
          e.preventDefault();
          void navigate({ to });
        }
        return;
      }
      if (k === "g") pendingG = Date.now();
      else if (k === "/") {
        e.preventDefault();
        window.dispatchEvent(new Event(FOCUS_SEARCH_EVENT));
      } else if (k === "?") ui.setShortcuts(true);
      else if (k === "[") ui.toggleSidebar();
      else if (k === "t") cycleTheme();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navigate]);
}

export function ShortcutSheet() {
  const open = useUI((s) => s.shortcutsOpen);
  const setOpen = useUI((s) => s.setShortcuts);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent title="Keyboard shortcuts" description="Tailbee is designed to be driven from the keyboard.">
        <ul className="grid gap-1 px-5 pb-5 pt-3">
          {SHORTCUTS.map((s) => (
            <li key={s.label} className="flex h-8 items-center justify-between border-b border-border/60 text-sm last:border-0">
              <span className="text-fg-muted">{s.label}</span>
              <span className="flex gap-1">
                {s.keys.map((k) => (
                  <Kbd key={k}>{k}</Kbd>
                ))}
              </span>
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
