# tailbee.uk — the Tailbee website

The landing page for Tailbee: a Next.js app deployed on **Vercel**, with release downloads
served from **Cloudflare R2**.

```sh
cd frontend
npm ci
npm run dev        # http://localhost:3000
npm run build      # production build (what Vercel runs)
```

## Deploy on Vercel

1. In Vercel, **Add New → Project** and import `kidyoh/tailbee`.
2. Set **Root Directory** to `frontend`. The framework (Next.js) and the build settings
   come from `vercel.json`.
3. Under **Environment Variables**, set:

   | Variable | Example | Used for |
   | --- | --- | --- |
   | `NEXT_PUBLIC_SITE_URL` | `https://tailbee.uk` | canonical URL, Open Graph, sitemap, the `curl … /install.sh` command |
   | `NEXT_PUBLIC_RELEASES_URL` | `https://releases.tailbee.uk` | where `latest.json` and the binaries live (R2) |

4. Deploy, then add your domain under **Settings → Domains**.

The page is statically generated and revalidated hourly, so a new release shows up on the
site within an hour without a redeploy.

## Releases

Releases are built on your own machine, never on GitHub:

```sh
scripts/release/release.sh 1.2.3
```

It builds the web UI and the Linux, macOS and Windows binaries, checks them, and uploads
them with `checksums.txt` to a draft GitHub release. The tag is created when you publish the
draft. `IMAGE=1` also builds and pushes the Docker image, after `docker login ghcr.io`.

The site and `install.sh` read GitHub Releases. To serve them from a mirror instead, upload
`dist/` there and set `NEXT_PUBLIC_RELEASES_URL`.

## Installer

`public/install.sh` is served at `/install.sh`:

```sh
curl -fsSL https://tailbee.uk/install.sh | sh
```

It detects the OS and architecture, reads `latest.txt` from the release bucket, verifies
the archive's SHA-256 against `checksums.txt` and installs `tailbee` to `/usr/local/bin`
(or `~/.local/bin`). Override with `TAILBEE_VERSION`, `TAILBEE_INSTALL_DIR` or
`TAILBEE_RELEASES_URL`.

## Layout

- `app/`: page, metadata, generated Open Graph image and icons, robots and sitemap
- `components/`: one component per section (`hero`, `board`, `features`, `how`, `product`,
  `alerts`, `calculator`, `install`, `faq`, `footer`). `scene.tsx` renders the pixel-art
  sky used by the hero, the alerts card, the closing banner and the 404 page.
- `scripts/pixel-art.py`: draws the pixel art into `public/art/` (deterministic; run it
  after changing the scene, needs Python with Pillow)
- `app/globals.css`: colours, fonts and animations (the `.docs-prose` block styles the docs)
- `app/docs/`: the documentation at `/docs`. Each page is `page.mdx`; the order and the
  sidebar come from `lib/docs/nav.ts`. MDX components (callouts, tabs, steps, cards) and the
  interactive widgets (query playground, config builder, spike simulator, webhook checker…)
  are in `components/docs/`. The API reference pages (`app/docs/api/[tag]`) are generated
  from `content/openapi.json`, a copy of `api/openapi.json` kept in sync by `make openapi`
  (or `npm run sync:openapi`); CI fails if they differ. Search is built at build time
  (`/docs/search.json`).
- `lib/site.ts`: URLs and install commands
- `lib/releases.ts`: reads `latest.json` from R2
- `public/screenshots/`: copied from `docs/screenshots` (regenerate with
  `web/scripts/screenshots.mjs`)

Brand assets (logo, wordmark, colours) are in [`/brand`](../brand).
