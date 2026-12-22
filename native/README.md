# C++17 像素加速模块

游戏的标准 Windows x64 构建直接链接随源码附带的 `pixels_windows_amd64.syso`。运行时无需加载单独的动态库。常规编译只需要 Go，使用 `-tags purego` 时改用可读的 Go 参考实现。

## 重新编译

仅在改动 `pixels.cpp`、希望自行生成目标文件时才需要 LLVM Clang。本次使用 Clang 19.1.7。目标是 Windows x64，代码仅使用 x86-64 基线 SSE2 内在函数。

- Windows 中运行 `native\Build-Native.cmd`。如果 Clang 不在 PATH 中，可将环境变量 CXX 指向 clang++.exe。
- Linux 中从项目根目录运行 `CXX=clang++-19 sh native/build.sh`，将同一份源码交叉编译为 Win64 COFF 目标文件。
- 返回项目根目录，用原项目的构建命令重新编译游戏，目标文件会自动嵌入 EXE。

## 实现与验证

`orbit_convert` 将每帧的 RGBA 数据按 4 像素为一组转换为 Windows DIB 使用的 BGRA，并单独处理一行末尾不足 4 个的像素。它直接读写整个帧缓冲区，行距可包含额外像素。输入和输出缓冲区必须分开。

`orbit_shade` 为菜单生成深色渐变。预先计算并缓存两种分辨率使用的固定点权重，按行访问连续内存，并用 SSE2 的 16 位乘法和饱和打包处理四个像素。只修改左侧覆盖区。

`orbit_panel` 在半透明弹窗和平铺面板中混合背景。每次调用处理至少 8192 个整像素，色值和透明度先展开为独立的 16 位分量，逐行计算。倾斜边缘和亚像素边界仍由原有的抗锯齿逻辑处理。

`perf_windows_amd64.s` 只提供静态符号的地址。Go 通过 `syscall.SyscallN` 在标准 Win64 栈上调用这三种函数。所有原生函数均同步执行，无堆分配，不保留参数地址。

在 Windows x64 的项目目录运行以下命令可对比本机使用 C++ 和上一版逐列混色、双像素转换的耗时。该测试只度量两个像素处理步骤。Linux 版本默认执行 Go 回退实现。

```powershell
go test -run "^Test(PixelKernels|PanelPixels|PanelAntialias)$" -count=1 -v
go test -run "^$" -bench "^BenchmarkPixels$" -benchtime=500ms -count=3
```

覆盖 910 × 512 片头、720p、1080p、非四倍数宽度、行尾填充和非对齐起点，并与 Go 逐像素结果进行完整比对。
