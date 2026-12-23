import json
import os
import re
import sys
from fontTools.ttLib import TTFont

FONT_DIR = sys.argv[1]

def name_of(font, ids):
    for nid in ids:
        for rec in font["name"].names:
            if rec.nameID == nid and rec.platformID == 3:
                try:
                    return rec.toUnicode().strip()
                except Exception:
                    continue
        for rec in font["name"].names:
            if rec.nameID == nid and rec.platformID == 1:
                try:
                    return rec.toUnicode().strip()
                except Exception:
                    continue
    return ""

def install_name(fname):
    base, ext = os.path.splitext(fname)
    base = re.sub(r"\[[^\]]*\]", "-VF", base)
    base = re.sub(r"[^A-Za-z0-9._-]", "_", base)
    return base + ext.lower()

entries, licenses = [], {}
for fname in sorted(os.listdir(FONT_DIR)):
    if not fname.lower().endswith(".ttf"):
        continue
    path = os.path.join(FONT_DIR, fname)
    f = TTFont(path, lazy=True)
    family = name_of(f, (16, 1))
    sub = name_of(f, (17, 2))
    full = name_of(f, (4,))
    typo_family = name_of(f, (1,))
    variable = "fvar" in f
    weight = f["OS/2"].usWeightClass if "OS/2" in f else 400
    mono = bool(f["post"].isFixedPitch) if "post" in f else False
    cff = "CFF " in f or "CFF2" in f
    italic = bool(f["OS/2"].fsSelection & 1) if "OS/2" in f else False
    axes = [a.axisTag for a in f["fvar"].axes] if variable else []
    entries.append(dict(file=fname, install=install_name(fname), family=family, legacy_family=typo_family,
                        subfamily=sub, full=full, variable=variable, axes=axes, weight=weight,
                        italic=italic, mono=mono, outlines="cff" if cff else "ttf",
                        size=os.path.getsize(path)))
    lic = (name_of(f, (13,)), name_of(f, (14,)), name_of(f, (0,)))
    licenses.setdefault(family, lic)
    f.close()

with open(os.path.join(FONT_DIR, "manifest.json"), "w") as fh:
    json.dump(entries, fh, indent=1, ensure_ascii=False)
    fh.write("\n")

lines = ["Fonts bundled with the Herdr Windows setup.",
         "Each family keeps its own licence. Most are SIL Open Font License 1.1 (full text: OFL-1.1.txt).",
         "Orbitron Mono is a fixed-width derivative of Orbitron, built with the same licence.", ""]
for fam in sorted(licenses):
    d, u, c = licenses[fam]
    lines.append(f"{fam}")
    if c: lines.append(f"  {c[:200]}")
    if d:
        flat = re.sub(r"\s+", " ", d)[:300]
        lines.append("  " + flat)
    if u: lines.append(f"  {u}")
    lines.append("")
with open(os.path.join(FONT_DIR, "FONT-LICENSES.txt"), "w") as fh:
    fh.write("\n".join(lines))
print(len(entries), "fonts;", len(licenses), "families")
fams = sorted({e["family"] for e in entries})
print(fams)
