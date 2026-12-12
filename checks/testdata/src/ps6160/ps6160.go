package ps6160

// Owner issue #858 shape: split-K pass 1 writes partials, pass 2 merges.
const splitK = /* want "GPU kernel attn_merge merges partials partials that kernel attn_chunk materializes in device memory" */ `#include <metal_stdlib>
using namespace metal;
kernel void attn_chunk(device const half *k [[buffer(0)]], device float *partials [[buffer(1)]],
                       uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    partials[tg.x * 66 + lane] = float(k[lane]);
}
kernel void attn_merge(device const float *partials [[buffer(0)]], device float *out [[buffer(1)]],
                       uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    float acc = 0;
    for (uint c = 0; c < 16; ++c) { acc += partials[c * 66 + lane]; }
    out[tg.x * 32 + lane] = acc;
}
`

// --- negatives ---

// One kernel only.
const single = `#include <metal_stdlib>
using namespace metal;
kernel void attn_one(device const half *k [[buffer(0)]], device float *partials [[buffer(1)]],
                     uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    partials[tg.x * 66 + lane] = float(k[lane]);
}
`

// The consumer reads a differently named buffer.
const unrelated = `#include <metal_stdlib>
using namespace metal;
kernel void producer(device const half *k [[buffer(0)]], device float *partials [[buffer(1)]],
                     uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    partials[tg.x * 66 + lane] = float(k[lane]);
}
kernel void consumer(device const float *weights [[buffer(0)]], device float *out [[buffer(1)]],
                     uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    float acc = 0;
    for (uint c = 0; c < 16; ++c) { acc += weights[c * 66 + lane]; }
    out[tg.x * 32 + lane] = acc;
}
`
