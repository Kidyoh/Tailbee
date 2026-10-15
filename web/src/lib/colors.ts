/**
 * Color helpers. UI colors live in CSS tokens (OKLCH); canvas charts need sRGB hex, so we
 * convert here. Container identity colors are derived from a stable hash of the name so a
 * container keeps its color across every view and session.
 */

/** 12 hues spread around the wheel, skipping the red region reserved for errors. */
export const CONTAINER_HUES = [250, 160, 300, 75, 200, 330, 120, 270, 50, 185, 225, 140] as const;

export function hashString(s: string): number {
  // FNV-1a
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return h >>> 0;
}

export function containerHue(name: string): number {
  return CONTAINER_HUES[hashString(name) % CONTAINER_HUES.length]!;
}

/** CSS color for a container; reads theme lightness/chroma from tokens. */
export function containerColor(name: string): string {
  return `oklch(var(--series-l) var(--series-c) ${containerHue(name)})`;
}

/** Hex color for a container in the given theme (for canvas charts). */
export function containerHex(name: string, dark: boolean): string {
  return oklchToHex(dark ? 0.74 : 0.56, 0.12, containerHue(name));
}

/** Converts OKLCH to an sRGB hex string (gamut-clipped). */
export function oklchToHex(l: number, c: number, h: number, alpha = 1): string {
  const hr = (h * Math.PI) / 180;
  const a = c * Math.cos(hr);
  const b = c * Math.sin(hr);
  const l_ = l + 0.3963377774 * a + 0.2158037573 * b;
  const m_ = l - 0.1055613458 * a - 0.0638541728 * b;
  const s_ = l - 0.0894841775 * a - 1.291485548 * b;
  const L = l_ ** 3;
  const M = m_ ** 3;
  const S = s_ ** 3;
  const rLin = 4.0767416621 * L - 3.3077115913 * M + 0.2309699292 * S;
  const gLin = -1.2684380046 * L + 2.6097574011 * M - 0.3413193965 * S;
  const bLin = -0.0041960863 * L - 0.7034186147 * M + 1.707614701 * S;
  const toSrgb = (x: number) => {
    const v = x <= 0.0031308 ? 12.92 * x : 1.055 * Math.pow(x, 1 / 2.4) - 0.055;
    return Math.round(Math.min(1, Math.max(0, v)) * 255);
  };
  const hex = [toSrgb(rLin), toSrgb(gLin), toSrgb(bLin)].map((v) => v.toString(16).padStart(2, "0")).join("");
  if (alpha >= 1) return `#${hex}`;
  return `#${hex}${Math.round(alpha * 255)
    .toString(16)
    .padStart(2, "0")}`;
}

const OKLCH_RE = /oklch\(\s*([\d.]+)%?\s+([\d.]+)\s+([\d.]+)(?:\s*\/\s*([\d.]+)%?)?\s*\)/;

/** Parses a computed `oklch(l c h / a)` string into hex. Falls back to the input. */
export function cssColorToHex(value: string): string {
  const m = OKLCH_RE.exec(value.trim());
  if (!m) return value.trim();
  let l = parseFloat(m[1]!);
  if (value.includes("%") && l > 1) l /= 100;
  const alpha = m[4] !== undefined ? parseFloat(m[4]) : 1;
  return oklchToHex(l, parseFloat(m[2]!), parseFloat(m[3]!), alpha > 1 ? alpha / 100 : alpha);
}
