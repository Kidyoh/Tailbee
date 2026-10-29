import { Alerts } from "@/components/alerts";
import { Board } from "@/components/board";
import { Calculator } from "@/components/calculator";
import { Faq } from "@/components/faq";
import { Features } from "@/components/features";
import { Cta, Footer } from "@/components/footer";
import { Hero, Strip } from "@/components/hero";
import { How } from "@/components/how";
import { Install } from "@/components/install";
import { Product } from "@/components/product";
import { getLatestRelease } from "@/lib/releases";

export const revalidate = 3600;
export const metadata = { alternates: { canonical: "/" } };

export default async function Home() {
  const release = await getLatestRelease();
  return (
    <>
      <Hero version={release?.version ?? null} />
      <main>
        <Strip />
        <Board />
        <Features />
        <How />
        <Product />
        <Alerts />
        <Calculator />
        <Install release={release} />
        <Faq />
        <Cta />
      </main>
      <Footer />
    </>
  );
}
