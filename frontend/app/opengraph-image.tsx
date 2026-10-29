import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { ImageResponse } from "next/og";

export const alt = "Tailbee — logs that explain themselves";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

const FONTS = join(process.cwd(), "node_modules/@fontsource/dm-sans/files");

export default async function OpenGraphImage() {
  const [semibold, medium, scene] = await Promise.all([
    readFile(join(FONTS, "dm-sans-latin-600-normal.woff")),
    readFile(join(FONTS, "dm-sans-latin-500-normal.woff")),
    readFile(join(process.cwd(), "public/art/og-scene.png")),
  ]);
  const bg = `data:image/png;base64,${scene.toString("base64")}`;
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", position: "relative", fontFamily: "DM Sans" }}>
        <img src={bg} alt="" width={1200} height={630} style={{ position: "absolute", inset: 0 }} />
        <div style={{ display: "flex", flexDirection: "column", alignItems: "center", width: "100%", paddingTop: 56, color: "#fff" }}>
          <div style={{ display: "flex", alignItems: "center", gap: 14 }}>
            <svg width="52" height="52" viewBox="0 0 64 64">
              <rect width="64" height="64" rx="16" fill="#5b3df5" />
              <ellipse cx="23.5" cy="18.5" rx="7.5" ry="6" fill="#fff" fillOpacity="0.5" transform="rotate(-24 23.5 18.5)" />
              <ellipse cx="40.5" cy="18.5" rx="7.5" ry="6" fill="#fff" fillOpacity="0.5" transform="rotate(24 40.5 18.5)" />
              <rect x="13" y="27" width="38" height="6" rx="3" fill="#fff" />
              <rect x="17" y="36.5" width="26" height="6" rx="3" fill="#fff" />
              <circle cx="48.5" cy="39.5" r="4" fill="#ff7a59" />
              <rect x="22" y="46" width="20" height="6" rx="3" fill="#fff" />
            </svg>
            <span style={{ fontSize: 40, fontWeight: 600, letterSpacing: -1.5 }}>tailbee</span>
          </div>
          <div style={{ display: "flex", flexDirection: "column", alignItems: "center", marginTop: 28, fontSize: 86, fontWeight: 600, lineHeight: 1, letterSpacing: -4, textShadow: "0 3px 0 rgba(18,70,160,0.3)" }}>
            <span>Logs that explain</span>
            <span>themselves.</span>
          </div>
          <div style={{ display: "flex", marginTop: 24, fontSize: 24, fontWeight: 500, color: "#191536", background: "rgba(255,255,255,0.94)", borderRadius: 999, padding: "8px 22px" }}>
            Self-hosted log intelligence for Docker · one 20 MB container
          </div>
        </div>
      </div>
    ),
    {
      ...size,
      fonts: [
        { name: "DM Sans", data: semibold, style: "normal", weight: 600 },
        { name: "DM Sans", data: medium, style: "normal", weight: 500 },
      ],
    },
  );
}
