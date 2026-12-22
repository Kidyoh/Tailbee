"use client";

import { Check, Copy } from "lucide-react";
import { useRef, useState } from "react";
import { INSTALL_SH } from "@/lib/site";

/** One click anywhere copies the install command. */
export function InstallCommand({ className }: { className?: string }) {
  const [state, setState] = useState<"" | "copied" | "failed">("");
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const copy = () => {
    const done = (s: "copied" | "failed") => {
      setState(s);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => setState(""), 2200);
    };
    if (!navigator.clipboard) return done("failed");
    navigator.clipboard.writeText(INSTALL_SH).then(
      () => done("copied"),
      () => done("failed"),
    );
  };
  return (
    <button
      onClick={copy}
      title={INSTALL_SH}
      className={`group flex h-14 items-center gap-3 overflow-hidden rounded-xl bg-honey pl-5 pr-4 text-left text-night transition-colors hover:bg-honey-2 active:translate-y-px ${className ?? ""}`}
    >
      <code className="min-w-0 flex-1 overflow-hidden whitespace-nowrap font-mono text-[13.5px] [mask-image:linear-gradient(90deg,#000_82%,transparent)]">{INSTALL_SH}</code>
      <span aria-live="polite" className="flex shrink-0 items-center gap-2 text-[14.5px] font-semibold">
        {state === "copied" ? <Check className="size-4" /> : <Copy className="size-4" />}
        {state === "copied" ? "Copied" : state === "failed" ? "Select it below" : "Copy"}
      </span>
    </button>
  );
}
