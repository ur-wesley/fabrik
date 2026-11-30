"""FontForge half of build-ligature-fonts.py: run Ligaturizer on one Plex weight.

Runs inside FontForge's Python (`fontforge -lang=py -script`), not uvx:

    fontforge -lang=py -script ligaturize-plex.py <plex.woff2> <Ligaturizer dir> <FiraCode.otf> <out.ttf>

Ligaturizer (github.com/ToxicFrog/Ligaturizer) copies Fira Code's ligatures into
another font, but it assumes a monospace target: each ligature is scaled to one
`m` width and the replaced characters become space-width spacers. In
proportional IBM Plex that overlaps the preceding text. So this uses
Ligaturizer's own LigatureCreator and only re-fits each ligature afterwards:
the spacers keep the advance of the character they replace, and the Fira glyph
is stretched over exactly the width the plain characters had (and slanted for
italics). Text therefore never changes width when a ligature forms.

Only ligatures made entirely of the punctuation Ligaturizer itself enables by
default are copied (no `www`, `0xF` or bracket ligatures).
"""

import math
import sys

import fontforge
import psMat

# The characters Ligaturizer enables by default (ligatures.py, first entry).
# Must match SAFE_CHARS in build-ligature-fonts.py.
SAFE = {
    "ampersand", "asciicircum", "asciitilde", "asterisk", "backslash", "bar",
    "colon", "equal", "exclam", "greater", "hyphen", "less", "numbersign",
    "percent", "period", "plus", "question", "semicolon", "slash", "underscore",
}


def main():
    src, lig_dir, fira_path, out = sys.argv[1:5]
    sys.path.insert(0, lig_dir)
    from ligaturize import LigatureCreator
    from ligatures import ligatures

    font = fontforge.open(src)
    fira = fontforge.open(fira_path)
    slant = math.radians(-font.italicangle)

    class ProportionalLigatureCreator(LigatureCreator):
        def correct_ligature_width(self, glyph):
            pass  # re-fitted in add_ligature, once the input characters are known

        def add_ligature(self, input_chars, firacode_ligature_name):
            before = self._lig_counter
            LigatureCreator.add_ligature(self, input_chars, firacode_ligature_name)
            if self._lig_counter == before:
                return  # not present in this Fira Code version
            n = self._lig_counter
            widths = [self.font[c].width for c in input_chars]
            for i, w in enumerate(widths[:-1]):
                self.font["CR.{}.{}".format(n, i)].width = w

            # Fira draws a k-character ligature over [-(k-1)*cell, cell] with a
            # one-cell advance. Map that onto the plain characters' span.
            glyph = self.font["lig.{}".format(n)]
            k, cell, total = len(input_chars), glyph.width, sum(widths)
            glyph.transform(psMat.translate((k - 1) * cell, 0))
            glyph.transform(psMat.scale(float(total) / (k * cell), 1.0))
            glyph.transform(psMat.translate(-(total - widths[-1]), 0))
            if slant:
                glyph.transform(psMat.skew(slant))
            glyph.width = widths[-1]

    creator = ProportionalLigatureCreator(
        font, fira, scale_character_glyphs_threshold=0.1, copy_character_glyphs=False
    )
    specs = [
        spec
        for spec in ligatures
        if spec["firacode_ligature_name"] is not None and set(spec["chars"]) <= SAFE
    ]
    for spec in sorted(specs, key=lambda s: len(s["chars"])):
        creator.add_ligature(spec["chars"], spec["firacode_ligature_name"])

    font.upos += font.uwidth  # Ligaturizer's workaround for a FontForge generate() bug
    font.generate(out)
    print("{}: {} ligatures".format(out, creator._lig_counter))


main()
