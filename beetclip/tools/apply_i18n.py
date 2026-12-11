# -*- coding: utf-8 -*-
import json
from pathlib import Path

root = Path(r"D:\任务\beetclip")
pairs = json.loads((root / "tools" / "i18n_pairs.json").read_text(encoding="utf-8"))["pairs"]
path = root / "main.go"
src = path.read_text(encoding="utf-8")
missing = []
for old, new in pairs:
    if old not in src:
        missing.append(old)
    else:
        src = src.replace(old, new)
if '"github.com/beetclip/beetclip/locales"' not in src:
    src = src.replace(
        '"github.com/beetclip/beetclip/internal/store"',
        '"github.com/beetclip/beetclip/internal/store"\n\t"github.com/beetclip/beetclip/locales"',
    )
path.write_text(src, encoding="utf-8")
print("missing", len(missing))
for m in missing:
    print("MISS:", m)
