#!/usr/bin/env bash
# Regenerates the embedded IEEE MAC address registry used for vendor lookups.
#
# The registry changes as new blocks are assigned, so refresh it occasionally
# and commit the result. Output: internal/scanner/oui.txt.gz
#
# The IEEE publishes three lists. MA-L blocks are identified by the first 6 hex
# digits of an address. Some MA-L blocks belong to the IEEE itself and are split
# into smaller blocks sold to other companies: MA-M (7 digits) and MA-S
# (9 digits). F0:12:04, for example, is split into 16 MA-M blocks, and
# F0:12:04:C is Fairphone's. All three are needed.
set -euo pipefail

BASE="https://standards-oui.ieee.org"
OUT="internal/scanner/oui.txt.gz"
TMP="$(mktemp -d -t oui.XXXXXX)"
trap 'rm -rf "$TMP"' EXIT

for list in oui/oui.csv oui28/mam.csv oui36/oui36.csv; do
  echo "Downloading $BASE/$list"
  curl -sfL --max-time 180 "$BASE/$list" -o "$TMP/$(basename "$list")"
done

echo "Building $OUT"
python3 - "$OUT" "$TMP/oui.csv" "$TMP/mam.csv" "$TMP/oui36.csv" <<'PY'
import csv, gzip, re, sys

out, srcs = sys.argv[1], sys.argv[2:]
rows = []
for src in srcs:
  with open(src, newline='', encoding='utf-8', errors='replace') as fh:
    for r in csv.DictReader(fh):
        prefix = (r.get('Assignment') or '').strip().upper()
        name = ' '.join((r.get('Organization Name') or '').split())
        if not prefix or not name:
            continue
        if not re.fullmatch(r'[0-9A-F]{6}|[0-9A-F]{7}|[0-9A-F]{9}', prefix):
            continue
        if name.lower() in ('private', 'ieee registration authority'):
            continue
        rows.append((prefix, name))

# A failed or truncated download would otherwise ship a smaller registry.
counts = {n: sum(1 for p, _ in rows if len(p) == n) for n in (6, 7, 9)}
print(f"  MA-L {counts[6]}, MA-M {counts[7]}, MA-S {counts[9]}")
if counts[6] < 30000 or counts[7] < 3000 or counts[9] < 3000:
    sys.exit("registry looks incomplete; not writing it")

rows.sort()
with gzip.open(out, 'wt', encoding='utf-8', compresslevel=9) as fh:
    fh.write('\n'.join(f'{p}\t{n}' for p, n in rows) + '\n')

print(f"  {len(rows)} entries")
PY

echo "Done. Commit $OUT to embed it in the binary."
