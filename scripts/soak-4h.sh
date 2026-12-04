#!/usr/bin/env bash
set -euo pipefail

# 4-hour continuous playback & gateway stability soak test.
export VELAN_SOAK_DURATION="${VELAN_SOAK_DURATION:-4h}"
echo "Starting Velan 4h stability soak (VELAN_SOAK_DURATION=${VELAN_SOAK_DURATION})..."
go test -race -v -timeout 4h15m -run TestGatewaySoakStability ./internal/gateway/...
