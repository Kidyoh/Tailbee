import { BackPage } from "@/components/back-page";
import { Chronicle } from "@/components/chronicle";
import { Classifieds } from "@/components/classifieds";
import { FrontPage } from "@/components/front-page";
import { Inside } from "@/components/inside";
import { Letters } from "@/components/letters";
import { Masthead } from "@/components/masthead";
import { Plates } from "@/components/plates";
import { Ratings } from "@/components/ratings";
import { getLatestRelease } from "@/lib/releases";

export const revalidate = 3600;

export default async function Home() {
  const release = await getLatestRelease();
  return (
    <>
      <Masthead version={release?.version ?? null} />
      <main>
        <FrontPage />
        <Inside />
        <Plates />
        <Chronicle />
        <Ratings />
        <Classifieds release={release} />
        <Letters />
        <BackPage />
      </main>
    </>
  );
}
