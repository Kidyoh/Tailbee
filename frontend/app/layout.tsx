import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { SITE_URL } from "@/lib/site";
import "./globals.css";

const title = "Koozle — container logs that explain themselves";
const description =
  "Self-hosted log intelligence for Docker. Live tail, full-text search, pattern mining, anomaly detection, incidents and alerts in one 20 MB binary. One command to install.";

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: { default: title, template: "%s · Koozle" },
  description,
  applicationName: "Koozle",
  keywords: ["docker logs", "log viewer", "self-hosted", "log search", "anomaly detection", "observability", "dozzle alternative"],
  openGraph: { type: "website", url: SITE_URL, siteName: "Koozle", title, description },
  twitter: { card: "summary_large_image", title, description },
  alternates: { canonical: "/" },
};

export const viewport: Viewport = {
  themeColor: "#efe8da",
  colorScheme: "light",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-dvh overflow-x-clip">{children}</body>
    </html>
  );
}
