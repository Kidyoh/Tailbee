import { RELEASES_URL } from "./site";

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
 * Reads latest.json from the Cloudflare R2 release bucket (written by the release
 * workflow). Revalidated hourly; returns null until the first release is published or
 * when the bucket is unreachable, and the page falls back to Docker instructions.
 */
export async function getLatestRelease(): Promise<Release | null> {
  try {
    const res = await fetch(`${RELEASES_URL}/latest.json`, { next: { revalidate: 3600 }, signal: AbortSignal.timeout(4000) });
    if (!res.ok) return null;
    const data = (await res.json()) as Release;
    return Array.isArray(data.assets) && typeof data.version === "string" ? data : null;
  } catch {
    return null;
  }
}

export const OS_LABEL: Record<string, string> = { linux: "Linux", darwin: "macOS", windows: "Windows" };
export const ARCH_LABEL: Record<string, string> = { amd64: "x86-64", arm64: "ARM64" };

export function formatSize(bytes: number): string {
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
