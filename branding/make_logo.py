#!/usr/bin/env python3
"""Génère le logo ASCII (format fastfetch : $1 = bleu nuit, $2 = lune) et le
PNG transparent à partir de l'image source. Usage : make_logo.py source.jpg [colonnes]"""
import sys
import numpy as np
from PIL import Image

src = Image.open(sys.argv[1]).convert("RGB")
cols = int(sys.argv[2]) if len(sys.argv) > 2 else 38
W, H = src.size
g = np.asarray(src.convert("L")).astype(int)
dark = g < 128
# Le fond touche les bords ; la lune est une zone claire enfermée dans la tache.
bg = np.zeros_like(dark)
stack = [(0, 0), (H - 1, 0), (0, W - 1), (H - 1, W - 1)]
while stack:
    y, x = stack.pop()
    if 0 <= y < H and 0 <= x < W and not dark[y, x] and not bg[y, x]:
        bg[y, x] = True
        stack += [(y + 1, x), (y - 1, x), (y, x + 1), (y, x - 1)]
moon = ~dark & ~bg

# PNG transparent
rgba = np.dstack([np.asarray(src), np.where(bg, 0, 255).astype("uint8")])
Image.fromarray(rgba, "RGBA").save("luna-logo.png")

cw = W / cols
ch = cw * 2.0
rows = int(H / ch)
ramp = " .:+*#"
out = []
for r in range(rows):
    line, cur = "", None
    for c in range(cols):
        ys, xs = slice(int(r * ch), int((r + 1) * ch)), slice(int(c * cw), int((c + 1) * cw))
        d, mo = dark[ys, xs].mean(), moon[ys, xs].mean()
        if mo > 0.5:
            k, chx = "$2", "@"
        elif d + mo < 0.12:
            k, chx = cur, " "
        else:
            k, chx = "$1", ramp[min(5, int((d + mo) * 5.999))]
        if k != cur and chx != " ":
            line += k
            cur = k
        line += chx
    out.append(line.rstrip())
while out and not out[-1].strip():
    out.pop()
open("logo.txt", "w").write("\n".join(out) + "\n")
print("\n".join(out))
