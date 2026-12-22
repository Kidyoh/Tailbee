// The wall of log lines behind the opening film, in plain WebGL2. Every line is a quad with
// text from one canvas; the scroll position `p` moves the same lines from a calm stream (0)
// past a deploy (1) and an outage (2) into a handful of patterns (3) and out (4).

const ATLAS_W = 2048;
const ROW_H = 64;
const FONT_PX = 26;

type Row = [time: string, svc: string, msg: string];

// What each service says on a good day.
const CALM: Row[][] = [
  [["22:06:41", "gateway", '"GET /api/products" 200 rt=0.021'], ["22:06:42", "gateway", '"GET /api/cart" 200 rt=0.034'], ["22:06:44", "gateway", '"POST /api/orders" 201 rt=0.088']],
  [["22:06:41", "api", "listed products in 12ms request_id=7f2c41"], ["22:06:43", "api", "order created id=15464 in 31ms"], ["22:06:45", "api", "cart updated items=3 in 9ms"]],
  [["22:06:40", "worker", "job send_confirmation done in 212ms"], ["22:06:42", "worker", "job capture_payment done in 418ms"], ["22:06:46", "worker", "queue depth 4, 8 workers idle"]],
  [["22:06:39", "db", "checkpoint complete: wrote 312 buffers"], ["22:06:43", "db", "connection authorized: user=shop"], ["22:06:45", "db", "automatic vacuum of table shop.carts"]],
  [["22:06:41", "cache", "DB 0: 48211 keys (39120 volatile)"], ["22:06:44", "cache", "background saving terminated with success"], ["22:06:46", "cache", "1204 clients connected, 61 MB in use"]],
];

// And during the incident.
const BROKEN: Row[][] = [
  [["22:08:11", "gateway", "upstream timed out (110) while reading response"], ["22:08:12", "gateway", '"POST /api/payments" 504 rt=30.001']],
  [["22:08:09", "api", "upstream timeout after 5000ms"], ["22:08:14", "api", "unhandled exception: index out of range [3]"]],
  [["22:08:15", "worker", "job capture_payment failed: deadline exceeded"], ["22:09:09", "worker", "killed: memory limit 512MiB exceeded"]],
  [["22:08:10", "db", "FATAL: sorry, too many clients already"], ["22:08:13", "db", "FATAL: remaining connection slots are reserved"]],
  [["22:08:12", "cache", "connection reset by peer"], ["22:08:16", "cache", "error accepting a client: too many open files"]],
];

const DEPLOY: Row = ["22:07:05", "deploy", "api redeployed with 2.4.12"];

// The patterns the outage folds into, with the counts of the demo's incident.
const PATTERNS: Row[] = [
  ["189", "api", "slow request"],
  ["130", "api", "upstream timeout"],
  [" 95", "gateway", "upstream timed out"],
  [" 90", "db", "sorry, too many clients"],
  [" 25", "api", "unhandled exception"],
  [" 15", "worker", "job failed"],
];

const SERVICES = 5;
const ROWS = [...CALM.flat(), ...BROKEN.flat(), ...PATTERNS, DEPLOY];
const CALM_PER = 3;
const BROKEN_AT = SERVICES * CALM_PER;
const BROKEN_PER = 2;
const PATTERN_AT = BROKEN_AT + SERVICES * BROKEN_PER;
const DEPLOY_ROW = ROWS.length - 1;

const VERT = `#version 300 es
precision highp float;
layout(location=0) in vec2 corner;
layout(location=1) in vec4 slot;   // along the wall 0..1, row, layer, random
layout(location=2) in vec4 kind;   // calm row, broken row, pattern, rank in pattern (-1: the deploy)
layout(location=3) in float onset; // when this line turns bad
uniform float p, flow, aspect, rowsHigh, atlasH, lens[${ROWS.length}];
uniform vec2 look;
out vec2 uv; out vec4 tone; out float blur, glow;

const float FOV = 2.75;
float ease(float a, float b, float x){ return smoothstep(a, b, x); }

// The wall curves from far left to right beside the camera.
vec3 wall(float t, float y){
  return vec3(mix(-19.0, 13.5, t), y, mix(-46.0, -6.0, pow(t, 0.82)));
}

void main(){
  bool deploy = kind.w < 0.0;
  float narrow = 1.0 - ease(0.75, 1.25, aspect);
  float bad = deploy ? 0.0 : step(onset, p);
  float flash = deploy ? 0.0 : bad * (1.0 - ease(onset, onset + 0.35, p));

  float fold = ease(2.55 + slot.w * 0.2, 2.95 + slot.w * 0.2, p);
  float gone = ease(3.5, 3.85, p);

  float row = deploy ? float(${DEPLOY_ROW}) : fold > 0.45 ? float(${PATTERN_AT}) + kind.z : bad > 0.5 ? kind.y : kind.x;
  float len = lens[int(row)];

  // 1. on the wall
  float h = rowsHigh * 0.46;
  float y = mod(slot.y * 0.46 + flow * (0.8 + 0.4 * slot.z), h) - h * 0.5;
  float t = slot.x;
  vec3 a = wall(t, y), b = wall(t + 0.015, y);
  vec3 dir = normalize(b - a);
  a += vec3(-dir.z, 0.0, dir.x) * slot.z * -3.0;
  float s = 0.0061;
  vec2 c = vec2(corner.x * len, (corner.y - 0.5) * ${ROW_H}.0) * s;
  vec3 pos = a + dir * c.x + vec3(0.0, c.y, 0.0);
  float focus = 15.0;

  // 2. folded: one deck of cards per pattern
  float k = deploy ? -1.35 : kind.z;
  float rank = max(kind.w, 0.0);
  float left = mix(0.4, -9.0 * aspect / FOV + 0.35, narrow);
  float fs = min(0.0082, (9.0 * aspect / FOV - left - 0.3) / lens[${DEPLOY_ROW}]); // the longest line fits
  vec3 deck = vec3(left, (2.3 - k) * mix(0.62, 0.42, narrow) + mix(0.1, -1.45, narrow), -9.0)
            + vec3(rank * 0.028, rank * 0.02, -rank * 0.16);
  vec3 folded = deck + vec3(corner.x * len * fs, (corner.y - 0.5) * ${ROW_H}.0 * fs, 0.0);
  folded.z -= gone * (3.0 + slot.w * 5.0);
  pos = mix(pos, folded, fold);
  focus = mix(focus, 9.0, fold);

  // 3. the deploy steps out of the wall, and is lost in it again
  float held = 0.0;
  if (deploy) {
    held = ease(0.55, 0.95, p) * (1.0 - ease(1.5, 1.95, p));
    float from = mix(-0.9, -7.6 * aspect / FOV + 0.28, narrow);
    float ds = min(0.0098, (7.6 * aspect / FOV - from - 0.3) / lens[${DEPLOY_ROW}]);
    vec3 front = vec3(from, mix(0.35, 0.75, narrow), -7.6) + vec3(corner.x * len * ds, (corner.y - 0.5) * ${ROW_H}.0 * ds, 0.0);
    pos = mix(pos, front, held);
    focus = mix(focus, 7.6, max(held, fold));
  }

  pos.xy += look * vec2(0.55, 0.3) * (1.0 - 0.6 * fold);
  pos.x += look.x * pos.z * 0.012;
  float d = -pos.z;
  blur = deploy && max(held, fold) > 0.5 ? 0.0 : clamp(abs(d - focus) * mix(0.17, 0.05, fold) - 0.35, 0.0, 3.6);
  float fog = mix(exp(-max(d - 11.0, 0.0) / 15.0), 1.0, fold);
  float vis = fog * mix(1.35, mix(0.45, 0.8, narrow), slot.z) * mix(1.0, 1.5, narrow);
  vis = mix(vis, rank < 0.5 ? 1.15 : 0.20 * exp(-rank * 0.16), fold);
  float quiet = ease(0.55, 0.95, p) * (1.0 - ease(1.5, 1.8, p));
  vis *= deploy ? 1.0 : 1.0 - 0.72 * quiet;
  if (deploy) vis = mix(ease(0.45, 0.6, p) * (1.0 - ease(1.8, 2.0, p) * (1.0 - fold)), 1.0, max(held, fold));
  vis *= 1.0 - gone;

  vec3 ok = vec3(0.70, 0.60, 0.46), err = vec3(1.0, 0.33, 0.20), gold = vec3(1.0, 0.76, 0.24);
  vec3 col = deploy ? gold : mix(ok, err, bad);
  if (!deploy) col = mix(col, vec3(1.0, 0.47, 0.34), fold);
  tone = vec4(col * (1.0 + 1.6 * flash), vis);
  glow = deploy ? 0.9 : bad * mix(0.55, rank < 0.5 ? 0.35 : 0.0, fold) + flash * 1.4;

  uv = vec2(corner.x * len / ${ATLAS_W}.0, (row + 1.0 - corner.y) * ${ROW_H}.0 / atlasH);
  gl_Position = vec4(pos.x * FOV / aspect, pos.y * FOV, (d - 1.0) / 80.0 * d, d);
}`;

const FRAG = `#version 300 es
precision highp float;
in vec2 uv; in vec4 tone; in float blur, glow;
uniform sampler2D atlas; uniform float atlasH;
out vec4 o;
void main(){
  vec2 px = fwidth(uv * vec2(${ATLAS_W}.0, atlasH));
  float base = max(0.0, log2(max(px.x, px.y)) - 0.35);
  vec2 ink = textureLod(atlas, uv, base + blur).rg;
  float halo = textureLod(atlas, uv, max(base, 4.0)).r;
  // green marks the service name: brighter than the rest
  float a = ink.r * (0.72 + 0.6 * ink.g) * (1.0 + blur * 0.35) + halo * glow;
  o = vec4(tone.rgb * a * tone.a, 1.0);
}`;

export interface Field {
  /** Draws one frame. dt in seconds; look is the pointer, -1..1. */
  draw(p: number, dt: number, look: [number, number]): void;
  /** quality below 1 draws fewer pixels, for machines that can't keep up. */
  resize(quality?: number): void;
  destroy(): void;
}

function atlas(font: string) {
  const c = document.createElement("canvas");
  c.width = ATLAS_W;
  c.height = ROWS.length * ROW_H;
  const g = c.getContext("2d")!;
  g.fillStyle = "#000";
  g.fillRect(0, 0, c.width, c.height);
  g.textBaseline = "middle";
  g.font = `500 ${FONT_PX}px ${font}`;
  const lens = ROWS.map(([time, svc, msg], i) => {
    const y = i * ROW_H + ROW_H / 2;
    let x = 10;
    for (const [text, color, gap] of [
      [time, "#8c0000", 16],
      [svc, "#ffff00", 16],
      [msg, "#d80000", 0],
    ] as const) {
      g.fillStyle = color;
      g.fillText(text, x, y);
      x += g.measureText(text).width + gap;
    }
    return Math.min(ATLAS_W, x + 12);
  });
  return { canvas: c, lens };
}

/** Starts the field, or returns null where WebGL2 isn't available. */
export function createField(canvas: HTMLCanvasElement, font: string): Field | null {
  const gl = canvas.getContext("webgl2", { alpha: false, antialias: false, powerPreference: "high-performance" });
  if (!gl) return null;

  const prog = gl.createProgram()!;
  for (const [type, src] of [
    [gl.VERTEX_SHADER, VERT],
    [gl.FRAGMENT_SHADER, FRAG],
  ] as const) {
    const s = gl.createShader(type)!;
    gl.shaderSource(s, src);
    gl.compileShader(s);
    if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) {
      console.error(gl.getShaderInfoLog(s));
      return null;
    }
    gl.attachShader(prog, s);
  }
  gl.linkProgram(prog);
  if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) return null;
  gl.useProgram(prog);

  const { canvas: art, lens } = atlas(font);
  const tex = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, tex);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, art);
  gl.generateMipmap(gl.TEXTURE_2D);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);

  // One column per service, repeated along the wall; the outage starts at the api column in
  // the middle and spreads outwards.
  const small = Math.min(innerWidth, innerHeight) < 600;
  const cols = 9;
  const rows = small ? 48 : 66;
  const layers = small ? 1 : 2;
  const data: number[] = [];
  const ranks = PATTERNS.map(() => 0);
  let seed = 7;
  const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  for (let l = 0; l < layers; l++)
    for (let c = 0; c < cols; c++)
      for (let r = 0; r < rows; r++) {
        const svc = c % SERVICES;
        const away = Math.abs(c - 6);
        const fails = rnd() < (away === 0 ? 0.92 : 0.74);
        const pattern = Math.floor(rnd() * PATTERNS.length);
        data.push(
          (c + rnd() * 0.12) / cols + l * 0.04, r, l, rnd(),
          svc * CALM_PER + Math.floor(rnd() * CALM_PER), BROKEN_AT + svc * BROKEN_PER + Math.floor(rnd() * BROKEN_PER), pattern, ranks[pattern]!++,
          fails ? 1.6 + away * 0.075 + rnd() * 0.28 : 99,
        );
      }
  data.push(0.62, Math.floor(rows / 2), 0, 0, DEPLOY_ROW, DEPLOY_ROW, 0, -1, 99);
  const count = data.length / 9;

  const quad = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, quad);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW);
  gl.enableVertexAttribArray(0);
  gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
  const inst = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, inst);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(data), gl.STATIC_DRAW);
  for (const [loc, size, off] of [[1, 4, 0], [2, 4, 16], [3, 1, 32]] as const) {
    gl.enableVertexAttribArray(loc);
    gl.vertexAttribPointer(loc, size, gl.FLOAT, false, 36, off);
    gl.vertexAttribDivisor(loc, 1);
  }

  const u = (n: string) => gl.getUniformLocation(prog, n);
  const loc = { p: u("p"), flow: u("flow"), aspect: u("aspect"), look: u("look") };
  gl.uniform1fv(u("lens"), lens);
  gl.uniform1f(u("rowsHigh"), rows);
  gl.uniform1f(u("atlasH"), ROWS.length * ROW_H);
  gl.disable(gl.DEPTH_TEST);
  gl.enable(gl.BLEND);
  gl.blendFunc(gl.ONE, gl.ONE); // light adds up, so nothing has to be sorted
  gl.clearColor(0.051, 0.039, 0.027, 1);

  let flow = 0;
  const field: Field = {
    draw(p, dt, look) {
      // The stream runs faster while everything fails.
      const rush = Math.max(0, 1 - Math.abs(p - 2.1) / 0.7);
      flow += dt * (0.34 + 1.5 * rush);
      gl.uniform1f(loc.p, p);
      gl.uniform1f(loc.flow, flow);
      gl.uniform2f(loc.look, look[0], look[1]);
      gl.clear(gl.COLOR_BUFFER_BIT);
      gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, count);
    },
    resize(quality = 1) {
      const dpr = Math.min(devicePixelRatio || 1, small ? 2 : 1.75) * quality;
      const w = Math.round(canvas.clientWidth * dpr);
      const h = Math.round(canvas.clientHeight * dpr);
      if (canvas.width !== w || canvas.height !== h) {
        canvas.width = w;
        canvas.height = h;
      }
      gl.viewport(0, 0, w, h);
      gl.uniform1f(loc.aspect, w / Math.max(1, h));
    },
    destroy() {
      gl.deleteTexture(tex);
      gl.deleteBuffer(quad);
      gl.deleteBuffer(inst);
      gl.deleteProgram(prog);
    },
  };
  field.resize();
  return field;
}
