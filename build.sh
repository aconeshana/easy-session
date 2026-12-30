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
mkdir -p "$app/Contents/"{MacOS,Resources}
cat > "$app/Contents/Info.plist" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundleIdentifier</key><string>local.sessionrelay.mac</string>
<key>CFBundleDisplayName</key><string>EasySession</string>
<key>CFBundleName</key><string>EasySession</string>
<key>CFBundleExecutable</key><string>EasySession</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>3.3.2</string>
<key>CFBundleVersion</key><string>11</string>
<key>LSMinimumSystemVersion</key><string>14.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
EOF
cp events33.py bridge.py sessions.py native.py library_ops.py recap.py desktop.py "$app/Contents/Resources/"
mkdir -p lab/AppIcon.iconset
swift Icon.swift
iconutil -c icns lab/AppIcon.iconset -o "$app/Contents/Resources/AppIcon.icns"
swiftc -target arm64-apple-macosx14.0 -parse-as-library Relay.swift Studio.swift Journey.swift History.swift EventPanel.swift -o "$app/Contents/MacOS/EasySession"
codesign --force --sign - "$app"
codesign --verify --strict "$app"
