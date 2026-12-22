@echo off
setlocal
pushd "%~dp0.."
if not defined CXX set "CXX=clang++"
"%CXX%" --target=x86_64-w64-windows-gnu -std=c++17 -O3 -ffreestanding -fno-exceptions -fno-rtti -fno-stack-protector -fno-asynchronous-unwind-tables -mno-red-zone -fno-vectorize -fno-slp-vectorize -msse2 -Wall -Wextra -Werror -c native/pixels.cpp -o pixels_windows_amd64.syso
set "STATUS=%ERRORLEVEL%"
popd
exit /b %STATUS%
