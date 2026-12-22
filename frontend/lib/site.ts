/** Site-wide settings. Override the URLs with environment variables on Vercel. */
export const SITE_URL = (process.env.NEXT_PUBLIC_SITE_URL ?? "https://tailbee.uk").replace(/\/$/, "");
/** Optional release mirror (Cloudflare R2); empty uses GitHub Releases. */
export const RELEASES_URL = (process.env.NEXT_PUBLIC_RELEASES_URL ?? "").replace(/\/$/, "");
export const GITHUB_REPO = "kidyoh/tailbee";
export const GITHUB_URL = `https://github.com/${GITHUB_REPO}`;
/** The live demo; /demo redirects to it (see next.config.ts). Set DEMO_URL on Vercel to move it. */
export const DEMO_URL = (process.env.DEMO_URL ?? "https://tailbee-demo.onrender.com").replace(/\/$/, "");
export const DEMO_LINK = "/demo";
export const IMAGE = "ghcr.io/kidyoh/tailbee:latest";

export const DOCKER_RUN = `docker run -d --name tailbee -p 7070:7070 \\
  -v /var/run/docker.sock:/var/run/docker.sock:ro \\
  -v tailbee-data:/data \\
  ${IMAGE}`;

export const INSTALL_SH = "curl -fsSL https://raw.githubusercontent.com/kidyoh/tailbee/main/frontend/public/install.sh | sh";

export const COMPOSE = `services:
  tailbee:
    image: ${IMAGE}
    restart: unless-stopped
    ports: ["7070:7070"]
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - tailbee-data:/data
    environment:
      TAILBEE_ADMIN_PASSWORD: change-me-please  # or use the setup code from the logs
      TAILBEE_RETENTION: 7d
    labels:
      tailbee.ignore: "true"
volumes:
  tailbee-data:`;
