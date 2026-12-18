#!/usr/bin/env bash
# 构建 GPT Image Playground（CookSleep/gpt_image_playground，MIT）的 sub2api 嵌入版，
# 产物写入 frontend/public/creator/image/，随 sub2api 前端一起打包进二进制。
#
# 用法：tools/image-playground/build.sh [commit]
# 升级上游：改下面的 UPSTREAM_COMMIT，重新运行；补丁冲突时在临时目录里修好后
#           用 `git diff > tools/image-playground/sub2api.patch` 更新补丁。
set -euo pipefail

UPSTREAM_REPO="https://github.com/CookSleep/gpt_image_playground.git"
UPSTREAM_COMMIT="${1:-7e05fb8892af1897884040b9645ea31ace3fa1f4}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PATCH="$ROOT/tools/image-playground/sub2api.patch"
OUT="$ROOT/frontend/public/creator/image"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

echo ">> 拉取上游 $UPSTREAM_COMMIT"
git -C "$WORK" init -q src
git -C "$WORK/src" remote add origin "$UPSTREAM_REPO"
git -C "$WORK/src" fetch -q --depth 1 origin "$UPSTREAM_COMMIT"
git -C "$WORK/src" checkout -q FETCH_HEAD

echo ">> 应用 sub2api 补丁"
git -C "$WORK/src" apply "$PATCH"

echo ">> 安装依赖并构建"
cd "$WORK/src"
npm ci --no-audit --no-fund --ignore-scripts
VITE_SUB2API_EMBED=true \
VITE_SHOW_CONFIG_CHANGE_DIALOG=false \
VITE_DEFAULT_UI_FONT=system \
VITE_DEFAULT_MONO_FONT=system \
  npm run build

echo ">> 写入 $OUT"
rm -rf "$OUT"
mkdir -p "$OUT"
cp -R dist/. "$OUT/"
# 嵌入版默认使用系统字体，内置字体只在「本地字体源」模式下加载，删掉以减小体积（约 30MB）
find "$OUT/assets" -type f \( -name 'HarmonyOS_Sans_*' -o -name 'MapleMono-*' \) -delete
# 上游公告媒体与 SEO 文件在嵌入版中用不到
rm -rf "$OUT/announcements" "$OUT/og-preview.jpg" "$OUT/og-preview.en.jpg" "$OUT/robots.txt" "$OUT/sitemap.xml" "$OUT/sw.js"
# 保留上游许可证与第三方许可
cp LICENSE "$OUT/LICENSE.txt"
echo "$UPSTREAM_COMMIT" > "$OUT/UPSTREAM_COMMIT"

du -sh "$OUT"
echo ">> 完成"
