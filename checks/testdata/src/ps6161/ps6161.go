package ps6161

// Owner issue #860 shape: RMSNorm reloads x after the reduction barrier.
const rmsnorm = /* want "GPU kernel rms_norm re-reads 1 read-only x\\[...\\] element expression\\(s\\) after a barrier" */ `#include <metal_stdlib>
using namespace metal;
kernel void rms_norm(device const float *x [[buffer(0)]], device float *y [[buffer(1)]],
                     constant uint &n [[buffer(2)]], threadgroup float *sums [[threadgroup(0)]],
                     uint lane [[thread_position_in_threadgroup]]) {
    float ss = 0;
    for (uint i = lane; i < n; i += 256) { ss += x[i] * x[i]; }
    sums[lane] = ss;
    threadgroup_barrier(mem_flags::mem_threadgroup);
    float scale = rsqrt(sums[0] / n);
    for (uint i = lane; i < n; i += 256) { y[i] = x[i] * scale; }
}
`

// --- negatives ---

// Writable buffer: the value can change across the barrier.
const writable = `#include <metal_stdlib>
using namespace metal;
kernel void inplace(device float *x [[buffer(0)]], constant uint &n [[buffer(1)]],
                    threadgroup float *sums [[threadgroup(0)]], uint lane [[thread_position_in_threadgroup]]) {
    float ss = 0;
    for (uint i = lane; i < n; i += 256) { ss += x[i] * x[i]; }
    sums[lane] = ss;
    threadgroup_barrier(mem_flags::mem_threadgroup);
    for (uint i = lane; i < n; i += 256) { x[i] = x[i] * sums[0]; }
}
`

// Different elements after the barrier.
const different = `#include <metal_stdlib>
using namespace metal;
kernel void shifted(device const float *x [[buffer(0)]], device float *y [[buffer(1)]],
                    threadgroup float *sums [[threadgroup(0)]], uint lane [[thread_position_in_threadgroup]]) {
    sums[lane] = x[lane];
    threadgroup_barrier(mem_flags::mem_threadgroup);
    y[lane] = x[lane + 256] * sums[0];
}
`
