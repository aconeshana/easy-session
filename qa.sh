#!/bin/bash
# Keep the original QA identity across builds and worktrees. Only run data rotates.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
case "${1:-}" in --prepare|--run) ;; *) echo "Usage: bash qa.sh --prepare | --run";exit 2;; esac
state="$HOME/Library/Application Support/EasySession-QA"
mkdir -p "$state/runs"
base="$state"
if [[ -f "$state/fixture-root" ]];then
  IFS= read -r base < "$state/fixture-root"
fi
[[ "$base" == /* && -d "$base" && -O "$base" && ! -L "$base" ]] || { echo 'QA root unavailable. Check fixture-root.';exit 1; }
name=EasyBatchFixture25
bundle=local.easybatch.fixture25
app="$base/$name.app"
src=dist/EasySession.app
field(){ plutil -extract "$2" raw "$1/Contents/Info.plist"; }
[[ "$(field "$src" CFBundleIdentifier)" == local.sessionrelay.mac ]]
codesign --verify --deep --strict "$src"
build="$(field "$src" CFBundleVersion)"
[[ "$build" =~ ^[0-9]+$ ]]
box=$(mktemp -d "$state/runs/build-$build.XXXXXXXX")
mkdir -p "$box/.claude/projects/demo" "$box/Live/Widget" "$box/Example/Other"
for folder in Live/Widget Live/Widget Missing/Widget Example/Other;do
  id=$(uuidgen | tr 'A-Z' 'a-z')
  file="$box/.claude/projects/demo/$id.jsonl"
  printf '{"type":"user","message":{"content":"Sample %s %s"}}' "$folder" "$RANDOM" >"$file"
  plutil -insert sessionId -string "$id" "$file"
  plutil -insert cwd -string "$box/$folder" "$file"
  plutil -convert json "$file"
done
{
  echo "build=$build"
  git rev-parse HEAD
  shasum -a 256 "$src/Contents/MacOS/EasySession" "$src/Contents/Helpers/easysession"
} >"$box/build.txt"
[[ ! -L "$app" ]]
if [[ -e "$app" ]];then
  [[ "$(field "$app" CFBundleIdentifier)" == "$bundle" && "$(field "$app" CFBundleName)" == "$name" ]]
  codesign --verify --deep --strict "$app"
  if ps -axo comm= | grep -F "/$name.app/Contents/MacOS/EasySession" >/dev/null;then echo 'Quit QA first.';exit 1;fi
fi
stage=$(mktemp -d "$base/.qa.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
next="$stage/$name.app"
ditto "$src" "$next"
info="$next/Contents/Info.plist"
plutil -replace CFBundleIdentifier -string "$bundle" "$info"
for key in CFBundleName CFBundleDisplayName;do plutil -replace "$key" -string "$name" "$info";done
codesign --force --sign - "$next"
codesign --verify --deep --strict "$next"
if [[ ! -e "$app" ]];then
  mv "$next" "$app"
elif ! diff -qr "$app" "$next" >/dev/null;then
  mv "$app" "$stage/previous.app"
  mv "$next" "$app" || { mv "$stage/previous.app" "$app" || trap - EXIT;exit 1; }
fi
echo "QA $app"
echo "Fixture $box"
if [[ "$1" == --run ]];then
  env HOME="$box" CFFIXED_USER_HOME="$box" "$app/Contents/MacOS/EasySession" >"$box/fixture.log" 2>&1
fi
