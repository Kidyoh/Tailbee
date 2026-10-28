"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";

/** A shell command with a copy button; the prompt glyph is not copied. */
export function CopyCommand({ command, className, label = "Copy command" }: { command: string; className?: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  const lines = command.split("\n");
  return (
    <div className={`relative rounded-xl bg-ink font-mono text-[12.5px] leading-6 text-[#e9e7f5] ${className ?? ""}`}>
      <pre className="overflow-x-auto px-4 py-3 pr-12">
        {lines.map((l, i) => (
          <span key={i} className="block">
            <span className="select-none text-yellow">{i === 0 ? "$ " : "  "}</span>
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
        className="absolute right-2 top-2 inline-flex size-8 items-center justify-center rounded-lg bg-ink text-[#b7b3cf] shadow-[-10px_0_10px_var(--color-ink)] hover:bg-white/10 hover:text-white"
      >
        {copied ? <Check className="size-4 text-[#8fe3a6]" /> : <Copy className="size-4" />}
      </button>
    </div>
  );
}
