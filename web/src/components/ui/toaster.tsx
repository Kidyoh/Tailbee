import { useNavigate } from "@tanstack/react-router";
import { X } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { useToasts } from "@/lib/toast";
import { cn } from "@/lib/utils";

const TONE: Record<string, string> = {
  error: "bg-error",
  critical: "bg-critical",
  warn: "bg-warn",
  success: "bg-success",
  info: "bg-info",
};

/** Bottom-right stack of transient notifications (new incidents, test sends...). */
export function Toaster() {
  const toasts = useToasts((s) => s.toasts);
  const dismiss = useToasts((s) => s.dismiss);
  const navigate = useNavigate();
  return (
    <div aria-live="polite" className="pointer-events-none fixed bottom-4 right-4 z-50 flex w-[min(380px,calc(100vw-2rem))] flex-col gap-2">
      <AnimatePresence initial={false}>
        {toasts.map((t) => (
          <motion.div
            key={t.id}
            layout
            initial={{ opacity: 0, y: 12, scale: 0.98 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, x: 24, transition: { duration: 0.15 } }}
            transition={{ type: "spring", stiffness: 420, damping: 34 }}
            role="status"
            className={cn("surface pointer-events-auto relative flex overflow-hidden shadow-pop", t.href && "cursor-pointer hover:bg-surface-2")}
            onClick={() => {
              if (!t.href) return;
              void navigate({ to: t.href });
              dismiss(t.id);
            }}
          >
            <span className={cn("w-1 shrink-0", TONE[t.tone ?? "info"])} />
            <div className="min-w-0 flex-1 px-3 py-2.5">
              <div className="truncate text-sm font-medium">{t.title}</div>
              {t.description && <div className="mt-0.5 line-clamp-2 text-xs text-fg-muted">{t.description}</div>}
            </div>
            <button
              aria-label="Dismiss"
              className="m-1.5 self-start rounded-md p-1 text-fg-subtle hover:bg-surface-3 hover:text-fg"
              onClick={(e) => {
                e.stopPropagation();
                dismiss(t.id);
              }}
            >
              <X className="size-3.5" />
            </button>
          </motion.div>
        ))}
      </AnimatePresence>
    </div>
  );
}
