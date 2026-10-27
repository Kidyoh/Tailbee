import { ImageResponse } from "next/og";

export const alt = "Koozle — container logs that explain themselves";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

const LINES: [string, string, string][] = [
  ["api", "ERR", "unhandled exception: assignment to entry in nil map"],
  ["gateway", "ERR", "POST /api/orders 500 12ms"],
  ["api", "INF", "request completed route=/api/cart 11ms"],
  ["worker", "WRN", "job slow job=capture_payment 1.2s"],
];
const LEVEL: Record<string, string> = { ERR: "#ff7a6b", WRN: "#f5c35b", INF: "#7fb5ff" };

export default function OpenGraphImage() {
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", background: "#0b0a12", color: "#f4f3fa", padding: 72, position: "relative" }}>
        <div
          style={{
            position: "absolute",
            top: -260,
            left: 260,
            width: 900,
            height: 600,
            borderRadius: 600,
            background: "radial-gradient(closest-side, rgba(99,63,230,0.55), rgba(11,10,18,0))",
          }}
        />
        <div style={{ display: "flex", flexDirection: "column", width: 600 }}>
          <div style={{ display: "flex", alignItems: "center", gap: 18 }}>
            <svg width="64" height="64" viewBox="0 0 64 64">
              <defs>
                <linearGradient id="g" x1="8" y1="4" x2="56" y2="60" gradientUnits="userSpaceOnUse">
                  <stop offset="0" stopColor="#8b6cff" />
                  <stop offset="1" stopColor="#4f2fd8" />
                </linearGradient>
              </defs>
              <rect width="64" height="64" rx="16" fill="url(#g)" />
              <rect x="14" y="13" width="6.5" height="38" rx="3.25" fill="#fff" />
              <rect x="38" y="13" width="13" height="5" rx="2.5" fill="#fff" />
              <rect x="32" y="21.25" width="19" height="5" rx="2.5" fill="#fff" />
              <rect x="25" y="29.5" width="12" height="5" rx="2.5" fill="#fff" />
              <circle cx="45.5" cy="32" r="4" fill="#ff7a59" />
              <rect x="32" y="37.75" width="19" height="5" rx="2.5" fill="#fff" />
              <rect x="38" y="46" width="13" height="5" rx="2.5" fill="#fff" />
            </svg>
            <span style={{ fontSize: 44, fontWeight: 700, letterSpacing: -1.5 }}>koozle</span>
          </div>
          <div style={{ marginTop: 56, fontSize: 64, fontWeight: 700, lineHeight: 1.05, letterSpacing: -2.5 }}>Container logs that explain themselves.</div>
          <div style={{ marginTop: 28, fontSize: 26, color: "#b6b3c8", lineHeight: 1.4 }}>
            Live tail, search, patterns, anomalies and alerts in one self-hosted binary.
          </div>
        </div>
        <div
          style={{
            marginLeft: 48,
            marginTop: 40,
            width: 440,
            display: "flex",
            flexDirection: "column",
            border: "1px solid #2e2a40",
            borderRadius: 20,
            background: "#13111d",
            padding: 24,
            gap: 14,
            fontSize: 17,
          }}
        >
          {LINES.map(([svc, lvl, msg], i) => (
            <div key={i} style={{ display: "flex", gap: 12 }}>
              <span style={{ color: LEVEL[lvl], fontWeight: 700 }}>{lvl}</span>
              <span style={{ color: "#c5c2d6", width: 80 }}>{svc}</span>
              <span style={{ color: "#8f8ba3", width: 230, overflow: "hidden", whiteSpace: "nowrap" }}>{msg}</span>
            </div>
          ))}
          <div style={{ display: "flex", flexDirection: "column", marginTop: 12, borderRadius: 14, background: "#1d1a2b", padding: 18, border: "1px solid #3a3550" }}>
            <span style={{ color: "#ff7a6b", fontSize: 15, fontWeight: 700 }}>INCIDENT · HIGH</span>
            <span style={{ marginTop: 8, fontSize: 21, fontWeight: 700 }}>Error spike in api</span>
            <span style={{ marginTop: 6, color: "#b6b3c8", fontSize: 16 }}>Started 2 min after deploy api:2.5.0-rc.3</span>
          </div>
        </div>
      </div>
    ),
    size,
  );
}
