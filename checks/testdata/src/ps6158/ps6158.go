package ps6158

// Owner issue #864 shape: Q8 activation staging in a Metal kernel.
const staging = /* want "Metal kernel quantize_q8 stages 8-bit integer activations" */ `#include <metal_stdlib>
using namespace metal;
kernel void quantize_q8(device const float *x [[buffer(0)]], device char *q [[buffer(1)]],
                        uint i [[thread_position_in_grid]]) {
    float inv = 127.0f;
    q[i] = (char)rint(x[i] * inv);
}
`

const intDot = /* want "Metal kernel q8_dot stages 8-bit integer activations" */ `#include <metal_stdlib>
using namespace metal;
kernel void q8_dot(device const char4 *a [[buffer(0)]], device const char4 *b [[buffer(1)]],
                   device int *y [[buffer(2)]], uint i [[thread_position_in_grid]]) {
    y[i] = dot(char4(a[i]), b[i]);
}
`

// --- negatives ---

// Float activations consumed directly.
const floatDot = `#include <metal_stdlib>
using namespace metal;
kernel void q4_dot(device const float4 *x [[buffer(0)]], device const float4 *w [[buffer(1)]],
                   device float *y [[buffer(2)]], uint i [[thread_position_in_grid]]) {
    y[i] = dot(x[i], w[i]);
}
`

// CUDA has DP4A-class integer dot instructions: out of scope.
const cudaQuant = `__global__ void quantize_q8(const float *x, signed char *q) {
    int i = threadIdx.x;
    q[i] = (char)rint(x[i] * 127.0f);
    __shfl_down_sync(0xffffffff, i, 1);
}
`
