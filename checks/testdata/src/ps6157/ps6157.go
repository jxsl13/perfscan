package ps6157

// Owner issue #852 shape: a forced full unroll copied into a Metal kernel.
const forced = /* want "GPU kernel matvec_q4k forces full loop unrolling" */ `#include <metal_stdlib>
using namespace metal;
kernel void matvec_q4k(device const uchar *w [[buffer(0)]], device float *y [[buffer(1)]],
                       uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    float acc = 0;
    #pragma clang loop unroll(full)
    for (short i = 0; i < 4; ++i) { acc += w[i]; }
    y[tg.x] = acc;
}
`

const cuda = /* want "GPU kernel dot forces full loop unrolling" */ `__global__ void dot(const float *x, float *y) {
    float acc = 0;
#pragma unroll
    for (int i = 0; i < 8; ++i) { acc += x[threadIdx.x * 8 + i]; }
    y[threadIdx.x] = __shfl_down_sync(0xffffffff, acc, 1);
}
`

// --- negatives ---

const partial = `#include <metal_stdlib>
using namespace metal;
kernel void matvec_partial(device const uchar *w [[buffer(0)]], device float *y [[buffer(1)]],
                           uint lane [[thread_index_in_simdgroup]]) {
    float acc = 0;
    #pragma clang loop unroll(4)
    for (short i = 0; i < 16; ++i) { acc += w[i]; }
    #pragma clang loop unroll(disable)
    for (short i = 0; i < 16; ++i) { acc += w[i]; }
    y[lane] = acc;
}
`

const commented = `#include <metal_stdlib>
using namespace metal;
kernel void matvec_commented(device const uchar *w [[buffer(0)]], device float *y [[buffer(1)]],
                             uint lane [[thread_index_in_simdgroup]]) {
    float acc = 0;
    // #pragma clang loop unroll(full)
    for (short i = 0; i < 4; ++i) { acc += w[i]; }
    y[lane] = acc;
}
`
