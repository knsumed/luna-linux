#!/usr/bin/env python3
"""Convertit une capture tmux (capture-pane -e) en page HTML."""
import html, re, sys

BG, FG = "#0E0B2B", "#E9E6FF"
src = sys.stdin.read().rstrip("\n").split("\n")
out = []
fg, bg, bold = FG, BG, False
for line in src:
    row, pos = "", 0
    for m in re.finditer(r"\x1b\[([0-9;]*)m", line):
        txt = line[pos:m.start()]
        if txt:
            row += f'<span style="color:{fg};background:{bg};font-weight:{700 if bold else 400}">{html.escape(txt)}</span>'
        pos = m.end()
        p = [int(x) if x else 0 for x in m.group(1).split(";")]
        i = 0
        while i < len(p):
            c = p[i]
            if c == 0: fg, bg, bold = FG, BG, False
            elif c == 1: bold = True
            elif c == 22: bold = False
            elif c == 39: fg = FG
            elif c == 49: bg = BG
            elif c in (38, 48) and i + 4 < len(p) and p[i + 1] == 2:
                v = "#%02X%02X%02X" % tuple(p[i + 2:i + 5])
                if c == 38: fg = v
                else: bg = v
                i += 4
            i += 1
    txt = line[pos:]
    if txt:
        row += f'<span style="color:{fg};background:{bg};font-weight:{700 if bold else 400}">{html.escape(txt)}</span>'
    out.append(row)
print(f"""<!doctype html><meta charset=utf-8><style>
body{{margin:0;background:#000;display:inline-block}}
pre{{margin:0;padding:14px;background:{BG};color:{FG};font:16px/1.17 'DejaVu Sans Mono',monospace}}
span{{display:inline-block;height:1.17em;vertical-align:top}}
</style><pre id=t>{chr(10).join(out)}</pre>""")
