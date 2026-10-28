import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { ImageResponse } from "next/og";

export const alt = "Koozle — logs that explain themselves";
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
              <rect x="14" y="13" width="6.5" height="38" rx="3.25" fill="#fff" />
              <rect x="38" y="13" width="13" height="5" rx="2.5" fill="#fff" />
              <rect x="32" y="21.25" width="19" height="5" rx="2.5" fill="#fff" />
              <rect x="25" y="29.5" width="12" height="5" rx="2.5" fill="#fff" />
              <circle cx="45.5" cy="32" r="4" fill="#ff7a59" />
              <rect x="32" y="37.75" width="19" height="5" rx="2.5" fill="#fff" />
              <rect x="38" y="46" width="13" height="5" rx="2.5" fill="#fff" />
            </svg>
            <span style={{ fontSize: 40, fontWeight: 600, letterSpacing: -1.5 }}>koozle</span>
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
