import { ImageResponse } from "next/og";

export const size = { width: 180, height: 180 };
export const contentType = "image/png";

export default function AppleIcon() {
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", background: "linear-gradient(145deg, #8b6cff, #4f2fd8)" }}>
        <svg width="180" height="180" viewBox="0 0 64 64">
          <rect x="14" y="13" width="6.5" height="38" rx="3.25" fill="#fff" />
          <rect x="38" y="13" width="13" height="5" rx="2.5" fill="#fff" />
          <rect x="32" y="21.25" width="19" height="5" rx="2.5" fill="#fff" />
          <rect x="25" y="29.5" width="12" height="5" rx="2.5" fill="#fff" />
          <circle cx="45.5" cy="32" r="4" fill="#ff7a59" />
          <rect x="32" y="37.75" width="19" height="5" rx="2.5" fill="#fff" />
          <rect x="38" y="46" width="13" height="5" rx="2.5" fill="#fff" />
        </svg>
      </div>
    ),
    size,
  );
}
