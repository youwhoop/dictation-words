#!/usr/bin/env bash
# 一键编译配套工具链（Rust + Go）。产物只在 tools/ 下，不影响 app/ 与 APK。
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"

echo "[1/2] 编译 Rust dictation-core ..."
cd "$HERE/rust/dictation-core"
cargo build --release --offline
cp target/release/dictation-core "$HERE/dictation-core"
echo "      -> $HERE/dictation-core"

echo "[2/2] 编译 Go dictation-ops ..."
cd "$HERE/go/dictation-ops"
GO111MODULE=on CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$HERE/dictation-ops" .
echo "      -> $HERE/dictation-ops"

echo "完成。运行 python3 $HERE/verify.py 做三方一致性验证。"
