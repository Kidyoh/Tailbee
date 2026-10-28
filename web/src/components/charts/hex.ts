/** Axial hex coordinates laid out as a spiral from the centre outwards. */
export function hexSpiral(n: number): { q: number; r: number }[] {
  const out: { q: number; r: number }[] = [];
  if (n <= 0) return out;
  out.push({ q: 0, r: 0 });
  const dirs = [
    [1, 0],
    [1, -1],
    [0, -1],
    [-1, 0],
    [-1, 1],
    [0, 1],
  ] as const;
  for (let k = 1; out.length < n; k++) {
    // start at the ring's south-west corner and walk the six sides
    let q = -k;
    let r = k;
    for (let side = 0; side < 6 && out.length < n; side++) {
      for (let step = 0; step < k && out.length < n; step++) {
        out.push({ q, r });
        q += dirs[side]![0];
        r += dirs[side]![1];
      }
    }
  }
  return out;
}

/** Pixel centre of a pointy-top hex with circumradius size. */
export function hexToPixel(q: number, r: number, size: number): [number, number] {
  return [size * Math.sqrt(3) * (q + r / 2), size * 1.5 * r];
}

/** SVG path for a pointy-top hexagon centred on the origin. */
export function hexPath(size: number, corner = 0): string {
  const pts = Array.from({ length: 6 }, (_, i) => {
    const a = (Math.PI / 180) * (60 * i - 30);
    return [size * Math.cos(a), size * Math.sin(a)] as const;
  });
  if (corner <= 0) return `M${pts.map((p) => `${p[0].toFixed(2)},${p[1].toFixed(2)}`).join("L")}Z`;
  // rounded corners: quadratic curves through each vertex
  const lerp = (a: readonly [number, number], b: readonly [number, number], t: number) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t] as const;
  const t = Math.min(0.5, corner / size);
  let d = "";
  for (let i = 0; i < 6; i++) {
    const prev = pts[(i + 5) % 6]!;
    const cur = pts[i]!;
    const next = pts[(i + 1) % 6]!;
    const a = lerp(cur, prev, t);
    const b = lerp(cur, next, t);
    d += `${i === 0 ? "M" : "L"}${a[0].toFixed(2)},${a[1].toFixed(2)}Q${cur[0].toFixed(2)},${cur[1].toFixed(2)} ${b[0].toFixed(2)},${b[1].toFixed(2)}`;
  }
  return d + "Z";
}
