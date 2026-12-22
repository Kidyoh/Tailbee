import createMDX from "@next/mdx";
import type { NextConfig } from "next";
import { DEMO_URL } from "./lib/site";

const config: NextConfig = {
  reactStrictMode: true,
  pageExtensions: ["ts", "tsx", "md", "mdx"],
  poweredByHeader: false,
  agentRules: false, // don't write an AGENTS.md on every `next dev`
  images: { formats: ["image/avif", "image/webp"] },
  // tailbee.uk/demo: a short address for the live demo that can move without a code change.
  async redirects() {
    return [{ source: "/demo", destination: DEMO_URL, permanent: false }];
  },
  async headers() {
    return [
      {
        source: "/(.*)",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "X-Frame-Options", value: "DENY" },
        ],
      },
      {
        // the installer is fetched by curl | sh; keep it fresh
        source: "/install.sh",
        headers: [
          { key: "Content-Type", value: "text/x-shellscript; charset=utf-8" },
          { key: "Cache-Control", value: "public, max-age=300" },
        ],
      },
    ];
  },
};

// Docs pages are MDX under app/docs. Plugins are named as strings so Turbopack can load them.
const withMDX = createMDX({
  options: {
    remarkPlugins: ["remark-gfm"],
    rehypePlugins: [
      "rehype-slug",
      ["rehype-pretty-code", { theme: "github-light-default", keepBackground: false, defaultLang: { block: "text" } }],
    ],
  },
});

export default withMDX(config);
