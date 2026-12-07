#!/usr/bin/env python3
"""Build the approved vector kit and offline guide from canonical outline data.

Run from any directory with Python 3; no imaging package or font is required.
"""

import base64
import html
import io
import json
from pathlib import Path
import re
import zipfile

ROOT = Path(__file__).resolve().parents[1]
GEOMETRY = ROOT / "frontend/src/components/brand/geometry.json"
OUTPUT = ROOT / "frontend/public/brand"
GUIDE = ROOT / "design/visual-identity.html"
geometry = json.loads(GEOMETRY.read_text())


def paths(layout):
    return "".join(
        f'<g transform="{layer["transform"]}"><path d="{geometry[layer["part"]]["path"]}" '
        'fill-rule="evenodd" stroke="none"/></g>'
        for layer in layout["layers"]
    )


def svg(variant, color):
    layout = geometry["layouts"][variant]
    title = f"RoostMail {variant} — {color}"
    return (
        '<svg xmlns="http://www.w3.org/2000/svg" '
        f'viewBox="0 0 {layout["width"]} {layout["height"]}" '
        f'width="{layout["width"]}" height="{layout["height"]}" '
        f'fill="{color}" role="img" aria-labelledby="title">\n'
        f'<title id="title">{html.escape(title)}</title>\n'
        '<desc>Approved perched-bird identity. All artwork and lettering are vector outlines.</desc>\n'
        f'{paths(layout)}\n</svg>\n'
    )


def replace_region(text, start, end, content):
    pattern = re.escape(start) + r"[\s\S]*?" + re.escape(end)
    updated, count = re.subn(pattern, lambda _: start + "\n" + content + "\n" + end, text)
    if count != 1:
        raise ValueError(f"Expected one generated region: {start}")
    return updated


def build():
    OUTPUT.mkdir(parents=True, exist_ok=True)
    assets = {}
    for variant in geometry["layouts"]:
        for color in ("black", "white"):
            name = f"roostmail-{variant}-{color}.svg"
            assets[name] = svg(variant, color)
    readme = (
        "RoostMail vector brand kit\n\n"
        "Approved: original Perch concept, 2026-12-02.\n"
        "Eight SVGs: symbol, wordmark, horizontal, and stacked; black and white.\n"
        "All lettering is outlined; no fonts, raster images, scripts, or external resources.\n"
        "Backgrounds are transparent. Place white artwork on a dark background.\n"
        "Keep proportions, envelope wing, eye, and perch. Do not stretch or recolor.\n"
        "Allow clear space at least equal to the bird's head around the artwork.\n"
        "Use the symbol for compact contexts and the horizontal logo for product headers.\n\n"
        "Canonical outlines: frontend/src/components/brand/geometry.json\n"
        "Rebuild: python3 scripts/build-brand-assets.py\n"
        "The original PNG is retained under design/logo-concepts/01-perch.png.\n"
    )
    archive = io.BytesIO()
    with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as kit:
        for name, content in {**assets, "README.txt": readme}.items():
            info = zipfile.ZipInfo(name, date_time=(2026, 12, 2, 0, 0, 0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o644 << 16
            kit.writestr(info, content)
    for name, content in assets.items():
        (OUTPUT / name).write_text(content)
    (OUTPUT / "README.txt").write_text(readme)
    (OUTPUT / "roostmail-brand-kit.zip").write_bytes(archive.getvalue())

    symbols = "\n".join(
        f'<symbol id="roostmail-{name}" viewBox="0 0 {layout["width"]} {layout["height"]}" '
        f'fill="currentColor" stroke="none">{paths(layout)}</symbol>'
        for name, layout in geometry["layouts"].items()
    )
    guide = GUIDE.read_text()
    guide = replace_region(guide, "<!-- BRAND SYMBOLS START -->", "<!-- BRAND SYMBOLS END -->", symbols)
    payload = json.dumps(assets, separators=(",", ":"))
    encoded_kit = base64.b64encode(archive.getvalue()).decode()
    downloads = (
        f"const brandAssets = {payload};\n"
        "document.querySelectorAll('[data-brand-download]').forEach(link => {\n"
        "  const name = link.dataset.brandDownload;\n"
        "  link.href = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(brandAssets[name]);\n"
        "  link.download = name;\n"
        "});\n"
        "const kitLink = document.querySelector('[data-brand-kit]');\n"
        f"kitLink.href = 'data:application/zip;base64,{encoded_kit}';\n"
        "kitLink.download = 'roostmail-brand-kit.zip';"
    )
    guide = replace_region(guide, "// BRAND DOWNLOADS START", "// BRAND DOWNLOADS END", downloads)

    # Match browser chrome: black by default, white for a dark color scheme.
    mark = geometry["mark"]
    scale = 52 / mark["width"]
    top = (64 - mark["height"] * scale) / 2
    icon = (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">\n'
        '<style>@media (prefers-color-scheme: dark) { path { fill: #ffffff; } }</style>\n'
        f'<path d="{mark["path"]}" fill="#000000" fill-rule="evenodd" '
        f'transform="translate(6 {top:.6f}) scale({scale:.6f})"/>\n</svg>\n'
    )
    (ROOT / "frontend/src/app/icon.svg").write_text(icon)
    favicon = 'data:image/svg+xml;base64,' + base64.b64encode(icon.encode()).decode()
    guide = re.sub(r'<link id="brand-favicon"[^>]*>',
                   f'<link id="brand-favicon" rel="icon" type="image/svg+xml" href="{favicon}">', guide)
    GUIDE.write_text(guide)
    (OUTPUT / "visual-identity.html").write_text(guide)
    print("Built eight outlined SVGs, deterministic ZIP, browser icon, and offline guide assets.")


if __name__ == "__main__":
    build()
