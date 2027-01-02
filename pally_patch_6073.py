import sys
from pathlib import Path

OLD = "for `amp`, `deepseek`, `goose`, and `omp` it adds none"
NEW = "for `amp`, `goose`, and `omp` it adds none"

for rel in ("skills/dagu/references/sandbox.md", "llms-full.txt"):
    p = Path(rel)
    text = p.read_text(encoding="utf-8")
    n = text.count(OLD)
    print(f"{rel}: {n} match(es) of the exception list")
    if n != 1:
        sys.exit(f"expected exactly one match in {rel}, got {n}")
    p.write_text(text.replace(OLD, NEW), encoding="utf-8", newline="")

for tmp in (".github/workflows/pally-tmp-6073.yml", "pally_patch_6073.py"):
    Path(tmp).unlink()
print("patched and temp files removed")
