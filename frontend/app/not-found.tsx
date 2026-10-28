import { Mark } from "@/components/logo";

export default function NotFound() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-2xl flex-col items-center justify-center px-6 text-center">
      <Mark className="size-12" id="nf" />
      <p className="kicker mt-6 text-coral-ink">Correction · Page 404</p>
      <h1 className="mt-3 font-display text-[3.2rem] leading-[0.95] sm:text-[4.5rem]">This page was never printed.</h1>
      <p className="mt-4 font-serif text-lg italic text-ink-2">An earlier edition may have linked here in error. The editors regret it — every container&apos;s history, however, is intact.</p>
      <a href="/" className="mt-8 bg-ink px-6 py-3 font-sans text-sm font-semibold text-paper shadow-[4px_4px_0_var(--color-coral)]">
        Back to the front page
      </a>
    </main>
  );
}
