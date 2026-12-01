import { GITHUB_REPO, RELEASES_URL } from "./site";

export interface ReleaseAsset {
  os: "linux" | "darwin" | "windows";
  arch: "amd64" | "arm64";
  file: string;
  url: string;
  sha256: string;
  size: number;
}

export interface Release {
  version: string;
  date: string;
  notes: string;
  checksums: string;
  assets: ReleaseAsset[];
}

/**
 * Reads latest.json from the release mirror (written by the release workflow), or else
 * the latest GitHub release. Revalidated hourly; returns null until the first release is
 * published or when neither answers, and the page falls back to Docker instructions.
 */
export async function getLatestRelease(): Promise<Release | null> {
  return (await fromMirror()) ?? (await fromGitHub());
}

async function fromMirror(): Promise<Release | null> {
  if (!RELEASES_URL) return null;
  try {
    const res = await fetch(`${RELEASES_URL}/latest.json`, { next: { revalidate: 3600 }, signal: AbortSignal.timeout(4000) });
    if (!res.ok) return null;
    const data = (await res.json()) as Release;
    return Array.isArray(data.assets) && typeof data.version === "string" ? data : null;
  } catch {
    return null;
  }
}

interface GitHubRelease {
  tag_name: string;
  published_at: string;
  html_url: string;
  assets: { name: string; size: number; browser_download_url: string }[];
}

async function fromGitHub(): Promise<Release | null> {
  try {
    const opts = { next: { revalidate: 3600 }, signal: AbortSignal.timeout(4000), headers: { Accept: "application/vnd.github+json" } };
    const res = await fetch(`https://api.github.com/repos/${GITHUB_REPO}/releases/latest`, opts);
    if (!res.ok) return null;
    const gh = (await res.json()) as GitHubRelease;
    const sums = gh.assets.find((a) => a.name === "checksums.txt");
    const bySum = new Map<string, string>();
    if (sums) {
      const text = await (await fetch(sums.browser_download_url, { next: { revalidate: 3600 }, signal: AbortSignal.timeout(4000) })).text();
      for (const line of text.split("\n")) {
        const [sum, file] = line.trim().split(/\s+/);
        if (sum && file) bySum.set(file, sum);
      }
    }
    const assets: ReleaseAsset[] = [];
    for (const a of gh.assets) {
      const m = /^tailbee_[^_]+_(linux|darwin|windows)_(amd64|arm64)\.(tar\.gz|zip)$/.exec(a.name);
      if (m) assets.push({ os: m[1] as ReleaseAsset["os"], arch: m[2] as ReleaseAsset["arch"], file: a.name, url: a.browser_download_url, sha256: bySum.get(a.name) ?? "", size: a.size });
    }
    if (assets.length === 0) return null;
    const version = gh.tag_name.replace(/^v/, "");
    return { version, date: gh.published_at.slice(0, 10), notes: gh.html_url, checksums: sums?.browser_download_url ?? gh.html_url, assets };
  } catch {
    return null;
  }
}

export const OS_LABEL: Record<string, string> = { linux: "Linux", darwin: "macOS", windows: "Windows" };
export const ARCH_LABEL: Record<string, string> = { amd64: "x86-64", arm64: "ARM64" };

export function formatSize(bytes: number): string {
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
