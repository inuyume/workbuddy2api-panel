#!/usr/bin/env sh
# 从源码构建：先生成面板前端产物，再编译 Go 二进制（与 Dockerfile / CI 同口径）。
set -eu
cd "$(dirname "$0")"
npm ci --prefix internal/panel/web --no-audit --no-fund
npm run build --prefix internal/panel/web
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o wb2api ./cmd/server
echo "已生成 wb2api（面板前端已嵌入）"
