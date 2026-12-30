#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
OUT_APK="$(cd "$ROOT_DIR/.." && pwd)/api-go/pkg/apkbuilder/template/installer-template.apk"

SDK_DIR="${ANDROID_HOME:?Set ANDROID_HOME to the Android SDK directory}"
BUILD_TOOLS="$(ls -d "$SDK_DIR"/build-tools/34.* "$SDK_DIR"/build-tools/35.* "$SDK_DIR"/build-tools/36.* 2>/dev/null | head -n 1)"
PLATFORM_JAR="$(ls "$SDK_DIR"/platforms/android-34/android.jar "$SDK_DIR"/platforms/android-36/android.jar 2>/dev/null | head -n 1)"

if [ -z "$BUILD_TOOLS" ] || [ -z "$PLATFORM_JAR" ]; then
  echo "Android SDK build-tools or android.jar not found in $SDK_DIR" >&2
  exit 1
fi

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

mkdir -p "$WORK/res_flat" "$WORK/classes" "$WORK/dex" "$WORK/gen" "$(dirname "$OUT_APK")"

# 1. Generate default 192x192 placeholder PNG icon if missing
if [ ! -f "$ROOT_DIR/res/mipmap-xxxhdpi/ic_launcher.png" ]; then
  mkdir -p "$ROOT_DIR/res/mipmap-xxxhdpi"
  python3 - <<PY
import struct, zlib
w, h = 192, 192
rows = bytearray()
for y in range(h):
    rows.append(0)
    for x in range(w):
        r = int(37 + (99 - 37) * x / w)
        g = int(99 + (102 - 99) * y / h)
        b = int(235 + (241 - 235) * (x + y) / (w + h))
        rows.extend((r, g, b, 255))
def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)
ihdr = struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)
png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(bytes(rows), 9)) + chunk(b"IEND", b"")
with open("$ROOT_DIR/res/mipmap-xxxhdpi/ic_launcher.png", "wb") as f:
    f.write(png)
PY
fi

# 2. Compile resources & link base APK with aapt2
"$BUILD_TOOLS/aapt2" compile --dir "$ROOT_DIR/res" -o "$WORK/res.zip"
"$BUILD_TOOLS/aapt2" link \
  -I "$PLATFORM_JAR" \
  --manifest "$ROOT_DIR/AndroidManifest.xml" \
  -A "$ROOT_DIR/assets" \
  -R "$WORK/res.zip" \
  --java "$WORK/gen" \
  -o "$WORK/base.apk"

# 3. Compile Java sources -> bytecode (Java 8 compatible) -> classes.dex via d8
javac \
  --release 8 \
  -classpath "$PLATFORM_JAR" \
  -d "$WORK/classes" \
  "$ROOT_DIR"/src/com/app/stubinstaller/*.java \
  "$WORK"/gen/com/app/stubinstaller/*.java

"$BUILD_TOOLS/d8" \
  --min-api 21 \
  --lib "$PLATFORM_JAR" \
  --output "$WORK/dex" \
  $(find "$WORK/classes" -name "*.class")

# 4. Add classes.dex into base.apk
cp "$WORK/base.apk" "$OUT_APK"
(cd "$WORK/dex" && zip -q -u "$OUT_APK" classes.dex)

echo "Built template APK: $OUT_APK ($(wc -c < "$OUT_APK") bytes)"
"$BUILD_TOOLS/aapt2" dump badging "$OUT_APK" | head -n 15
