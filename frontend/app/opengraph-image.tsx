import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { ImageResponse } from "next/og";

export const alt = "Tailbee: know why it broke, before anyone asks";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

const LINES = ["gateway upstream timed out (110)", "api upstream timeout after 5000ms", "db FATAL: sorry, too many clients", "worker killed: memory limit 512MiB", "cache connection reset by peer"];

export default async function OpenGraphImage() {
  const semibold = await readFile(join(process.cwd(), "node_modules/@fontsource/dm-sans/files/dm-sans-latin-600-normal.woff"));
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", position: "relative", background: "#0d0a07", color: "#f6ecdb", fontFamily: "DM Sans" }}>
        <div style={{ position: "absolute", top: -30, left: 560, display: "flex", flexDirection: "column", transform: "rotate(-7deg)" }}>
          {Array.from({ length: 19 }, (_, i) => (
            <span key={i} style={{ fontSize: 27, lineHeight: 1.45, whiteSpace: "nowrap", color: i === 5 ? "#ffc23d" : "#ff6a4d", opacity: i === 5 ? 1 : 0.16 + ((i * 7) % 5) * 0.09 }}>
              {i === 5 ? "22:07:05  deploy  api redeployed with 2.4.12" : `22:08:${10 + i}  ${LINES[i % LINES.length]}`}
            </span>
          ))}
        </div>
        <div style={{ position: "absolute", inset: 0, display: "flex", background: "linear-gradient(90deg, #0d0a07 38%, rgba(13,10,7,0) 88%)" }} />
        <div style={{ display: "flex", flexDirection: "column", justifyContent: "space-between", padding: "64px 72px", width: "100%" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 16 }}>
            <svg width="56" height="54" viewBox="8 9 48 46" fill="#ffc23d">
              <ellipse cx="23.5" cy="18.5" rx="7.5" ry="6" fillOpacity="0.5" transform="rotate(-24 23.5 18.5)" />
              <ellipse cx="40.5" cy="18.5" rx="7.5" ry="6" fillOpacity="0.5" transform="rotate(24 40.5 18.5)" />
              <rect x="13" y="27" width="38" height="6" rx="3" />
              <rect x="17" y="36.5" width="26" height="6" rx="3" />
              <circle cx="48.5" cy="39.5" r="4" fill="#ff6a4d" />
              <rect x="22" y="46" width="20" height="6" rx="3" />
            </svg>
            <span style={{ fontSize: 42, letterSpacing: -1.5 }}>tailbee</span>
          </div>
          <div style={{ display: "flex", flexDirection: "column" }}>
            <div style={{ display: "flex", flexDirection: "column", fontSize: 100, lineHeight: 1, letterSpacing: -5 }}>
              <span>Know why it broke.</span>
              <span>Before anyone asks.</span>
            </div>
            <span style={{ marginTop: 28, fontSize: 30, color: "#cdbfa9" }}>Free, open source, on your own machine</span>
          </div>
        </div>
      </div>
    ),
    { ...size, fonts: [{ name: "DM Sans", data: semibold, style: "normal", weight: 600 }] },
  );
}
