import { Mark } from "@/components/logo";

export default function NotFound() {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-4 px-6 text-center">
      <Mark className="size-12" id="nf" />
      <h1 className="text-2xl font-semibold tracking-tight">No log line here.</h1>
      <p className="text-fg-muted">This page doesn&apos;t exist — but every container&apos;s history does.</p>
      <a href="/" className="mt-2 rounded-xl bg-fg px-5 py-2.5 text-sm font-semibold text-ink">
        Back to Koozle
      </a>
    </main>
  );
}
