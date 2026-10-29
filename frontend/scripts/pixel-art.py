#!/usr/bin/env python3
"""Generates the pixel-art layers used by the site's sky scenes (public/art/).

The art is drawn at 384x216 and scaled up in the browser with `image-rendering:
pixelated`, so every file is a few kilobytes. Deterministic: same output on every run.

    python3 scripts/pixel-art.py
"""

import math
import os
import random

from PIL import Image

W, H = 384, 216
OUT = os.path.join(os.path.dirname(__file__), "..", "public", "art")

BAYER = [[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]]


def hexc(h, a=255):
    h = h.lstrip("#")
    return (int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16), a)


def shade(c, f):
    return tuple(max(0, min(255, round(v * f))) for v in c[:3]) + (c[3],)


def dither(x, y, frac):
    return frac * 16 > BAYER[y % 4][x % 4] + 0.5


# ---------------------------------------------------------------- sky

def sky():
    bands = [hexc(c) for c in ["#1a5fd6", "#2470e1", "#2f80ea", "#3f91f1", "#55a3f5", "#6db5f8", "#88c6fa", "#a3d6fc", "#bde3fd"]]
    im = Image.new("RGBA", (W, H))
    px = im.load()
    for y in range(H):
        t = min(1.0, y / (H * 0.78)) * (len(bands) - 1)
        i = min(int(t), len(bands) - 2)
        frac = t - i
        for x in range(W):
            px[x, y] = bands[i + 1] if dither(x, y, frac) else bands[i]
    return im


# ---------------------------------------------------------------- clouds (tileable, 2x wide)

def clouds(seed):
    cw = W * 2
    rnd = random.Random(seed)
    im = Image.new("RGBA", (cw, H), (0, 0, 0, 0))
    px = im.load()
    white, light, mid = hexc("#ffffff"), hexc("#e3f0fe"), hexc("#c3dcf8")
    specs = []
    # Horizon cumulus: big, low, behind the hills.
    for cx in range(30, cw, 120):
        specs.append((cx + rnd.randint(-25, 25), rnd.randint(150, 160), rnd.uniform(0.75, 1.05)))
    # A few thin wisps high up, between the nav and the headline.
    for cx in (70, 250, 430, 640):
        specs.append((cx + rnd.randint(-20, 20), rnd.randint(30, 36), rnd.uniform(0.3, 0.42)))
    for cx, base, s in specs:
        circles = []
        width = int(70 * s)
        for k in range(7):
            ox = int((k / 6 - 0.5) * width)
            r = (9 + rnd.random() * 6) * s * (1.25 if 2 <= k <= 4 else 0.9)
            circles.append((cx + ox, base - r * 0.55, r))
        for _ in range(2):
            r = rnd.uniform(13, 18) * s
            circles.append((cx + rnd.randint(-int(width * 0.25), int(width * 0.25)), base - r * 1.05, r))
        top = min(cy - r for _, cy, r in circles)
        for y in range(max(0, int(top) - 1), min(H, base + 1)):
            for x in range(cx - width, cx + width + 1):
                inside = False
                for ccx, ccy, r in circles:
                    dx = abs(x - ccx) % cw
                    dx = min(dx, cw - dx)
                    if dx * dx + (y - ccy) ** 2 <= r * r:
                        inside = True
                        break
                if not inside or y > base:
                    continue
                depth = (y - top) / max(1, base - top)
                c = white
                if depth > 0.78:
                    c = mid
                elif depth > 0.55:
                    c = light if dither(x, y, (depth - 0.55) / 0.23 + 0.25) else white
                px[x % cw, y] = c
    return im


# ---------------------------------------------------------------- land

def put(px, x, y, c):
    if 0 <= x < W and 0 <= y < H and c[3]:
        px[x, y] = c


def rect(px, x0, y0, w, h, c):
    for y in range(y0, y0 + h):
        for x in range(x0, x0 + w):
            put(px, x, y, c)


def container(px, x0, y0, color, w=44, h=13):
    c = hexc(color)
    for y in range(h):
        for x in range(w):
            if x < 2 or x >= w - 2:
                v = shade(c, 0.7)
            elif y == 0:
                v = shade(c, 1.18)
            elif y == h - 1:
                v = shade(c, 0.58)
            elif x % 3 == 0:
                v = shade(c, 0.8)
            else:
                v = c
            put(px, x0 + x, y0 + y, v)
    # door bars and lock rods on the right end
    for y in range(2, h - 2):
        put(px, x0 + w - 6, y0 + y, shade(c, 0.62))
        put(px, x0 + w - 9, y0 + y, shade(c, 0.62))
    put(px, x0 + w - 7, y0 + h // 2, hexc("#f2f2f2"))


def tiny_mark(px, x0, y0):
    """The Tailbee mark (wings over three log lines), 7x5, painted on a container."""
    rows = [".w..w..", "######.", ".####o.", "..##..."]
    for j, row in enumerate(rows):
        for i, ch in enumerate(row):
            if ch == "#":
                put(px, x0 + i, y0 + j, hexc("#ffffff"))
            elif ch == "w":
                put(px, x0 + i, y0 + j, hexc("#d6e6ff"))
            elif ch == "o":
                put(px, x0 + i, y0 + j, hexc("#ff7a59"))


def flower(px, x, y, kind, size, stem):
    green, dark = hexc("#2f8a3c"), hexc("#256f30")
    for k in range(1, stem + 1):
        put(px, x, y + k, green)
    if stem > 3:
        put(px, x + 1, y + stem - 2, dark)
        put(px, x - 1, y + stem - 3, green)
    petals = {"daisy": hexc("#ffffff"), "sun": hexc("#ffcf2e"), "coral": hexc("#ff7a59"), "violet": hexc("#9b84ff")}[kind]
    centre = hexc("#e8a317") if kind == "daisy" else (hexc("#8a4b12") if kind == "sun" else hexc("#ffe08a"))
    edge = shade(petals, 0.86)
    if size == 1:
        for dx, dy in ((0, -1), (-1, 0), (1, 0), (0, 1)):
            put(px, x + dx, y + dy, petals)
        put(px, x, y, centre)
        return
    r = size
    for dy in range(-r - 1, r + 2):
        for dx in range(-r - 1, r + 2):
            d = math.hypot(dx, dy)
            ang = math.atan2(dy, dx)
            lobe = r + 0.9 + 0.7 * math.cos(ang * 6)
            if d <= lobe:
                put(px, x + dx, y + dy, edge if dy > 0 and d > r * 0.8 else petals)
    for dy in range(-1, 1 + (size > 2)):
        for dx in range(-1, 1 + (size > 2)):
            put(px, x + dx, y + dy, centre)


def land(seed):
    rnd = random.Random(seed)
    im = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    px = im.load()

    def edge(x, p):
        return (abs(x - W / 2) / (W / 2)) ** p

    back = [150 + 6 * math.sin(x / 40 + 1) + 4 * math.sin(x / 17) - 30 * edge(x, 2) for x in range(W)]
    front = [179 + 4 * math.sin(x / 23) - 42 * edge(x, 2.2) for x in range(W)]
    # Raise the ground under the two container pads, with gentle slopes either side.
    for x0, x1, py in ((12, 112, 160), (268, 372, 161)):
        for x in range(W):
            d = max(x0 - x, 0, x - x1)
            front[x] = min(front[x], py + d * 0.45)

    bg1, bg2, bgt = hexc("#86cf61"), hexc("#76c254"), hexc("#a6df7c")
    for x in range(W):
        for y in range(int(back[x]), H):
            put(px, x, y, bgt if y == int(back[x]) else (bg2 if dither(x, y, 0.35) and (x // 3 + y // 2) % 5 == 0 else bg1))

    fg1, fg2, fgt = hexc("#45a64b"), hexc("#3a9342"), hexc("#62bd5c")
    for x in range(W):
        top = int(front[x])
        for y in range(top, H):
            c = fgt if y <= top + 1 else (fg2 if rnd.random() < 0.18 else fg1)
            put(px, x, y, c)
        if rnd.random() < 0.35:
            for k in range(1, rnd.randint(2, 3)):
                put(px, x, top - k, fgt)

    concrete, concrete_top = hexc("#9aa3ad"), hexc("#c7cdd3")

    def pad(x0, x1, y):
        rect(px, x0, y, x1 - x0, 3, concrete)
        rect(px, x0, y, x1 - x0, 1, concrete_top)
        for x in range(x0 + 1, x1 - 1):
            put(px, x, y + 3, hexc("#2f7d37"))

    # Left stack.
    pad(12, 112, 158)
    container(px, 15, 145, "#ff7a59")
    tiny_mark(px, 22, 149)
    container(px, 61, 145, "#7b5cff")
    container(px, 38, 132, "#ffc93c")
    container(px, 50, 119, "#26b3a3", w=36)

    # Right stack and a crane lifting one more.
    pad(268, 372, 159)
    container(px, 271, 146, "#3d7bff")
    container(px, 317, 146, "#ff7a59")
    container(px, 294, 133, "#7b5cff")
    yellow, ydark = hexc("#ffc93c"), hexc("#c98a12")
    mast_x = 360
    for y in range(64, 133):
        put(px, mast_x, y, ydark)
        put(px, mast_x + 4, y, ydark)
        for k in range(1, 4):
            put(px, mast_x + k, y, yellow if (y + k) % 6 in (0, 3) else (0, 0, 0, 0))
        if y % 6 == 0:
            for k in range(1, 4):
                put(px, mast_x + k, y, ydark)
    rect(px, 356, 133, 13, 13, hexc("#8a939c"))
    rect(px, 356, 133, 13, 1, concrete_top)
    rect(px, 318, 60, W - 318, 2, ydark)
    for x in range(318, W):
        if x % 4 == 0:
            put(px, x, 62, ydark)
            put(px, x + 1, 63, ydark)
        put(px, x, 64, ydark)
    rect(px, 363, 52, 2, 8, ydark)
    rect(px, 366, 64, 10, 6, hexc("#6b737c"))
    rect(px, 330, 64, 6, 3, hexc("#4b535c"))
    for y in range(67, 93):
        put(px, 333, y, hexc("#3b4148"))
    rect(px, 330, 93, 7, 1, hexc("#3b4148"))
    container(px, 316, 94, "#26b3a3", w=34, h=11)

    # Flowers, denser towards the corners, leaving the middle quieter.
    kinds = ["daisy", "daisy", "sun", "sun", "violet", "coral"]
    placed = []
    for _ in range(170):
        x = rnd.randint(2, W - 3)
        centre_bias = 1 - edge(x, 1.2)
        y = rnd.randint(int(front[x]) + 7, H - 2)
        depth = (y - front[x]) / max(1, H - front[x])
        if rnd.random() < centre_bias * 0.75:
            continue
        if any(abs(x - a) < 4 and abs(y - b) < 4 for a, b in placed):
            continue
        placed.append((x, y))
        size = 1 if depth < 0.45 else (2 if depth < 0.8 else 3)
        flower(px, x, y, rnd.choice(kinds), size, 3 + size * 2)
    # A few big blooms in the bottom corners.
    for x, y, kind in ((14, 204, "sun"), (40, 211, "daisy"), (92, 207, "coral"), (300, 210, "daisy"), (338, 203, "sun"), (370, 211, "violet")):
        flower(px, x, y, kind, 4, 12)
    return im


# ---------------------------------------------------------------- sprites

SPRITES = {
    "bee": (
        [
            "...........ww.ww....",
            "..........wbbwbbw...",
            "...........wwwww....",
            "..........KKYYKKYYK.",
            "PPPPPP...KYYKKYYKKYE",
            "PllllP--KKYYKKYYKKYY",
            "PlollP...KYYKKYYKKY.",
            "PllllP....KKYYKKYK..",
            "PPPPPP..............",
        ],
        {"w": "#ffffff", "b": "#bfe0ff", "K": "#2b2118", "Y": "#ffcf2e", "E": "#2b2118", "P": "#c9ccd6", "l": "#ffffff", "o": "#ff7a59", "-": "#5b5f6b"},
    ),
    "butterfly": (
        [
            "cc...cc",
            "cCc.cCc",
            "ccckccc",
            ".cckcc.",
            ".c.k.c.",
        ],
        {"c": "#ff7a59", "C": "#ffd0c2", "k": "#2b2118"},
    ),
}


def sprite(name):
    rows, pal = SPRITES[name]
    im = Image.new("RGBA", (len(rows[0]), len(rows)), (0, 0, 0, 0))
    for y, row in enumerate(rows):
        for x, ch in enumerate(row):
            if ch in pal:
                im.putpixel((x, y), hexc(pal[ch]))
    return im


def main():
    os.makedirs(OUT, exist_ok=True)
    sky().save(os.path.join(OUT, "sky.png"), optimize=True)
    clouds(7).save(os.path.join(OUT, "clouds.png"), optimize=True)
    land(11).save(os.path.join(OUT, "land.png"), optimize=True)
    for name in SPRITES:
        sprite(name).save(os.path.join(OUT, f"{name}.png"), optimize=True)
    # Composite preview, also used for the Open Graph image.
    full = sky()
    full.alpha_composite(clouds(7).crop((0, 0, W, H)))
    full.alpha_composite(land(11))
    full.save(os.path.join(OUT, "scene.png"), optimize=True)
    # Pre-scaled backdrop for the Open Graph image (the renderer can't scale pixel art crisply).
    og = full.resize((1200, 675), Image.NEAREST).crop((0, 45, 1200, 675))
    og.convert("RGB").save(os.path.join(OUT, "og-scene.png"), optimize=True)


if __name__ == "__main__":
    main()
