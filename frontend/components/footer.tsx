import { DEMO_LINK, GITHUB_URL } from "@/lib/site";
import { LINKS } from "./links";
import { HoneyMark } from "./logo";

export function Footer() {
  return (
    <footer className="wrap flex flex-col gap-8 border-t border-paper/12 pb-10 pt-10 text-[14.5px] text-dust md:flex-row md:items-end md:justify-between">
      <div>
        <a href="#top" className="inline-flex items-center gap-2.5 text-paper" aria-label="Tailbee home">
          <HoneyMark className="size-7" />
          <span className="text-[19px] font-semibold tracking-[-0.02em]">tailbee</span>
        </a>
        <p className="mt-3">© {new Date().getFullYear()} Tailbee. Open source under AGPL-3.0. Examples on this page use demo data.</p>
      </div>
      <nav aria-label="Footer" className="flex flex-wrap gap-x-7 gap-y-2">
        {[...LINKS, { href: DEMO_LINK, label: "Live demo" }, { href: GITHUB_URL, label: "GitHub" }].map((l) => (
          <a key={l.href} href={l.href} className="hover:text-paper">
            {l.label}
          </a>
        ))}
      </nav>
    </footer>
  );
}
