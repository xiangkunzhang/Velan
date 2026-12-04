#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${ROOT_DIR}/build/linux"
mkdir -p "${OUT_DIR}"

echo "Building Velan for Linux (amd64)..."
cd "${ROOT_DIR}"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "${OUT_DIR}/velan" .
cp "${ROOT_DIR}/assets/linux/velan.desktop" "${OUT_DIR}/velan.desktop"
cp "${ROOT_DIR}/assets/icon.png" "${OUT_DIR}/velan.png"
cp "${ROOT_DIR}/LICENSE" "${OUT_DIR}/LICENSE"
cp "${ROOT_DIR}/THIRD_PARTY_NOTICES.md" "${OUT_DIR}/THIRD_PARTY_NOTICES.md"

echo "Linux bundle ready at ${OUT_DIR}"
