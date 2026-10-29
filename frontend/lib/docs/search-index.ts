import { readFileSync } from "node:fs";
import { join } from "node:path";
import GithubSlugger from "github-slugger";
import { ALL_PAGES } from "./nav";
import { operations } from "./openapi";

export interface SearchEntry {
  /** Page title. */
  page: string;
  /** Section heading within the page (empty for the page intro). */
  heading: string;
  href: string;
  text: string;
}

/** Turns MDX into plain text: drops imports, JSX tags, code fences and markdown syntax. */
function plain(md: string): string {
  return md
    .replace(/^(import|export)\s.*$/gm, "")
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/<\/?[A-Za-z][^>]*?>/g, " ")
    .replace(/\{[^{}]*\}/g, " ")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, " ")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/\|?\s*-{3,}\s*/g, " ")
    .replace(/[`*>|#]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/** One entry per page section, plus one per API operation. Heading ids match rehype-slug. */
export function buildSearchIndex(): SearchEntry[] {
  const out: SearchEntry[] = [];
  for (const p of ALL_PAGES) {
    if (!p.file?.endsWith(".mdx")) continue;
    const src = readFileSync(/* turbopackIgnore: true */ join(process.cwd(), p.file.replace(/^frontend\//, "")), "utf8");
    const slugger = new GithubSlugger();
    let heading = "";
    let id = "";
    let buf: string[] = [];
    const flush = () => {
      const text = plain(buf.join("\n"));
      if (text || heading) out.push({ page: p.title, heading, href: id ? `${p.href}#${id}` : p.href, text: text.slice(0, 600) });
      buf = [];
    };
    let inFence = false;
    for (const line of src.split("\n")) {
      if (line.startsWith("```")) inFence = !inFence;
      const m = !inFence && /^(#{1,4})\s+(.+)$/.exec(line);
      if (m) {
        const text = m[2]!.replace(/`|\*\*/g, "").trim();
        if (m[1] === "#") continue; // the page title
        flush();
        heading = text;
        id = slugger.slug(text);
        continue;
      }
      buf.push(line);
    }
    flush();
  }
  for (const op of operations()) {
    out.push({ page: op.tagTitle, heading: op.summary, href: `/docs/api/${op.tag}#${op.anchor}`, text: `${op.method} ${op.path} ${op.description}`.slice(0, 600) });
  }
  return out;
}
