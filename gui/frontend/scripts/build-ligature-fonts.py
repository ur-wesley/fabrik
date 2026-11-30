"""Build the "Fabrik Ligatures" overlay fonts: IBM Plex + Fira Code ligatures.

IBM Plex has no programming ligatures (only `fi`). This patches them in with
Ligaturizer (github.com/ToxicFrog/Ligaturizer), which copies Fira Code's
ligatures into another font, then subsets the result down to the punctuation
those ligatures are made of and renames the family. index.css loads it first
in the sans/prose/dense font stacks, limited by `unicode-range` to that
punctuation, so letters and digits still come from Plex and the stored text
never changes (`->` is still `->` when copied).

Per weight:
  1. scripts/ligaturize-plex.py (FontForge) runs Ligaturizer, re-fitted for a
     proportional font.
  2. This script subsets to SAFE_CHARS + the ligature glyphs and renames.

Plex is OFL-1.1 with Reserved Font Name "Plex", so derived fonts must not use
that name, hence "Fabrik Ligatures". Fira Code is OFL-1.1 as well. OFL.txt next
to the output carries both notices.

Regenerate (outputs are committed; only needed when changing the ligatures):

    scoop install extras/fontforge          # or any FontForge with Python
    git clone --recursive https://github.com/ToxicFrog/Ligaturizer <lig>
    npm pack @ibm/plex-sans@2.0.0 @ibm/plex-sans-condensed@3.0.0   # then untar
    uvx --with brotli --from fonttools python scripts/build-ligature-fonts.py \
        <plex-sans>/fonts/complete/woff2 <plex-sans-condensed>/fonts/complete/woff2 <lig>
"""

from __future__ import annotations

import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from fontTools.subset import Options, Subsetter
from fontTools.ttLib import TTFont

HERE = Path(__file__).resolve().parent
OUT_DIR = HERE.parent / "src" / "assets" / "fonts"

# Punctuation Ligaturizer enables by default. Must match SAFE in
# ligaturize-plex.py and the unicode-range in index.css.
SAFE_CHARS = "&^~*\\|:=!>-<#%.+?;/_"

# (source dir key, Plex file, Fira Code weight, output file)
BUILDS = [
    ("sans", "IBMPlexSans-Regular.woff2", "Regular", "fabrik-ligatures-400.woff2"),
    ("sans", "IBMPlexSans-Italic.woff2", "Regular", "fabrik-ligatures-400-italic.woff2"),
    ("sans", "IBMPlexSans-Medium.woff2", "Medium", "fabrik-ligatures-500.woff2"),
    ("sans", "IBMPlexSans-SemiBold.woff2", "SemiBold", "fabrik-ligatures-600.woff2"),
    ("cond", "IBMPlexSansCondensed-Regular.woff2", "Regular", "fabrik-ligatures-condensed-400.woff2"),
    ("cond", "IBMPlexSansCondensed-Medium.woff2", "Medium", "fabrik-ligatures-condensed-500.woff2"),
    ("cond", "IBMPlexSansCondensed-SemiBold.woff2", "SemiBold", "fabrik-ligatures-condensed-600.woff2"),
]


def rename(font: TTFont) -> None:
    """Swap the Plex family name (OFL reserved) for ours in every name record.

    Plex's own suffixes ("Condensed", "Cond SmBld", ...) are kept as they are.
    """
    for rec in font["name"].names:
        text = rec.toUnicode()
        text = text.replace("IBM Plex Sans", "Fabrik Ligatures")
        text = text.replace("IBMPlexSans", "FabrikLigatures")
        rec.string = text


def ligaturize(fontforge: str, src: Path, lig_dir: Path, fira_weight: str, out: Path) -> None:
    fira = lig_dir / "fonts" / "fira" / "distr" / "otf" / f"FiraCode-{fira_weight}.otf"
    result = subprocess.run(
        [fontforge, "-lang=py", "-script", str(HERE / "ligaturize-plex.py"), str(src), str(lig_dir), str(fira), str(out)],
        capture_output=True,
        text=True,
    )
    if result.returncode != 0 or not out.exists():
        raise SystemExit(f"fontforge failed for {src.name}:\n{result.stdout}\n{result.stderr}")
    print("  " + result.stdout.strip().splitlines()[-1])


def subset(src: Path, dst: Path) -> None:
    font = TTFont(src)
    options = Options()
    options.glyph_names = True
    options.layout_features = ["calt", "kern"]
    options.name_IDs = ["*"]
    options.notdef_outline = True
    options.flavor = "woff2"
    subsetter = Subsetter(options)
    subsetter.populate(unicodes=[ord(c) for c in SAFE_CHARS])
    subsetter.subset(font)
    rename(font)
    font.flavor = "woff2"
    font.save(dst)
    print(f"  {dst.name}: {dst.stat().st_size} bytes")


def main() -> None:
    if len(sys.argv) != 4:
        raise SystemExit(__doc__)
    dirs = {"sans": Path(sys.argv[1]), "cond": Path(sys.argv[2])}
    lig_dir = Path(sys.argv[3]).resolve()
    fontforge = shutil.which("fontforge")
    if fontforge is None:
        raise SystemExit("fontforge not found on PATH")
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        for kind, src_name, fira_weight, out_name in BUILDS:
            ttf = Path(tmp) / (Path(out_name).stem + ".ttf")
            ligaturize(fontforge, dirs[kind] / src_name, lig_dir, fira_weight, ttf)
            subset(ttf, OUT_DIR / out_name)


if __name__ == "__main__":
    main()
