import re
from pathlib import Path

text = Path(r"D:\任务\beetclip\main.go").read_text(encoding="utf-8")
pat = re.compile(r'"((?:[^"\\]|\\.)*)"')
found = []
for m in pat.finditer(text):
    s = m.group(1)
    if re.search(r"[一-鿿]", s):
        found.append(s)
seen = set()
out = []
for s in found:
    if s not in seen:
        seen.add(s)
        out.append(s)
for i, s in enumerate(out):
    print(f"{i:03d}|{s}")
print(f"TOTAL {len(out)}")
