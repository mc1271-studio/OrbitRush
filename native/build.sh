#!/bin/sh
# 只在修改 pixels.cpp 时才需要重新生成目标文件。Clang 19 可直接交叉编译。
set -eu
cd "$(dirname "$0")/.."
"${CXX:-clang++}" --target=x86_64-w64-windows-gnu -std=c++17 -O3 -ffreestanding -fno-exceptions -fno-rtti -fno-stack-protector -fno-asynchronous-unwind-tables -mno-red-zone -fno-vectorize -fno-slp-vectorize -msse2 -Wall -Wextra -Werror -c native/pixels.cpp -o pixels_windows_amd64.syso
