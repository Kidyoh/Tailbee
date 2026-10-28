/**
 * Largest-Triangle-Three-Buckets downsampling. Keeps the visual shape of a series while
 * reducing it to `threshold` points, so long ranges render without jank.
 */
export function lttb(xs: ArrayLike<number>, ys: ArrayLike<number>, threshold: number): [number[], number[]] {
  const n = xs.length;
  if (threshold >= n || threshold < 3) return [Array.from(xs), Array.from(ys)];

  const outX: number[] = [xs[0]!];
  const outY: number[] = [ys[0]!];
  const every = (n - 2) / (threshold - 2);
  let a = 0;

  for (let i = 0; i < threshold - 2; i++) {
    // average of the next bucket
    const nextStart = Math.floor((i + 1) * every) + 1;
    const nextEnd = Math.min(Math.floor((i + 2) * every) + 1, n);
    let avgX = 0;
    let avgY = 0;
    const len = nextEnd - nextStart;
    for (let j = nextStart; j < nextEnd; j++) {
      avgX += xs[j]!;
      avgY += ys[j]!;
    }
    avgX /= len || 1;
    avgY /= len || 1;

    // pick the point in this bucket forming the largest triangle with a and the average
    const start = Math.floor(i * every) + 1;
    const end = Math.floor((i + 1) * every) + 1;
    const ax = xs[a]!;
    const ay = ys[a]!;
    let maxArea = -1;
    let chosen = start;
    for (let j = start; j < end; j++) {
      const area = Math.abs((ax - avgX) * (ys[j]! - ay) - (ax - xs[j]!) * (avgY - ay));
      if (area > maxArea) {
        maxArea = area;
        chosen = j;
      }
    }
    outX.push(xs[chosen]!);
    outY.push(ys[chosen]!);
    a = chosen;
  }
  outX.push(xs[n - 1]!);
  outY.push(ys[n - 1]!);
  return [outX, outY];
}
