#!/bin/sh
# 把用户提供的原片头转为逐帧 JPEG，移除原声。Windows 客户端本身无需安装解码器。
set -eu
cd "$(dirname "$0")/.."
ffmpeg -v error -y -i buildtools/MC1271-Intro.mp4 -map 0:v -an -vf "scale=in_color_matrix=bt709:out_color_matrix=bt601:out_range=full" -pix_fmt yuvj420p -q:v 3 -threads 3 -f mjpeg assets/intro.mjpg
