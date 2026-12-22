"use client";

// The opening: one outage, told by scrolling. The page is a normal document without
// JavaScript or WebGL; this only moves the wall of lines and fades the chapters.
import { useEffect, useRef, useState } from "react";
import { createField, type Field } from "./field";
import { Incident } from "./incident";
import { InstallCommand } from "./install-command";

const CHAPTERS = [
  { at: 0, time: "22:06", label: "Calm" },
  { at: 1.2, time: "22:07", label: "Deploy" },
  { at: 2.2, time: "22:08", label: "Outage" },
  { at: 3.2, time: "22:09", label: "Patterns" },
  { at: 4.2, time: "22:10", label: "Incident" },
];
const END = 4.6;
/** When each chapter's text fades in and out, on the same scale. */
const SPANS = [
  [-1, -1, 0.3, 0.65],
  [0.75, 1.0, 1.45, 1.7],
  [1.8, 2.05, 2.45, 2.7],
  [2.85, 3.05, 3.4, 3.65],
  [3.75, 4.05, 99, 99],
] as const;

const ramp = (a: number, b: number, x: number) => Math.min(1, Math.max(0, (x - a) / (b - a || 1)));

export function Film({ version }: { version?: string }) {
  const stage = useRef<HTMLElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const beats = useRef<(HTMLDivElement | null)[]>([]);
  const head = useRef<HTMLSpanElement>(null);
  const [active, setActive] = useState(0);

  useEffect(() => {
    const el = stage.current!;
    const calm = matchMedia("(prefers-reduced-motion: reduce)");
    let field: Field | null = null;
    let raf = 0;
    let last = 0;
    let shown = -1;
    let chapter = 0;
    let visible = true;
    let dead = false;
    let quality = 1;
    let slow = 0;
    const aim: [number, number] = [0, 0];
    const look: [number, number] = [0, 0];

    const target = () => {
      const r = el.getBoundingClientRect();
      return Math.min(1, Math.max(0, -r.top / Math.max(1, r.height - innerHeight))) * END;
    };

    const frame = (now: number) => {
      raf = 0;
      const dt = last ? Math.min(0.05, (now - last) / 1000) : 0;
      const gap = last ? now - last : 0;
      last = now;
      // Half a second of slow frames: draw fewer pixels. Long gaps are a paused page, not a slow one.
      slow = gap > 34 && gap < 1000 ? slow + gap : Math.max(0, slow - gap);
      if (slow > 500 && quality > 0.4) {
        slow = 0;
        quality *= 0.7;
        field?.resize(quality);
      }
      const want = target();
      // Ease towards the scroll position, so a mouse wheel doesn't move the film in steps.
      const p = shown < 0 || calm.matches ? want : Math.abs(want - shown) < 0.0005 ? want : shown + (want - shown) * (1 - Math.exp(-dt * 9));
      if (p !== shown) {
        SPANS.forEach(([a, b, c, d], i) => {
          const beat = beats.current[i];
          if (!beat) return;
          const o = Math.min(ramp(a, b, p), 1 - ramp(c, d, p));
          beat.style.opacity = o.toFixed(3);
          beat.style.transform = calm.matches ? "none" : `translateY(${((1 - ramp(a, b, p)) * 28 - ramp(c, d, p) * 28).toFixed(1)}px)`;
          beat.style.visibility = o < 0.02 ? "hidden" : "visible";
        });
        if (head.current) head.current.style.transform = `scaleX(${(p / END).toFixed(4)})`;
        const now = CHAPTERS.reduce((n, c, i) => (p >= c.at - 0.4 ? i : n), 0);
        if (now !== chapter) setActive((chapter = now));
      }
      shown = p;
      look[0] += (aim[0] - look[0]) * Math.min(1, dt * 3);
      look[1] += (aim[1] - look[1]) * Math.min(1, dt * 3);
      field?.draw(p, calm.matches ? 0 : dt, look);
      if (visible && !document.hidden && !calm.matches) raf = requestAnimationFrame(frame);
    };
    const wake = () => {
      if (!raf && !dead) {
        last = 0;
        raf = requestAnimationFrame(frame);
      }
    };
    const point = (e: PointerEvent) => {
      if (e.pointerType !== "mouse" || calm.matches) return;
      aim[0] = (e.clientX / innerWidth) * 2 - 1;
      aim[1] = 1 - (e.clientY / innerHeight) * 2;
    };
    const resize = () => {
      field?.resize(quality);
      wake();
    };

    const seen = new IntersectionObserver(([e]) => {
      visible = e!.isIntersecting;
      if (visible) wake();
    });
    seen.observe(el);
    addEventListener("scroll", wake, { passive: true });
    addEventListener("resize", resize);
    addEventListener("pointermove", point, { passive: true });
    document.addEventListener("visibilitychange", wake);
    calm.addEventListener("change", wake);

    // The text is drawn into a texture once, so its font has to be there first.
    const mono = getComputedStyle(canvas.current!).fontFamily;
    void document.fonts
      .load(`500 26px ${mono}`)
      .catch(() => {})
      .then(() => {
        if (dead || !canvas.current) return;
        field = createField(canvas.current, mono);
        if (field) canvas.current.style.opacity = "1";
        wake();
      });
    wake();
    return () => {
      dead = true;
      cancelAnimationFrame(raf);
      seen.disconnect();
      removeEventListener("scroll", wake);
      removeEventListener("resize", resize);
      removeEventListener("pointermove", point);
      document.removeEventListener("visibilitychange", wake);
      calm.removeEventListener("change", wake);
      field?.destroy();
    };
  }, []);

  const go = (at: number) => {
    const el = stage.current!;
    const top = el.getBoundingClientRect().top + scrollY;
    scrollTo({ top: top + (at / END) * (el.offsetHeight - innerHeight), behavior: "smooth" });
  };
  const beat = (i: number) => ({
    ref: (n: HTMLDivElement | null) => {
      beats.current[i] = n;
    },
    style: i ? { opacity: 0, visibility: "hidden" as const } : undefined,
  });

  return (
    <section ref={stage} aria-label="How Tailbee explains an outage" className="relative h-[520svh]">
      <div className="sticky top-0 h-svh overflow-hidden">
        <canvas ref={canvas} aria-hidden className="absolute inset-0 size-full font-mono opacity-0 transition-opacity duration-1000" />
        <div aria-hidden className="film-shade absolute inset-0" />

        <div {...beat(0)} className="film-beat bottom-[15svh]">
          <h1 className="display text-[clamp(2.7rem,7.4vw,7.2rem)]">
            Know why it broke.
            <br />
            Before anyone asks.
          </h1>
          <p className="mt-6 max-w-[34rem] text-[clamp(1.05rem,1.3vw,1.25rem)] leading-relaxed text-dust">
            Tailbee watches the logs of everything you run and turns an outage into one short story. Free, open source, on your own machine.
          </p>
          <div className="mt-8 flex max-w-2xl flex-col gap-4 sm:flex-row sm:items-center">
            <InstallCommand className="min-w-0 shrink-0 sm:flex-1" />
            <a href="/demo" className="shrink-0 px-1 text-[15px] font-medium text-paper underline decoration-honey/50 underline-offset-[6px] hover:decoration-honey">
              Open the live demo
            </a>
          </div>
          {version && <p className="mt-3 text-[13.5px] text-dust">Version {version} for Linux and macOS</p>}
        </div>

        <div {...beat(1)} className="film-beat bottom-[17svh]">
          <h2 className="display max-w-[11ch] text-[clamp(2.4rem,5.6vw,5.4rem)]">A deploy goes out.</h2>
          <p className="film-text">Version 2.4.12 of the api. One line among thousands, and it scrolls away.</p>
        </div>

        <div {...beat(2)} className="film-beat bottom-[17svh]">
          <h2 className="display max-w-[12ch] text-[clamp(2.4rem,5.6vw,5.4rem)]">A minute later, everything is red.</h2>
          <p className="film-text">The gateway times out. The database turns clients away. Five services shout at once, and the line that explains it is buried.</p>
        </div>

        <div {...beat(3)} className="film-beat top-[13svh] sm:bottom-[17svh] sm:top-auto">
          <h2 className="display max-w-[11ch] text-[clamp(2.2rem,5vw,4.8rem)]">Tailbee was counting.</h2>
          <p className="film-text sm:max-w-[24rem]">It learns how often each kind of line is normal. So a wall of red folds into the few patterns that shouldn’t be there.</p>
        </div>

        <div {...beat(4)} className="film-beat inset-y-0 grid content-center gap-8 lg:grid-cols-[0.85fr_1fr] lg:items-center lg:gap-16">
          <div>
            <h2 className="display max-w-[12ch] text-[clamp(2.1rem,4.6vw,4.6rem)]">Eighteen alarms. One incident.</h2>
            <p className="film-text max-lg:hidden">Everything that went wrong together, in order, with the deploy that came first at the top. Have it sent to Slack, Teams or your inbox.</p>
          </div>
          <Incident />
        </div>

        <nav aria-label="Chapters of the outage" className="absolute inset-x-0 bottom-0 mx-auto max-w-[88rem] px-5 pb-5 sm:px-10">
          <div className="relative h-px bg-paper/15">
            <span ref={head} className="absolute inset-0 origin-left scale-x-0 bg-honey" />
          </div>
          <ol className="flex justify-between pt-1">
            {CHAPTERS.map((c, i) => (
              <li key={c.time}>
                <button
                  onClick={() => go(c.at)}
                  aria-current={active === i ? "step" : undefined}
                  className={`py-2 text-left font-mono text-[12.5px] tabular-nums transition-colors hover:text-paper ${active === i ? "text-honey" : "text-dust"}`}
                >
                  {c.time}
                  <span className="ml-2 hidden font-sans sm:inline">{c.label}</span>
                </button>
              </li>
            ))}
          </ol>
        </nav>
      </div>
    </section>
  );
}
