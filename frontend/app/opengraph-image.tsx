import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { ImageResponse } from "next/og";

export const alt = "The Koozle Report — your logs, already investigated";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

const INK = "#17140f";
const PAPER = "#efe8da";
const CORAL = "#d9472b";

// A seismograph-like trace: calm, a spike, back to calm.
const TRACE = Array.from({ length: 120 }, (_, i) => {
  const x = i * 10;
  const spike = i > 70 && i < 92 ? Math.sin(((i - 70) / 22) * Math.PI) * 120 : 0;
  const y = 110 - spike - ((i * 37) % 11) - (i % 3) * 3;
  return `${i ? "L" : "M"}${x} ${y.toFixed(1)}`;
}).join(" ");

const FONTS = join(process.cwd(), "node_modules/@fontsource/instrument-serif/files");

export default async function OpenGraphImage() {
  const [regular, italic] = await Promise.all([
    readFile(join(FONTS, "instrument-serif-latin-400-normal.woff")),
    readFile(join(FONTS, "instrument-serif-latin-400-italic.woff")),
  ]);
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", flexDirection: "column", background: PAPER, color: INK, padding: "40px 64px", fontFamily: "Instrument Serif" }}>
        <div style={{ display: "flex", justifyContent: "space-between", fontSize: 18, letterSpacing: 3, textTransform: "uppercase", fontFamily: "sans-serif", color: "#5c5447" }}>
          <span>Late edition</span>
          <span>Free · 20 MB · Printed on your own server</span>
        </div>
        <div style={{ display: "flex", alignItems: "center", gap: 20, marginTop: 14, paddingBottom: 14, borderBottom: `2px solid ${INK}` }}>
          <svg width="64" height="64" viewBox="0 0 64 64">
            <rect width="64" height="64" rx="16" fill="#4f2fd8" />
            <rect x="14" y="13" width="6.5" height="38" rx="3.25" fill="#fff" />
            <rect x="38" y="13" width="13" height="5" rx="2.5" fill="#fff" />
            <rect x="32" y="21.25" width="19" height="5" rx="2.5" fill="#fff" />
            <rect x="25" y="29.5" width="12" height="5" rx="2.5" fill="#fff" />
            <circle cx="45.5" cy="32" r="4" fill="#ff7a59" />
            <rect x="32" y="37.75" width="19" height="5" rx="2.5" fill="#fff" />
            <rect x="38" y="46" width="13" height="5" rx="2.5" fill="#fff" />
          </svg>
          <span style={{ fontSize: 84, letterSpacing: -1 }}>The Koozle Report</span>
        </div>
        <div style={{ display: "flex", marginTop: 3, height: 2, background: INK }} />
        <div style={{ display: "flex", marginTop: 26, fontSize: 20, letterSpacing: 3, textTransform: "uppercase", fontFamily: "sans-serif", color: CORAL, fontWeight: 700 }}>
          Breaking · Filed automatically at 14:05 UTC
        </div>
        <div style={{ display: "flex", flexDirection: "column", marginTop: 18, fontSize: 104, lineHeight: 0.95, letterSpacing: -2 }}>
          <div style={{ display: "flex" }}>
            Your logs,&nbsp;<span style={{ color: CORAL, fontStyle: "italic" }}>already</span>
          </div>
          <span>investigated.</span>
        </div>
        <svg width="1072" height="110" viewBox="0 -40 1200 170" style={{ marginTop: 6 }}>
          <line x1="0" y1="40" x2="1200" y2="40" stroke={CORAL} strokeWidth="2" strokeDasharray="10 8" />
          <path d={TRACE} fill="none" stroke={INK} strokeWidth="3" />
          <ellipse cx="810" cy="10" rx="70" ry="40" fill="none" stroke={CORAL} strokeWidth="4" />
        </svg>
      </div>
    ),
    {
      ...size,
      fonts: [
        { name: "Instrument Serif", data: regular, style: "normal", weight: 400 },
        { name: "Instrument Serif", data: italic, style: "italic", weight: 400 },
      ],
    },
  );
}
