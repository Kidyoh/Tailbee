import { ArrowLeft } from "lucide-react";
import { Scene } from "@/components/scene";

export default function NotFound() {
  return (
    <main className="p-2.5">
      <Scene glow className="h-[calc(100dvh-20px)] min-h-[520px] rounded-[28px]">
        <div className="relative z-10 mx-auto flex max-w-xl flex-col items-center px-5 pt-[18svh] text-center text-white [text-shadow:0_2px_0_rgb(18_70_160/0.25)]">
          <p className="rounded-full bg-white/90 px-3 py-1 font-mono text-[12.5px] text-ink [text-shadow:none]">404 · no such line</p>
          <h1 className="title mt-5 text-[clamp(2.6rem,7vw,4.5rem)]">This page wandered off.</h1>
          <p className="mt-4 text-[17px] text-white/95">Every container&apos;s history is still here, though.</p>
          <a href="/" className="mt-7 inline-flex items-center gap-2 rounded-full bg-yellow px-6 py-3 text-[15px] font-semibold text-ink [text-shadow:none] hover:bg-yellow-2">
            <ArrowLeft className="size-4" /> Back to Tailbee
          </a>
        </div>
      </Scene>
    </main>
  );
}
