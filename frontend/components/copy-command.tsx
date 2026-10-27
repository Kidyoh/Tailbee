"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";

/** A shell command with a copy button; the prompt glyph is not copied. */
export function CopyCommand({ command, className, label = "Copy command" }: { command: string; className?: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  const lines = command.split("\n");
  return (
    <div className={`group relative rounded-xl border border-line bg-ink-2/80 font-mono text-[13px] leading-6 backdrop-blur ${className ?? ""}`}>
      <pre className="overflow-x-auto px-4 py-3.5 pr-14 text-fg-muted">
        {lines.map((l, i) => (
          <span key={i} className="block">
            <span className="select-none text-violet-bright">{i === 0 ? "$ " : "  "}</span>
            <span className="text-fg">{i === 0 ? l : l.replace(/^ {2}/, "")}</span>
          </span>
        ))}
      </pre>
      <button
        type="button"
        aria-label={copied ? "Copied" : label}
        onClick={() => {
          void navigator.clipboard?.writeText(command);
          setCopied(true);
          setTimeout(() => setCopied(false), 1600);
        }}
        className="absolute right-2 top-2 inline-flex size-9 items-center justify-center rounded-lg bg-ink-2 text-fg-subtle shadow-[-12px_0_12px_var(--color-ink-2)] transition-colors hover:bg-ink-3 hover:text-fg"
      >
        {copied ? <Check className="size-4 text-ok" /> : <Copy className="size-4" />}
      </button>
    </div>
  );
}
