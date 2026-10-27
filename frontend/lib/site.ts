/** Site-wide settings. Override the URLs with environment variables on Vercel. */
export const SITE_URL = (process.env.NEXT_PUBLIC_SITE_URL ?? "https://koozle.dev").replace(/\/$/, "");
export const RELEASES_URL = (process.env.NEXT_PUBLIC_RELEASES_URL ?? "https://releases.koozle.dev").replace(/\/$/, "");
export const GITHUB_URL = "https://github.com/kidyoh/koozle";
export const IMAGE = "ghcr.io/kidyoh/koozle:latest";

export const DOCKER_RUN = `docker run -d --name koozle -p 7070:7070 \\
  -v /var/run/docker.sock:/var/run/docker.sock:ro \\
  -v koozle-data:/data \\
  ${IMAGE}`;

export const INSTALL_SH = `curl -fsSL ${SITE_URL}/install.sh | sh`;

export const COMPOSE = `services:
  koozle:
    image: ${IMAGE}
    restart: unless-stopped
    ports: ["7070:7070"]
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - koozle-data:/data
    environment:
      KOOZLE_ADMIN_PASSWORD: change-me-please  # or use the setup code from the logs
      KOOZLE_RETENTION: 7d
    labels:
      koozle.ignore: "true"
volumes:
  koozle-data:`;
