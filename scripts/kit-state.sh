#!/usr/bin/env bash
# Source this file, then call kit_state SOURCE SCRATCH.
# The caller owns SCRATCH and its cleanup.
kit_state() {
 COLLECTION_KIT="$1"
 COLLECTION_DRAFT=0
 if [[ ! -e "$COLLECTION_KIT/KIT.sha256" && ! -L "$COLLECTION_KIT/KIT.sha256" ]]; then
  COLLECTION_DRAFT=1
  echo 'collection kit is not sealed; checking a temporary copy with a generated digest' >&2
  cp -RP "$COLLECTION_KIT" "$2/kit"
  COLLECTION_KIT="$2/kit"
  python3 -I -B - "$COLLECTION_KIT" <<'PY'
from pathlib import Path
import hashlib
import sys
root = Path(sys.argv[1])
(root / 'KIT.sha256').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(root).as_posix() + '\n' for p in sorted(root.rglob('*')) if p.is_file() and not p.is_symlink()))
PY
 fi
}

# Print family and path pairs. Only an absent steering kit is optional.
active_kits() {
 local root="$1" family file kit
 for family in conformance steering; do
  file=kitpath.txt
  if [[ "$family" == steering ]]; then file=steering-kitpath.txt; fi
  kit=$(cat "$root/scripts/$file")
  if [[ "$family" == steering && ! -e "$root/$kit" && ! -L "$root/$kit" ]]; then continue; fi
  printf '%s %s\n' "$family" "$kit"
 done
}
