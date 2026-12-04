#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

# Stage libmpv-2.dll into resources/windows-amd64/resources/player/ so mygo
# bundles it into both build/windows-amd64/resources/player/ and the NSIS installer.
STAGE_RES="resources/windows-amd64/resources/player"
cleanup() {
  rm -rf resources/windows-amd64
  rmdir resources 2>/dev/null || true
}
trap cleanup EXIT

WIN_DLL="${VELAN_WIN_LIBMPV:-}"
if [[ -z "$WIN_DLL" ]]; then
  for cand in "assets/windows/libmpv-2.dll" "assets/windows/mpv-2.dll"; do
    if [[ -f "$cand" ]]; then
      WIN_DLL="$cand"
      break
    fi
  done
fi

mkdir -p "$STAGE_RES"
if [[ -n "$WIN_DLL" && -f "$WIN_DLL" ]]; then
  echo "==> Staging $(basename "$WIN_DLL") into $STAGE_RES..."
  cp "$WIN_DLL" "${STAGE_RES}/libmpv-2.dll"
elif [[ -f "assets/windows/libmpv-2.dll.gz" ]]; then
  echo "==> Extracting assets/windows/libmpv-2.dll.gz into $STAGE_RES..."
  gzip -dc "assets/windows/libmpv-2.dll.gz" > "${STAGE_RES}/libmpv-2.dll"
else
  echo "warning: libmpv-2.dll(.gz) not found in assets/windows/; copy libmpv-2.dll into build/windows-amd64/resources/player/ before running on Windows." >&2
fi

BUILD_FLAGS=(-platform windows/amd64)
if [[ "${WITH_INSTALLER:-0}" != "1" ]]; then
  BUILD_FLAGS+=(-skip-installer)
fi

echo "==> Building Velan (windows/amd64, WITH_INSTALLER=${WITH_INSTALLER:-0}) via mygo..."
go tool mygo build "${BUILD_FLAGS[@]}" .

OUT_DIR="build/windows-amd64"
EXE="${OUT_DIR}/Velan.exe"
if [[ ! -f "$EXE" ]]; then
  echo "error: built executable not found at $EXE" >&2
  exit 1
fi

for inst in "${OUT_DIR}"/*-setup-*.exe; do
  if [[ -f "$inst" ]]; then
    mv "$inst" build/
  fi
done

echo "==> Packaging build/Velan-windows-amd64.zip..."
if command -v zip >/dev/null 2>&1; then
  (cd build && rm -f Velan-windows-amd64.zip && zip -rq Velan-windows-amd64.zip windows-amd64)
else
  powershell.exe -NoProfile -Command "Remove-Item -Force -ErrorAction SilentlyContinue build/Velan-windows-amd64.zip; Compress-Archive -Path build/windows-amd64 -DestinationPath build/Velan-windows-amd64.zip"
fi
echo "==> Done: $OUT_DIR and build/Velan-windows-amd64.zip"
