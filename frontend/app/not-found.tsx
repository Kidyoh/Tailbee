import { HoneyMark } from "@/components/logo";

export default function NotFound() {
  return (
    <main className="home flex min-h-svh flex-col">
      <div className="wrap w-full py-5">
        <a href="/" className="inline-flex items-center gap-2.5" aria-label="Tailbee home">
          <HoneyMark className="size-8" />
          <span className="text-[21px] font-semibold tracking-[-0.02em]">tailbee</span>
        </a>
      </div>
      <div className="wrap mb-[15svh] mt-auto w-full">
        <p className="font-mono text-[15px] text-ember">GET this page 404</p>
        <h1 className="display mt-5 text-[clamp(2.7rem,7.4vw,7.2rem)]">Nothing logged here.</h1>
        <p className="mt-6 text-[18px] text-dust">The address is wrong, or the page has moved.</p>
        <p className="mt-8 flex flex-wrap gap-x-8 gap-y-3 text-[16px] font-medium">
          <a href="/" className="underline decoration-honey/50 underline-offset-[6px] hover:decoration-honey">Go to the home page</a>
          <a href="/docs" className="underline decoration-honey/50 underline-offset-[6px] hover:decoration-honey">Read the docs</a>
        </p>
      </div>
    </main>
  );
}
