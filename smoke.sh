#!/bin/bash
# Exercise the signed UI and helper against a fresh home without reading user history.
set -euo pipefail
cd "$(dirname "$0")"
box=$(mktemp -d)
export EASYSESSION_TEST_HOME="$box"
app=${1:-dist/EasySession.app}
"$app/Contents/MacOS/EasySession" --smoke
result="$box/Library/Application Support/SessionRelay/smoke.txt"
grep -F "status icon + quick filter OK | Catalog 0 | preview 2 | AG App fixture -> agy | 已撤回" "$result"
echo "Synthetic receipts: $box"
