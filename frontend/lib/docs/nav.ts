/** Docs navigation: the sidebar, prev/next links and the search index all follow this order. */
export interface DocPage {
  href: string;
  title: string;
  /** Source file for "Edit this page", relative to the repo root. */
  file?: string;
}

export interface DocSection {
  title: string;
  pages: DocPage[];
}

const mdx = (slug: string) => `frontend/app/docs/${slug ? `${slug}/` : ""}page.mdx`;
const page = (slug: string, title: string): DocPage => ({ href: `/docs${slug ? `/${slug}` : ""}`, title, file: mdx(slug) });

/** API reference pages, one per OpenAPI tag (see app/docs/api/[tag]). */
export const API_TAGS: { tag: string; title: string; blurb: string }[] = [
  { tag: "logs", title: "Logs & search", blurb: "Search stored lines, histograms, fields and context." },
  { tag: "stream", title: "Live streams", blurb: "Server-Sent Events for the live tail and live metrics." },
  { tag: "patterns", title: "Patterns", blurb: "Log templates, their trends, and window comparisons." },
  { tag: "anomalies", title: "Anomalies & incidents", blurb: "Anomalies, incidents and container events." },
  { tag: "alerts", title: "Alerts", blurb: "Rules, channels, history and rule previews." },
  { tag: "containers", title: "Containers", blurb: "Every container Tailbee knows about." },
  { tag: "hosts", title: "Hosts", blurb: "Hosts sending logs, join tokens, and revoking a host." },
  { tag: "overview", title: "Overview", blurb: "The numbers behind the overview page." },
  { tag: "searches", title: "Saved searches", blurb: "Save and list searches." },
  { tag: "auth", title: "Authentication", blurb: "Sign-in, sessions, setup and API tokens." },
  { tag: "users", title: "Users", blurb: "Accounts and roles (admin only)." },
  { tag: "system", title: "System", blurb: "Server info and demo mode." },
];

export const DOCS: DocSection[] = [
  {
    title: "Getting started",
    pages: [page("", "Introduction"), page("quickstart", "Quickstart"), page("run", "Your own apps"), page("setup", "One-command setup"), page("demo", "Demo mode"), page("upgrading", "Upgrading & uninstalling")],
  },
  {
    title: "Using Tailbee",
    pages: [
      page("overview", "The overview"),
      page("live-logs", "Live logs"),
      page("search", "Search & query language"),
      page("patterns", "Patterns"),
      page("anomalies", "Anomalies & incidents"),
      page("alerts", "Alerts"),
      page("keyboard", "Keyboard shortcuts"),
    ],
  },
  {
    title: "Sources",
    pages: [page("fleet", "Multiple hosts"), page("kubernetes", "Kubernetes"), page("vercel", "Vercel")],
  },
  {
    title: "Operating Tailbee",
    pages: [
      page("configuration", "Configuration"),
      page("retention", "Retention & disk"),
      page("security", "Security & accounts"),
      page("reverse-proxy", "Reverse proxies & HTTPS"),
      page("backups", "Backups & data"),
      page("monitoring", "Monitoring Tailbee"),
      page("cli", "Command line"),
      page("troubleshooting", "Troubleshooting"),
    ],
  },
  {
    title: "API",
    pages: [
      page("api", "API overview"),
      page("api/streaming", "Streaming guide"),
      ...API_TAGS.map((t) => ({ href: `/docs/api/${t.tag}`, title: t.title, file: "api/openapi.json" })),
    ],
  },
];

export const ALL_PAGES: DocPage[] = DOCS.flatMap((s) => s.pages);

export function findPage(href: string): { page: DocPage; section: DocSection; index: number } | null {
  const clean = href.replace(/\/$/, "") || "/docs";
  const index = ALL_PAGES.findIndex((p) => p.href === clean);
  if (index < 0) return null;
  const page = ALL_PAGES[index]!;
  const section = DOCS.find((s) => s.pages.includes(page))!;
  return { page, section, index };
}
