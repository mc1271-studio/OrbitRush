// Orbit Rush • Win64 独立像素处理。只使用 x86-64 基线 SSE2 指令，无 CRT、堆分配或外部 DLL。
// 颜色常量、行宽与目标 DIB 像素顺序见 perf.go 和 host_windows.go。
#include <emmintrin.h>

using Pixel = unsigned int;
using Weight = unsigned short;
static_assert(sizeof(Pixel) == 4 && sizeof(Weight) == 2);

static inline __m128i load(const void* src) {
    return _mm_loadu_si128(static_cast<const __m128i*>(src));
}
static inline void store(void* dst, __m128i value) {
    _mm_storeu_si128(static_cast<__m128i*>(dst), value);
}

// 每组处理四个像素。保留 G 与 A，按通道交换 R 和 B。stride 的单位是像素。
extern "C" void orbit_convert(Pixel* __restrict dst, const Pixel* __restrict src,
                              unsigned stride, unsigned height, unsigned width, unsigned maskByte) {
    const auto mask = _mm_set1_epi32(maskByte);
    for (unsigned y = 0; y < height; ++y) {
        unsigned x = 0;
        for (; x + 4 <= width; x += 4) {
            const auto v = load(src+x);
            const auto d = _mm_and_si128(_mm_xor_si128(v,_mm_srli_epi32(v,16)),mask);
            store(dst+x,_mm_xor_si128(v,_mm_or_si128(d,_mm_slli_epi32(d,16))));
        }
        for (; x < width; ++x) {
            const auto v = src[x];
            const auto d = (v ^ (v >> 16)) & 0xffu;
            dst[x] = v ^ d ^ (d << 16);
        }
        src += stride;
        dst += width;
    }
}

// Q8 权重混合。((原通道 - 背景通道) * 权重 + 背景通道 * 256) 的结果在 0..65280。
// 使用 16 位低乘与模加，保证和 Go 逐通道无符号计算逐字节相同。
static inline __m128i shade_pair(__m128i v, const Weight* weights, __m128i tint, __m128i offset) {
    return _mm_srli_epi16(_mm_add_epi16(offset,
        _mm_mullo_epi16(_mm_sub_epi16(v,tint),load(weights))),8);
}
extern "C" void orbit_shade(Pixel* pixels, const Weight* weights,
                            unsigned stride, unsigned height, unsigned width, long long rgba16, long long bias) {
    const auto offset = _mm_set1_epi64x(bias);
    const auto tint = _mm_set1_epi64x(rgba16);
    const auto zero = _mm_setzero_si128();
    for (unsigned y = 0; y < height; ++y) {
        unsigned x = 0;
        for (; x + 4 <= width; x += 4) {
            const auto v = load(pixels+x);
            const auto lo = shade_pair(_mm_unpacklo_epi8(v,zero),weights+4*x,tint,offset);
            const auto hi = shade_pair(_mm_unpackhi_epi8(v,zero),weights+4*x+8,tint,offset);
            store(pixels+x,_mm_packus_epi16(lo,hi));
        }
        for (; x < width; ++x) {
            const Pixel w = weights[4*x], a = 256-w;
            const Pixel v = pixels[x];
            const auto rb = (((v&0xff00ff)*w + 0x210004*a)>>8)&0xff00ff;
            const auto g  = (((v&0x00ff00)*w + 0x000d00*a)>>8)&0x00ff00;
            pixels[x] = 0xff000000 | rb | g;
        }
        pixels += stride;
    }
}

// 舱库、登录窗口、暂停框等大块半透明面板。每次只处理四角斜边以内的整行，
// 预展开的 16 位乘数和偏置在整个矩形内相同，透明度与界面 blend 路径一致。
// 颜色权重在 Go 端按 RGBA 顺序准备，最后一个分量为 0*alpha + 255*256。
extern "C" void orbit_panel(Pixel* pixels, unsigned stride, unsigned height, unsigned width,
                            long long weights, long long bias) {
    const auto gain = _mm_set1_epi64x(weights);
    const auto offset = _mm_set1_epi64x(bias);
    const auto zero = _mm_setzero_si128();
    const auto pair = [gain,offset](__m128i value) {
        return _mm_srli_epi16(_mm_add_epi16(offset,_mm_mullo_epi16(value,gain)),8);
    };
    for (unsigned y=0; y<height; ++y) {
        unsigned x=0;
        for (; x+4<=width; x+=4) {
            const auto v = load(pixels+x);
            const auto lo = pair(_mm_unpacklo_epi8(v,zero));
            const auto hi = pair(_mm_unpackhi_epi8(v,zero));
            store(pixels+x,_mm_packus_epi16(lo,hi));
        }
        for (; x<width; ++x) {
            const auto v = _mm_cvtsi32_si128(pixels[x]);
            const auto lo = pair(_mm_unpacklo_epi8(v,zero));
            pixels[x] = _mm_cvtsi128_si32(_mm_packus_epi16(lo,lo));
        }
        // 传入的矩形可以从最后一行的非零偏移处结束。
        if (y+1<height) {
            pixels += stride;
        }
    }
}
