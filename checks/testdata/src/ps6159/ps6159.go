package ps6159

// Owner issue #857 shape: every lane merges all 64 outputs, lane 0 writes.
const merge = /* want "GPU kernel attn_pass2 computes lane-private vector o\\[64\\] in every lane but only lane 0 writes it" */ `#include <metal_stdlib>
using namespace metal;
kernel void attn_pass2(device const float *part [[buffer(0)]], device float *out [[buffer(1)]],
                       uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    float o[64];
    for (uint d = 0; d < 64; ++d) { o[d] = 0; }
    for (uint c = 0; c < 8; ++c) {
        for (uint d = 0; d < 64; ++d) { o[d] += part[c * 64 + d]; }
    }
    if (lane == 0) {
        for (uint d = 0; d < 64; ++d) { out[tg.x * 64 + d] = o[d]; }
    }
}
`

// --- negatives ---

// Lanes own their dimensions already.
const owned = `#include <metal_stdlib>
using namespace metal;
kernel void attn_owned(device const float *part [[buffer(0)]], device float *out [[buffer(1)]],
                       uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    float o[2];
    for (uint d = 0; d < 2; ++d) { o[d] = part[lane * 2 + d]; }
    for (uint d = 0; d < 2; ++d) { out[tg.x * 64 + lane * 2 + d] = o[d]; }
}
`

// Every lane writes the array (no lane-zero guard).
const unguarded = `#include <metal_stdlib>
using namespace metal;
kernel void attn_all(device const float *part [[buffer(0)]], device float *out [[buffer(1)]],
                     uint lane [[thread_index_in_simdgroup]], uint3 tg [[threadgroup_position_in_grid]]) {
    float o[64];
    for (uint d = 0; d < 64; ++d) { o[d] = part[d]; }
    for (uint d = 0; d < 64; ++d) { out[(tg.x * 32 + lane) * 64 + d] = o[d]; }
}
`
