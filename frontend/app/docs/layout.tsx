import type { Metadata } from "next";
import type { ReactNode } from "react";
import { DocsHeader } from "@/components/docs/header";
import { Crumb, Pager } from "@/components/docs/pager";
import { Sidebar } from "@/components/docs/sidebar";
import { Toc } from "@/components/docs/toc";

export const metadata: Metadata = {
  title: { default: "Docs", template: "%s · Tailbee docs" },
  description: "How to install, use, operate and script Tailbee, the self-hosted log intelligence platform for Docker.",
};

export default function DocsLayout({ children }: { children: ReactNode }) {
  return (
    <>
      <DocsHeader />
      <div className="mx-auto grid max-w-[90rem] grid-cols-1 px-4 sm:px-6 lg:grid-cols-[15.5rem_minmax(0,1fr)] xl:grid-cols-[15.5rem_minmax(0,1fr)_14rem]">
        <aside className="sticky top-16 hidden h-[calc(100dvh-4rem)] overflow-y-auto border-r border-line py-8 pr-4 [scrollbar-width:thin] lg:block">
          <Sidebar />
        </aside>
        <main className="min-w-0 py-10 lg:px-10 xl:px-14">
          <Crumb />
          <article id="docs-article" className="docs-prose mx-auto max-w-3xl">
            {children}
          </article>
          <div className="mx-auto max-w-3xl">
            <Pager />
          </div>
        </main>
        <aside className="sticky top-16 hidden h-[calc(100dvh-4rem)] overflow-y-auto py-10 xl:block">
          <Toc />
        </aside>
      </div>
    </>
  );
}
