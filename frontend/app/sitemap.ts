import type { MetadataRoute } from "next";
import { ALL_PAGES } from "@/lib/docs/nav";
import { SITE_URL } from "@/lib/site";

export default function sitemap(): MetadataRoute.Sitemap {
  return [
    { url: SITE_URL, changeFrequency: "weekly", priority: 1 },
    ...ALL_PAGES.map((p) => ({ url: `${SITE_URL}${p.href}`, changeFrequency: "weekly" as const, priority: p.href === "/docs" ? 0.8 : 0.6 })),
  ];
}
