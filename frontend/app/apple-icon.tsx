import { ImageResponse } from "next/og";

export const size = { width: 180, height: 180 };
export const contentType = "image/png";

export default function AppleIcon() {
  return new ImageResponse(
    (
      <div style={{ width: "100%", height: "100%", display: "flex", background: "linear-gradient(145deg, #8b6cff, #4f2fd8)" }}>
        <svg width="180" height="180" viewBox="0 0 64 64">
          <ellipse cx="23.5" cy="18.5" rx="7.5" ry="6" fill="#fff" fillOpacity="0.5" transform="rotate(-24 23.5 18.5)" />
          <ellipse cx="40.5" cy="18.5" rx="7.5" ry="6" fill="#fff" fillOpacity="0.5" transform="rotate(24 40.5 18.5)" />
          <rect x="13" y="27" width="38" height="6" rx="3" fill="#fff" />
          <rect x="17" y="36.5" width="26" height="6" rx="3" fill="#fff" />
          <circle cx="48.5" cy="39.5" r="4" fill="#ff7a59" />
          <rect x="22" y="46" width="20" height="6" rx="3" fill="#fff" />
        </svg>
      </div>
    ),
    size,
  );
}
