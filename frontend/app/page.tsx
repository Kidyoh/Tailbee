import { Compare } from "@/components/compare";
import { Faq } from "@/components/faq";
import { Features } from "@/components/features";
import { Cta, Footer } from "@/components/footer";
import { Hero } from "@/components/hero";
import { How } from "@/components/how";
import { Install } from "@/components/install";
import { Nav } from "@/components/nav";
import { SectionHeader } from "@/components/section";
import { Showcase } from "@/components/showcase";
import { Stats } from "@/components/stats";
import { getLatestRelease } from "@/lib/releases";

export const revalidate = 3600;

export default async function Home() {
  const release = await getLatestRelease();
  return (
    <>
      <Nav />
      <main>
        <Hero version={release?.version ?? null} />
        <Stats />
        <Features />
        <section id="product" className="mx-auto max-w-6xl px-4 py-12 sm:px-6">
          <SectionHeader eyebrow="The product" title="Built to be looked at during an incident." center>
            Dense where it matters, calm everywhere else. Dark and light themes, keyboard-first, and fast on a phone.
          </SectionHeader>
          <div className="mt-12">
            <Showcase />
          </div>
        </section>
        <How />
        <Compare />
        <section id="install" className="mx-auto grid max-w-6xl grid-cols-1 gap-12 px-4 py-28 sm:px-6 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
          <SectionHeader eyebrow="Install" title="Running in under a minute.">
            Docker, Compose or a single binary. Koozle discovers every container on the host by itself — there is nothing to configure before the
            first log line appears.
          </SectionHeader>
          <Install release={release} />
        </section>
        <Faq />
        <Cta />
      </main>
      <Footer />
    </>
  );
}
