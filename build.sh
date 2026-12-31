#!/bin/bash
set -eu
cd "$(dirname "$0")"
app=dist/EasySession.app
mkdir -p dist
if [[ -e "$app" ]]; then
    previous=$(mktemp -d dist/previous.XXXXXXXX)
    mv "$app" "$previous/"
    echo "Previous build preserved in $previous"
fi
mkdir -p "$app/Contents/"{MacOS,Resources,Helpers}
cat > "$app/Contents/Info.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundleIdentifier</key><string>local.sessionrelay.mac</string>
<key>CFBundleDisplayName</key><string>EasySession</string>
<key>CFBundleName</key><string>EasySession</string>
<key>CFBundleExecutable</key><string>EasySession</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>4.1.0</string>
<key>CFBundleVersion</key><string>37</string>
<key>LSMinimumSystemVersion</key><string>14.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
EOF
export CGO_ENABLED=1 GOARCH=arm64 MACOSX_DEPLOYMENT_TARGET=14.0
go build -tags sqlite_fts5 -trimpath -buildvcs=false -mod=readonly -o "$app/Contents/Helpers/easysession" ./cmd/easysession
codesign --force --sign - "$app/Contents/Helpers/easysession"
cp LICENSE "$app/Contents/Resources/LICENSE"
notices="$app/Contents/Resources/ThirdPartyNotices.txt"
# Optional private build input. Never fetch or redistribute third-party
# artwork by default. Verify the unmodified Anthropic Claude Code extension
# 2.1.358 resources/claude-logo.svg before signing the bundle.
if [[ -n "${EASYSESSION_CLAUDE_CODE_ICON:-}" ]]; then
    icon="$app/Contents/Resources/ClaudeCode.svg"
    cp "$EASYSESSION_CLAUDE_CODE_ICON" "$icon"
    echo "a3101f3047a119aa11825ad9369510f0c472428c8c52d420e31bc62db44a8364  $icon" | LC_ALL=C shasum -a 256 -c -
    echo "Claude Code artwork © Anthropic PBC. All rights reserved. No endorsement or affiliation." >> "$notices"
fi
for module in github.com/klauspost/compress github.com/mattn/go-sqlite3; do
    dir=$(go list -m -f '{{.Dir}}' "$module")
    echo "$module" >> "$notices"
    cat "$dir/LICENSE" >> "$notices"
    if [[ "$module" == github.com/klauspost/compress ]]; then
        cat "$dir/internal/snapref/LICENSE" "$dir/zstd/internal/xxhash/LICENSE.txt" >> "$notices"
    fi
done
goroot=$(go env GOROOT)
go_license="$goroot/LICENSE"
if [[ ! -f "$go_license" ]]; then go_license="$goroot/../LICENSE"; fi
cat "$go_license" >> "$notices"
mkdir -p lab/AppIcon.iconset
swift macos/Icon.swift
iconutil -c icns lab/AppIcon.iconset -o "$app/Contents/Resources/AppIcon.icns"
swiftc -target arm64-apple-macosx14.0 -parse-as-library macos/Restart.swift macos/Batch.swift macos/Relay.swift macos/Studio.swift macos/ListPreview.swift macos/Journey.swift macos/History.swift macos/HistoryLoader.swift macos/EventPanel.swift macos/SummaryStep.swift macos/Theme.swift -o "$app/Contents/MacOS/EasySession"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"
