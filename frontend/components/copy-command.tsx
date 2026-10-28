"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";

/** A shell command in an inked box with a copy button; the prompt glyph is not copied. */
export function CopyCommand({ command, className, label = "Copy command" }: { command: string; className?: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  const lines = command.split("\n");
  return (
    <div className={`relative border border-ink bg-paper-2 font-mono text-[12.5px] leading-6 shadow-[4px_4px_0_var(--color-ink)] ${className ?? ""}`}>
      <pre className="overflow-x-auto px-4 py-3 pr-12">
        {lines.map((l, i) => (
          <span key={i} className="block">
            <span className="select-none text-coral-ink">{i === 0 ? "$ " : "  "}</span>
            <span>{i === 0 ? l : l.replace(/^ {2}/, "")}</span>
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
        className="absolute right-1.5 top-1.5 inline-flex size-8 items-center justify-center bg-paper-2 text-ink-muted shadow-[-10px_0_10px_var(--color-paper-2)] hover:text-ink"
      >
        {copied ? <Check className="size-4 text-ok" /> : <Copy className="size-4" />}
      </button>
    </div>
  );
}
