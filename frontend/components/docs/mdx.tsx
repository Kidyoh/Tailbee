import { AlertTriangle, ArrowRight, Info, Lightbulb, Link2, OctagonAlert } from "lucide-react";
import type { MDXComponents } from "mdx/types";
import Image from "next/image";
import Link from "next/link";
import type { ComponentProps, ReactNode } from "react";
import { Scene } from "../scene";
import { Pre } from "./code";
import { Tab, Tabs } from "./tabs";
import { Architecture } from "./widgets/architecture";
import { ConfigBuilder } from "./widgets/config-builder";
import { DemoClock } from "./widgets/demo-clock";
import { DiskCalculator } from "./widgets/disk-calculator";
import { EnvTable } from "./widgets/env-table";
import { QueryPlayground } from "./widgets/query-playground";
import { Shortcuts } from "./widgets/shortcuts";
import { SpikeSimulator } from "./widgets/spike-simulator";
import { WebhookVerifier } from "./widgets/webhook-verifier";

function anchor(Tag: "h2" | "h3" | "h4") {
  function H({ id, children, ...rest }: ComponentProps<"h2">) {
    return (
      <Tag id={id} className="group relative" {...rest}>
        {children}
        {id && (
          <a href={`#${id}`} data-plain aria-label="Link to this section" className="ml-2 inline-flex align-middle text-muted opacity-0 transition-opacity hover:text-violet-ink group-hover:opacity-100">
            <Link2 className="size-4" />
          </a>
        )}
      </Tag>
    );
  }
  H.displayName = Tag;
  return H;
}

function A({ href = "", children, ...rest }: ComponentProps<"a">) {
  if (href.startsWith("/") || href.startsWith("#")) {
    return (
      <Link href={href} {...rest}>
        {children}
      </Link>
    );
  }
  return (
    <a href={href} target="_blank" rel="noreferrer" {...rest}>
      {children}
    </a>
  );
}

const CALLOUT = {
  note: { Icon: Info, cls: "border-[#cfe1fb] bg-sky", icon: "text-sky-ink", label: "Note" },
  tip: { Icon: Lightbulb, cls: "border-[#cfe9d6] bg-mint", icon: "text-mint-ink", label: "Tip" },
  warning: { Icon: AlertTriangle, cls: "border-[#f3dd8a] bg-yellow-soft", icon: "text-[#8a6400]", label: "Heads up" },
  danger: { Icon: OctagonAlert, cls: "border-[#ffc9b8] bg-peach", icon: "text-coral-ink", label: "Careful" },
};

export function Callout({ type = "note", title, children }: { type?: keyof typeof CALLOUT; title?: string; children: ReactNode }) {
  const c = CALLOUT[type];
  return (
    <aside className={`my-6 flex gap-3 rounded-2xl border px-4 py-3.5 text-[15px] leading-relaxed ${c.cls}`}>
      <c.Icon className={`mt-1 size-[18px] shrink-0 ${c.icon}`} />
      <div className="min-w-0 [&>p:first-child]:mt-0 [&>p:last-child]:mb-0 [&>p]:my-2">
        <p className="!mb-1 !mt-0 font-semibold text-ink">{title ?? c.label}</p>
        {children}
      </div>
    </aside>
  );
}

export function Steps({ children }: { children: ReactNode }) {
  return <ol className="docs-steps relative my-8 !list-none !pl-0 [counter-reset:step]">{children}</ol>;
}

export function Step({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <li className="relative !my-0 border-l border-line pb-8 !pl-8 last:border-transparent last:pb-2 [counter-increment:step]">
      <span className="absolute -left-[15px] top-0 flex size-[30px] items-center justify-center rounded-full border border-line bg-yellow text-[13px] font-semibold text-ink before:content-[counter(step)]" />
      <p className="!mt-0.5 !mb-2 text-[16.5px] font-semibold text-ink">{title}</p>
      <div className="[&>*:first-child]:mt-0">{children}</div>
    </li>
  );
}

export function Cards({ children, cols = 2 }: { children: ReactNode; cols?: 2 | 3 }) {
  return <div className={`not-prose my-6 grid grid-cols-1 gap-3 ${cols === 3 ? "sm:grid-cols-3" : "sm:grid-cols-2"}`}>{children}</div>;
}

const TINTS = { mint: "bg-mint", yellow: "bg-yellow-soft", sky: "bg-sky", lilac: "bg-lilac", peach: "bg-peach", white: "bg-white" };

export function Card({ href, title, children, tint = "white", icon }: { href: string; title: string; children?: ReactNode; tint?: keyof typeof TINTS; icon?: ReactNode }) {
  return (
    <Link href={href} data-plain className={`group flex flex-col rounded-2xl border border-line p-4 no-underline transition-shadow hover:shadow-[0_10px_30px_rgb(25_21_54/0.08)] ${TINTS[tint]}`}>
      <span className="flex items-center gap-2 text-[15.5px] font-semibold text-ink">
        {icon}
        {title}
        <ArrowRight className="ml-auto size-4 text-muted transition-transform group-hover:translate-x-0.5" />
      </span>
      {children && <span className="mt-1 text-[14px] leading-relaxed text-muted">{children}</span>}
    </Link>
  );
}

export function Kbd({ children }: { children: ReactNode }) {
  return (
    <kbd className="inline-flex min-w-[1.6em] items-center justify-center rounded-md border border-line border-b-[2px] bg-white px-1.5 font-mono text-[0.8em] font-semibold text-ink">
      {children}
    </kbd>
  );
}

const METHOD = { GET: "bg-mint text-mint-ink", POST: "bg-sky text-sky-ink", PUT: "bg-yellow-soft text-[#7a5800]", PATCH: "bg-lilac text-violet-ink", DELETE: "bg-peach text-coral-ink" };

export function Method({ m }: { m: keyof typeof METHOD }) {
  return <span className={`inline-block rounded-md px-1.5 py-0.5 font-mono text-[11px] font-bold tracking-wide ${METHOD[m]}`}>{m}</span>;
}

/** Inline endpoint reference: <Endpoint method="GET" path="/api/v1/logs/search" />. */
export function Endpoint({ method, path }: { method: keyof typeof METHOD; path: string }) {
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5 align-middle">
      <Method m={method} />
      <code>{path}</code>
    </span>
  );
}

export function Screenshot({ src, alt, caption }: { src: string; alt: string; caption?: ReactNode }) {
  return (
    <figure className="not-prose my-7 rounded-2xl bg-lilac p-2 sm:p-3">
      <div className="relative aspect-[16/10] overflow-hidden rounded-xl border border-[#d9d2ff] bg-white shadow-[0_16px_40px_rgb(74_47_214/0.12)]">
        <Image src={src} alt={alt} fill sizes="(min-width: 1024px) 760px, 100vw" className="object-cover object-top" />
      </div>
      {caption && <figcaption className="mt-2.5 px-1 text-center text-[13.5px] text-muted">{caption}</figcaption>}
    </figure>
  );
}

/** The pixel meadow as a page banner, with a title over the sky. */
export function DocsHero({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="not-prose -mx-1 mb-10">
      <Scene glow creatures className="h-[280px] rounded-3xl sm:h-[320px]">
        <div className="relative z-10 flex h-full flex-col items-center px-5 pt-9 text-center text-white [text-shadow:0_2px_0_rgb(18_70_160/0.25)] sm:pt-11">
          <h1 className="title text-[clamp(2rem,5vw,3.2rem)]">{title}</h1>
          {children && <p className="mt-3 max-w-lg rounded-2xl bg-white/90 px-4 py-2 text-[15px] font-medium text-ink shadow-sm [text-shadow:none]">{children}</p>}
        </div>
      </Scene>
    </div>
  );
}

function Table(props: ComponentProps<"table">) {
  return (
    <div className="docs-table">
      <table {...props} />
    </div>
  );
}

export const docsComponents: MDXComponents = {
  table: Table,
  h2: anchor("h2"),
  h3: anchor("h3"),
  h4: anchor("h4"),
  a: A,
  pre: Pre,
  Callout,
  Steps,
  Step,
  Cards,
  Card,
  Tabs,
  Tab,
  Kbd,
  Endpoint,
  Method,
  Screenshot,
  DocsHero,
  Architecture,
  ConfigBuilder,
  DemoClock,
  DiskCalculator,
  EnvTable,
  QueryPlayground,
  Shortcuts,
  SpikeSimulator,
  WebhookVerifier,
};
