#!/usr/bin/env bash
# 下载皮卡鱼官方 Release 的引擎二进制与 NNUE 权重到 engine/ 目录。
# 依赖：curl + 7z 解压工具（macOS: brew install sevenzip；Debian/Ubuntu: apt install 7zip 或 p7zip-full）
set -euo pipefail

cd "$(dirname "$0")/.."
mkdir -p engine

# 找可用的 7z 命令
SEVENZIP=""
for c in 7zz 7z 7za; do
  if command -v "$c" >/dev/null 2>&1; then SEVENZIP="$c"; break; fi
done
if [ -z "$SEVENZIP" ]; then
  echo "错误：未找到 7z 解压工具。"
  echo "  macOS:         brew install sevenzip"
  echo "  Debian/Ubuntu: sudo apt install 7zip   (或 p7zip-full)"
  exit 1
fi

# 按平台选二进制（官方 Release 均为 universal 构建）
case "$(uname -s)" in
  Darwin) BIN_IN_ARCHIVE="Pikafish-MacOS-universal" ;;
  Linux)  BIN_IN_ARCHIVE="Pikafish-Linux-x86-64-universal" ;;
  *)      echo "错误：暂不支持的平台 $(uname -s)（Windows 请手动下载 Pikafish-Windows-x86-64-universal.exe）"; exit 1 ;;
esac

echo "查询最新 Release..."
ASSET_URL=$(curl -fsSL https://api.github.com/repos/official-pikafish/Pikafish/releases/latest \
  | grep -o '"browser_download_url": *"[^"]*\.7z"' | head -1 | sed 's/.*"\(https[^"]*\)"/\1/')
if [ -z "$ASSET_URL" ]; then
  echo "错误：未找到 Release 资产，请手动访问 https://github.com/official-pikafish/Pikafish/releases"
  exit 1
fi

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
echo "下载 $ASSET_URL ..."
curl -fL -o "$TMP/pikafish.7z" "$ASSET_URL"

echo "解压引擎与权重..."
"$SEVENZIP" e -y "$TMP/pikafish.7z" -o"$TMP/out" "$BIN_IN_ARCHIVE" "pikafish.nnue" -r >/dev/null

mv "$TMP/out/$BIN_IN_ARCHIVE" engine/pikafish
mv "$TMP/out/pikafish.nnue" engine/pikafish.nnue
chmod +x engine/pikafish

echo "完成：engine/pikafish + engine/pikafish.nnue"
engine/pikafish --help >/dev/null 2>&1 || true
printf 'uci\nquit\n' | engine/pikafish | grep 'id name' || {
  echo "警告：引擎自检未通过，请手动确认 engine/pikafish 可执行"; exit 1; }
