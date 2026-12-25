#!/bin/sh
# Build the Kindle Photo Frame binary and the install zip.
# Needs Go 1.26 or newer (https://go.dev/dl/).
set -eu
cd "$(dirname "$0")/.."
GO=${GO:-go}

BIN=kual/kindle-photo-frame/bin/kindle-photo-frame
mkdir -p dist

echo "==> running host tests"
"$GO" test ./...

echo "==> building static 32-bit ARM binary"
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
    "$GO" build -trimpath -ldflags '-s -w' -o "$BIN" ./cmd/kindle-photo-frame
chmod 755 "$BIN" kual/kindle-photo-frame/bin/kindle-photo-frame.sh

echo "==> staging install tree (extract at /mnt/us/)"
STAGE=dist/kindle-photo-frame-install
rm -rf "$STAGE" dist/kindle-photo-frame-install.zip
mkdir -p "$STAGE/extensions/kindle-photo-frame/bin" "$STAGE/documents"
cp kual/kindle-photo-frame/config.xml kual/kindle-photo-frame/menu.json "$STAGE/extensions/kindle-photo-frame/"
cp kual/kindle-photo-frame/bin/kindle-photo-frame kual/kindle-photo-frame/bin/kindle-photo-frame.sh "$STAGE/extensions/kindle-photo-frame/bin/"
chmod 755 "$STAGE/extensions/kindle-photo-frame/bin/kindle-photo-frame" "$STAGE/extensions/kindle-photo-frame/bin/kindle-photo-frame.sh"
# Library entry (KPM-style scriptlet): appears in the Kindle library and starts the app.
cp "kpm/Kindle Photo Frame.sh" "$STAGE/documents/"
chmod 644 "$STAGE/documents/"*.sh

echo "==> packaging install zip"
if command -v zip >/dev/null 2>&1; then
    (cd "$STAGE" && zip -qr "../kindle-photo-frame-install.zip" extensions documents)
else
    python3 - <<'PY'
import os, zipfile
stage = "dist/kindle-photo-frame-install"
with zipfile.ZipFile("dist/kindle-photo-frame-install.zip", "w", zipfile.ZIP_DEFLATED) as z:
    for root, _, files in os.walk(stage):
        for name in files:
            p = os.path.join(root, name)
            arc = os.path.relpath(p, stage)
            info = zipfile.ZipInfo(arc)
            info.external_attr = (0o755 if name == "kindle-photo-frame" or name.endswith(".sh") else 0o644) << 16
            with open(p, "rb") as f:
                z.writestr(info, f.read(), zipfile.ZIP_DEFLATED)
PY
fi

echo "==> done"
ls -l "$BIN" dist/kindle-photo-frame-install.zip
if command -v file >/dev/null 2>&1; then
    file "$BIN"
fi
echo
echo "Extract dist/kindle-photo-frame-install.zip at /mnt/us/ on the Kindle:"
echo "  /mnt/us/extensions/kindle-photo-frame/   the app (KUAL extension layout)"
echo "  /mnt/us/documents/Kindle Photo Frame.sh  library entry (tap to open the menu)"
