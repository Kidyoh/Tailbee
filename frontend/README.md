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

## Releases on Cloudflare R2

The `binaries` job in `.github/workflows/release.yml` runs on every `v*` tag:

- builds Linux, macOS and Windows binaries with `scripts/release/package.sh`
- uploads them to R2 under `v<version>/`, with `checksums.txt`, a `latest.json` manifest
  (read by this site) and `latest.txt` (read by `install.sh`)
- attaches the same archives to the GitHub release

One-time setup:

1. **Cloudflare → R2 → Create bucket**, for example `tailbee-releases`.
2. In the bucket, **Settings → Public access → Custom domain**: connect
   `releases.tailbee.uk`, or use the `r2.dev` URL.
3. **R2 → Manage API tokens → Create API token** with *Object Read & Write* on that bucket.
4. In GitHub, **Settings → Secrets and variables → Actions**:
   - secrets `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`
   - variables `R2_BUCKET` (`tailbee-releases`) and `RELEASES_URL`
     (`https://releases.tailbee.uk`)

Until the first release is published, the site hides the download table and shows the
Docker instructions. Without the R2 settings the job skips the upload with a warning and
still attaches the files to the GitHub release.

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
