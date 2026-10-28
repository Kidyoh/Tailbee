/*
 * Small isometric line drawings for the feature cards, built from boxes in a 30° projection.
 */
const S = 1;
const LINE = "#4a4566";

type Pt = [number, number];
function p(x: number, y: number, z: number): Pt {
  return [(x - y) * 0.866 * S, (x + y) * 0.5 * S - z * S];
}
const pts = (a: Pt[]) => a.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" ");

interface BoxProps {
  x: number;
  y: number;
  z?: number;
  w: number;
  d: number;
  h: number;
  top?: string;
  left?: string;
  right?: string;
  dashed?: boolean;
}

function Box({ x, y, z = 0, w, d, h, top = "#fff", left = "#f3f1f9", right = "#e6e3f0", dashed }: BoxProps) {
  const t = z + h;
  const common = { stroke: LINE, strokeWidth: 1, strokeLinejoin: "round" as const, ...(dashed ? { strokeDasharray: "3 3" } : {}) };
  return (
    <g>
      <polygon points={pts([p(x, y + d, z), p(x + w, y + d, z), p(x + w, y + d, t), p(x, y + d, t)])} fill={left} {...common} />
      <polygon points={pts([p(x + w, y, z), p(x + w, y + d, z), p(x + w, y + d, t), p(x + w, y, t)])} fill={right} {...common} />
      <polygon points={pts([p(x, y, t), p(x + w, y, t), p(x + w, y + d, t), p(x, y + d, t)])} fill={top} {...common} />
    </g>
  );
}

function Frame({ children, label }: { children: React.ReactNode; label: string }) {
  return (
    <svg viewBox="-150 -105 300 190" className="h-auto w-full" role="img" aria-label={label}>
      {children}
    </svg>
  );
}

/** Stacked log pages, one line highlighted, and a magnifier. */
export function IsoSearch() {
  const lines = [0, 1, 2, 3, 4];
  return (
    <Frame label="Stacked log pages with one line highlighted">
      <Box x={-60} y={-42} z={0} w={120} d={84} h={5} />
      <Box x={-62} y={-44} z={12} w={120} d={84} h={5} />
      <Box x={-64} y={-46} z={24} w={120} d={84} h={5} />
      {lines.map((i) => {
        const y = -36 + i * 15;
        const len = [92, 70, 84, 60, 78][i]!;
        if (i === 2) return <Box key={i} x={-56} y={y - 4} z={29} w={len} d={8} h={2} top="#ffd43b" left="#f0c020" right="#e2b416" />;
        return <polyline key={i} points={pts([p(-56, y, 29), p(-56 + len, y, 29)])} stroke={LINE} strokeWidth="1" strokeLinecap="round" />;
      })}
      <g transform="translate(78 -62)">
        <circle r="22" fill="#ffffff" fillOpacity="0.55" stroke={LINE} strokeWidth="1.2" />
        <circle r="16" fill="none" stroke={LINE} strokeWidth="0.8" strokeDasharray="2 3" />
        <line x1="-15" y1="16" x2="-32" y2="34" stroke={LINE} strokeWidth="4" strokeLinecap="round" />
      </g>
    </Frame>
  );
}

/** A grid of columns sized by volume; one new pattern in coral. */
export function IsoPatterns() {
  const H = [34, 22, 14, 8, 26, 40, 10, 6, 18, 12, 30, 9, 7, 16, 11, 20];
  const cells = H.map((h, i) => ({ i, gx: i % 4, gy: Math.floor(i / 4), h })).sort((a, b) => a.gx + a.gy - (b.gx + b.gy));
  return (
    <Frame label="A grid of columns sized by volume, one highlighted">
      <Box x={-70} y={-70} z={-6} w={140} d={140} h={5} />
      {cells.map(({ i, gx, gy, h }) => {
        const hot = i === 9;
        return (
          <Box
            key={i}
            x={-62 + gx * 33}
            y={-62 + gy * 33}
            z={0}
            w={24}
            d={24}
            h={hot ? 46 : h}
            {...(hot ? { top: "#ff8a6e", left: "#ffd2c4", right: "#ffb8a3" } : {})}
          />
        );
      })}
    </Frame>
  );
}

/** Containers linked on a grid; the one with the incident is raised and ringed. */
export function IsoIncident() {
  const tiles = [-1, 0, 1].flatMap((gy) => [-1, 0, 1].map((gx) => ({ gx, gy }))).sort((a, b) => a.gx + a.gy - (b.gx + b.gy));
  const c = (g: number) => g * 48 - 13;
  return (
    <Frame label="A grid of containers, the one with an incident raised">
      {tiles.map(({ gx, gy }) =>
        gx === 0 && gy === 0 ? null : (
          <polyline key={`l${gx}${gy}`} points={pts([p(0, 0, 0), p(c(gx) + 13, c(gy) + 13, 0)])} stroke={LINE} strokeWidth="0.8" strokeDasharray="3 3" />
        ),
      )}
      <ellipse cx="0" cy="0" rx="46" ry="26" fill="none" stroke="#ff6b4a" strokeWidth="1.2" strokeDasharray="4 3" />
      {tiles.map(({ gx, gy }) => {
        const hot = gx === 0 && gy === 0;
        return (
          <Box
            key={`${gx}${gy}`}
            x={c(gx)}
            y={c(gy)}
            z={0}
            w={26}
            d={26}
            h={hot ? 30 : 7}
            {...(hot ? { top: "#ff8a6e", left: "#ffd2c4", right: "#ffb8a3" } : {})}
          />
        );
      })}
      <g transform="translate(0 -62)">
        <rect x="-26" y="-12" width="52" height="20" rx="10" fill="#fff" stroke={LINE} strokeWidth="1" />
        <circle cx="-14" cy="-2" r="3.5" fill="#ff6b4a" />
        <text x="-6" y="2" fontSize="10" fontWeight="600" fill={LINE} fontFamily="DM Sans, sans-serif">
          INC
        </text>
      </g>
    </Frame>
  );
}
