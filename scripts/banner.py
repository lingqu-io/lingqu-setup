#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["fonttools==4.60.1", "uharfbuzz==0.51.6"]
# ///
"""Draws the README banners: one SVG per language and color scheme.

    scripts/banner.py            # writes .github/banner/
    scripts/banner.py some/dir

Text becomes outlines, so the banners look the same on every system. After
changing the text, change the alt text in the matching README too.
"""

import sys
import tempfile
import urllib.request
from pathlib import Path

import uharfbuzz as hb
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont

# Both fonts are under the SIL Open Font License. Onest has no Chinese.
FONTS = {
    "onest": "4c1db3aec83c67dd223dd82a68c039cab30917a9/ofl/onest/Onest%5Bwght%5D.ttf",
    "noto": "a85815a42757630ce188fdad368c2dfc444d4773/ofl/notosanssc/NotoSansSC%5Bwght%5D.ttf",
}

TEXT = {
    "zh": {
        "brand": "灵渠",
        "claim": "真 Claude 网关",
        "proof": ["Claude、GPT、Gemini 带官方原厂签名，可自行验证"],
    },
    "en": {
        "brand": "Lingqu",
        "claim": "A genuine Claude gateway",
        "proof": ["Claude, GPT and Gemini carry their makers’", "original signatures, which you can verify yourself."],
    },
    "ru": {
        "brand": "Lingqu",
        "claim": "Шлюз к настоящему Claude",
        "proof": ["Claude, GPT и Gemini — с оригинальными подписями", "разработчиков, которые можно проверить самому."],
    },
}
CLIENTS = ["Claude Code", "Codex", "Antigravity CLI"]
SITE = "lingqu.io"

SCHEMES = {
    "light": {
        "bg": ("#ffffff", "#f3faf7"), "edge": "#dfe9e5", "dot": "#09090b", "dot_opacity": ".07",
        "glow": ("#10b981", ".17"), "sky": ("#38bdf8", ".13"),
        "ink": "#09090b", "soft": "#3f3f46", "button": "#047857", "on_button": "#ffffff",
        "canal": "#124d40", "water": "#f6f6df",
    },
    "dark": {
        "bg": ("#101514", "#0c1110"), "edge": "#24302c", "dot": "#ffffff", "dot_opacity": ".05",
        "glow": ("#10b981", ".13"), "sky": ("#38bdf8", ".07"),
        "ink": "#f4f4f5", "soft": "#b4bcb9", "button": "#7bfbd3", "on_button": "#0c3a30",
        "canal": "#17604f", "water": "#f6f6df",
    },
}

W, H = 1280, 440
LEFT, TEXT_WIDTH = 64, 650


class Face:
    def __init__(self, path):
        self.font = TTFont(path)
        self.cmap = self.font.getBestCmap()
        self.order = self.font.getGlyphOrder()
        self.upem = self.font["head"].unitsPerEm
        self.face = hb.Face(hb.Blob.from_file_path(str(path)))

    def shape(self, text, weight):
        font = hb.Font(self.face)
        font.set_variations({"wght": weight})
        buf = hb.Buffer()
        buf.add_str(text)
        buf.guess_segment_properties()
        hb.shape(font, buf)
        return [(self.order[i.codepoint], p.x_advance, p.x_offset) for i, p in zip(buf.glyph_infos, buf.glyph_positions)]


class Type:
    """Sets lines of text in Onest, with Noto Sans SC for what Onest lacks."""

    def __init__(self, faces):
        self.latin, self.han = faces["onest"], faces["noto"]

    def line(self, text, x, y, size, weight, track=0.0):
        """Returns the path data of a line starting at x, y and its width."""
        runs = []
        for ch in text:
            face = self.latin if ord(ch) in self.latin.cmap else self.han
            if runs and runs[-1][0] is face:
                runs[-1][1] += ch
            else:
                runs.append([face, ch])
        d, start = [], x
        for face, run in runs:
            scale = size / face.upem
            glyphs = face.font.getGlyphSet(location={"wght": weight})
            for name, advance, offset in face.shape(run, weight):
                pen = SVGPathPen(glyphs, ntos=lambda v: f"{v:.1f}".removesuffix(".0"))
                glyphs[name].draw(TransformPen(pen, (scale, 0, 0, -scale, x + offset * scale, y)))
                d.append(pen.getCommands())
                x += advance * scale + track * size
        return "".join(d), x - track * size - start

    def fit(self, text, size, weight, width, track=0.0):
        """Returns the size at which the line is no wider than width."""
        return min(size, size * width / self.line(text, 0, 0, size, weight, track)[1])


def draw(kind, lang, color):
    c, t, out = color, TEXT[lang], []

    def text(string, x, y, size, weight, fill, track=0.0):
        d, width = kind.line(string, x, y, size, weight, track)
        out.append(f'<path fill="{fill}" d="{d}"/>')
        return width

    out.append(
        f'<rect x=".5" y=".5" width="{W - 1}" height="{H - 1}" rx="20" fill="url(#bg)"/>'
        f'<rect x=".5" y=".5" width="{W - 1}" height="{H - 1}" rx="20" fill="url(#dots)"/>'
        f'<rect x=".5" y=".5" width="{W - 1}" height="{H - 1}" rx="20" fill="url(#glow)"/>'
        f'<rect x=".5" y=".5" width="{W - 1}" height="{H - 1}" rx="20" fill="url(#sky)" stroke="{c["edge"]}"/>'
    )

    # Left: what Lingqu is, centered in height.
    claim = kind.fit(t["claim"], 92, 800, TEXT_WIDTH, -0.02)
    proof = min(kind.fit(line, 28, 500, TEXT_WIDTH) for line in t["proof"])
    rise = 92 * (0.84 if lang == "zh" else 0.72)
    claim_y = rise + 26 + claim * 0.88
    proof_y = claim_y + 30 + proof
    button_y = proof_y + (len(t["proof"]) - 1) * proof * 1.4 + 34
    top = (H - button_y - 54) / 2
    text(t["brand"], LEFT, top + rise, 92, 800, c["ink"], -0.02)
    text(t["claim"], LEFT, top + claim_y, claim, 800, c["ink"], -0.02)
    for n, line in enumerate(t["proof"]):
        text(line, LEFT, top + proof_y + n * proof * 1.4, proof, 500, c["soft"])
    width = kind.line(SITE, 0, 0, 27, 700)[1]
    out.append(f'<rect x="{LEFT}" y="{top + button_y:.1f}" width="{width + 52:.1f}" height="54" rx="27" fill="{c["button"]}"/>')
    text(SITE, LEFT + 26, top + button_y + 36, 27, 700, c["on_button"])

    # Right: the three channels of the logo run on to the three clients.
    k, mark = 3.75, 150
    mx, my = 768, H / 2 - mark / 2
    ends = [(32, 8), (31, 18), (32, 27)]  # where the lines of the logo stop
    pill_x, pill_w, pill_h = 988, 236, 72
    centers = [H / 2 - 112, H / 2, H / 2 + 112]
    canals, water = [], []
    for n, ((ex, ey), cy) in enumerate(zip(ends, centers)):
        x, y = mx + ex * k, my + (ey + 2.5) * k
        cy = y if n == 1 else cy
        path = f"M{x:g} {y:g}H{mx + mark}C{mx + mark + 46} {y:g} {pill_x - 46} {cy:g} {pill_x} {cy:g}h12"
        canals.append(f'<path d="{path}"/>')
        water.append(f'<path class="w w{n}" pathLength="1" d="{path}"/>')
    out.append(f'<g fill="none" stroke="{c["canal"]}" stroke-width="24">{"".join(canals)}</g>')
    out.append(f'<rect x="{mx}" y="{my:g}" width="{mark}" height="{mark}" rx="34" fill="{c["canal"]}"/>')
    for cy in centers:
        out.append(f'<rect x="{pill_x}" y="{cy - pill_h / 2:g}" width="{pill_w}" height="{pill_h}" rx="20" fill="{c["canal"]}"/>')
    out.append(
        f'<g fill="none" stroke="{c["water"]}" stroke-width="{2.9 * k:.1f}" stroke-linecap="round">'
        f'<path transform="translate({mx} {my + 2.5 * k:g}) scale({k})" stroke-width="2.9" '
        'd="M8 13h7c6 0 7 14 13 14h4M8 20h6c6 0 7-12 14-12h4M8 27h5c8 0 10-9 16-9h2"/>'
        f'{"".join(water)}</g>'
    )
    for name, cy in zip(CLIENTS, centers):
        text(name, pill_x + 34, cy + 9, 25, 700, c["water"])

    label = " ".join([t["brand"], t["claim"], *t["proof"]])
    return f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" role="img" aria-label="{label}">
<style>
@media (prefers-reduced-motion: no-preference) {{
.w {{ stroke-dasharray: 1 1; animation: flow 1.1s .3s cubic-bezier(.4, 0, .2, 1) backwards }}
.w1 {{ animation-delay: .45s }}
.w2 {{ animation-delay: .6s }}
@keyframes flow {{ from {{ stroke-dashoffset: 1 }} }}
}}
</style>
<defs>
<linearGradient id="bg" x2=".35" y2="1"><stop stop-color="{c["bg"][0]}"/><stop offset="1" stop-color="{c["bg"][1]}"/></linearGradient>
<radialGradient id="glow" cx=".62" cy="0" r=".6"><stop stop-color="{c["glow"][0]}" stop-opacity="{c["glow"][1]}"/><stop offset="1" stop-color="{c["glow"][0]}" stop-opacity="0"/></radialGradient>
<radialGradient id="sky" cx="1" cy="1" r=".5"><stop stop-color="{c["sky"][0]}" stop-opacity="{c["sky"][1]}"/><stop offset="1" stop-color="{c["sky"][0]}" stop-opacity="0"/></radialGradient>
<pattern id="dots" width="24" height="24" patternUnits="userSpaceOnUse"><circle cx="12" cy="12" r="1.2" fill="{c["dot"]}" fill-opacity="{c["dot_opacity"]}"/></pattern>
</defs>
{chr(10).join(out)}
</svg>
"""


def main():
    target = Path(sys.argv[1]) if len(sys.argv) > 1 else Path(__file__).parents[1] / ".github/banner"
    target.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        faces = {}
        for name, path in FONTS.items():
            file = Path(tmp) / f"{name}.ttf"
            urllib.request.urlretrieve(f"https://raw.githubusercontent.com/google/fonts/{path}", file)
            faces[name] = Face(file)
        kind = Type(faces)
        for lang in TEXT:
            for scheme, color in SCHEMES.items():
                (target / f"{lang}-{scheme}.svg").write_text(draw(kind, lang, color), encoding="utf-8")


main()
