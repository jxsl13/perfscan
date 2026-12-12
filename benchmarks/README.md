# perfscan micro-benchmarks

Every rule whose remedy can be expressed as an isolated micro-benchmark
ships one here: a `BenchmarkPSxxxx_Before` / `BenchmarkPSxxxx_After` pair
whose two arms are the check's documented Before/After shapes. They keep
the advice honest on current Go versions and current hardware — run

```bash
go test -bench . -benchmem ./benchmarks/
```

and compare arms with benchstat. CI executes every benchmark once
(`-benchtime=1x`) so the pairs always compile and run; timing claims are
for humans with benchstat, not for CI gates.

PS6132 is exempt from an isolated before/after pair: its remedy changes grouped
device-buffer ownership, optional architecture scratch and failure/synchronization
lifecycle. A host make toy cannot qualify selected-generation readback, recurrent
paths, backend capacity guards, public decode/prefill or complete retained bytes.
The documentation attributes the owner's same-binary constructor and public M2
campaigns; those measurements are not a universal runtime speedup claim.

For small allocation changes, use the opt-in diagnostic wrapper around the
existing PS2002 benchmark functions. It retains integer N, MemBytes, MemAllocs,
and each quotient/remainder after `testing.Benchmark` returns. This is diagnostic
evidence in addition to the original benchmark output; it is not a speedup claim.

```bash
go test -c -tags allocationdiagnostic -o /tmp/perfscan-allocation.test ./benchmarks
PERFSCAN_ALLOCATION_ARM=before /tmp/perfscan-allocation.test -test.run '^TestAllocationDiagnostic$' -test.benchtime=1024x
PERFSCAN_ALLOCATION_ARM=after /tmp/perfscan-allocation.test -test.run '^TestAllocationDiagnostic$' -test.benchtime=1024x
```

Predeclare the fixed count, campaign/pair IDs, GOMAXPROCS, environment, and
balanced arm/process order. Retain binary/source hashes, compiler options, every
raw output and exit status, including errors. Build byte-identical diagnostic
files with identical compiler options into separately pinned old/candidate
binaries. Run a contemporaneous identical-binary A/B negative-control phase
(both arms select `before`) and a separate matched old/candidate phase. Invoke
one arm per fresh process; do not run the benchmark wrapper concurrently with
other experiments. The commands above are single-invocation examples, not a
completed balanced campaign. Adapt the wrapper's function selection to the
project's existing benchmarks, preserving their measured bodies.

`benchmarkevidence.Run` requires fixed N >= 2 and a leaf benchmark: call the
subbenchmark's measured function directly rather than its `b.Run` parent.
The public API reports parent aggregates as N=1 and adds already-rounded child
allocation columns; Run rejects those aggregates instead of labeling them exact.
It rejects duration-based flags, unexpected N, nil callbacks,
failed benchmarks/subbenchmarks, and callbacks that exit via Fatal/FailNow/Goexit.
It checks failure/skip state after deferred cleanup and race checks complete.
Raw `runtime.Goexit` from cleanup is unsupported: a cleanup-only exit during the
initial probe can be invisible if a later measured run succeeds. Use cleanup
Error/Fatal for failures, which are propagated, and run suspect diagnostics in
isolated processes. This public-API limit prevents a blanket cleanup-exit claim.
Propagate its error with the enclosing test's Fatal as this wrapper does; never
publish a zero result as a successful measurement. The public Benchmark helper
hides its private failure log, so retain the enclosing invocation's rejection
and exit status. `FromResult` uses the aggregate fields even if custom reported
metrics override printed allocation columns. Totals above MaxInt64 are explicitly
rejected to preserve overflow-safe signed deltas across supported Go APIs.

Independently verify every total/quotient/remainder identity, fixed N, hashes,
pair completeness and order before analysis. `benchmarkevidence.PairedDelta`
validates equal N and identities, and returns candidate-minus-baseline integer
totals for one pair. Analyze paired deltas separately from differences of arm
medians. Neither unchanged rounded allocs/op nor nonsignificant rank tests
establish equivalence. Do not subtract observed control noise, relax gates, or
retrospectively promote a rejected candidate.

Allocation counters cover the entire Go process, including parallel workers and
background/runtime activity, not just the benchmark goroutine. External OS
processes do not directly allocate on that Go heap. Identical binaries can have
different exact totals: this does not identify the cause of a candidate's
difference. Allocation-site/size-class evidence is required before attributing a
surviving difference. This wrapper does not capture heap profiles, attribute
sites, orchestrate campaigns, or replace independent campaign verification.
Related owner issue: [#968](https://github.com/jxsl13/perfscan/issues/968).

Rules without a pair, and why:

- **PS1001–PS1005, PS1009** (per-element dispatch family): the cost lives in
  a project's accessor indirection; the fixture tensor here would benchmark
  its own toy dispatch, not yours. The documented wins come from the
  reference corpus; measure at your site.
- **PS3034, PS3059, PS3060, PS3063, PS3065** (parallelization family):
  results are core-count- and scheduler-dependent; a micro-benchmark
  asserting a speedup would be flaky by construction. Gate real conversions
  with the digest + `-race` procedure the checks document.
- **PS4002** (vectorized sibling): requires a SIMD kernel to compare against.
- **PS4008** (serial-dot matmul → ikj/axpy): the throughput win the rewrite
  targets comes from SIMD-vectorizing the axpy inner loop — which `gc` does NOT
  do. Measured across sizes (128/256/512, Apple M2 Pro, go1.26), the ikj form is
  ≈parity to the register-accumulating ijk form: modestly SLOWER at small /
  cache-resident sizes (the extra bounds-checked `c[i][j] +=` read-modify-writes
  outweigh the broken latency chain) and only ~3% faster once the matrix spills
  cache. A Before/After pair would misrepresent a size-dependent wash as a
  reliable speedup. The rewrite stays bit-identical and L3-opt-in as a structural
  pointer for codebases that DO vectorize downstream (asm/cgo/a BLAS call); the
  measured Go reality is documented in the check text.
- **PS5001**: deliberately un-benchmarked here — the check's own doc explains
  that the win evaporates on any memory-touching path; its evidence table
  lives in the check text.
- **PS6004**: a verification-gap advisory; there is nothing to time.
- **PS6141** (unamortized activation packing verification advisory): no isolated
  universal Before/After transform is claimed. Precision, shape, target and reuse
  lifetime determine whether packing, fusion or another project-specific boundary
  is preferable; a toy Go kernel would manufacture unrelated performance evidence.
  [Owner issue 835](https://github.com/jxsl13/perfscan/issues/835) reports an exact
  oracle-validated Apple M2 Pro Q4_K x Q8_K/I8MM candidate at M=1, N=4096, K=1024:
  established median 182032 ns/op versus packed median 208481 ns/op (about 0.87x),
  with one extra allocation. These are attributed owner observations, not locally
  reproduced benchmark results. Benchmark the complete conversion-and-consumer
  boundary at the actual shape and validate numeric/allocation/lifetime contracts.
  Synthetic/MIXED source tests prove detector obligations, not measured gain or
  observed activation-positive provenance. This non-autofix rule is intentionally
  not added to the autofix-only benchmark exemption allowlist.
- **PS6142** (unpinned FMA addend exactness advisory): the check guards
  bit-for-bit reproducibility of loop-carried two-product float updates across
  Go releases and architectures; it claims no speedup. Which product the
  compiler fuses depends on the toolchain and target, so a portable Before/After
  timing pair would measure nothing the finding is about.
  [Owner issue 837](https://github.com/jxsl13/perfscan/issues/837) reports that
  pinning the incumbent arm64 contraction with math.FMA was performance-neutral
  (median ratios 0.9959x to 0.9982x); these are attributed owner observations,
  not locally reproduced results. Validate object code and golden digests on
  every supported architecture instead.
- **PS6143** (toolchain-scoped NaN quieting advisory): whether the quieting is
  redundant depends on how the active Go release lowers the reference oracle on
  the target architecture, so a portable Go Before/After pair would time two
  kernels that differ only in semantics, not the toolchain-conditional property
  the finding is about.
  [Owner issue 836](https://github.com/jxsl13/perfscan/issues/836) reports a
  release-tagged Go 1.27 ARM64 NEON kernel at 1.518x (2,048 elements) down to a
  neutral memory-bound control; these are attributed owner observations on an
  assembly kernel, not locally reproduced results.
- **PS6144** (ARM64 tiny fixed-trip assembly loop advisory): the remedy is a
  hand edit of target assembly whose payoff depends on the decoder, branch
  predictor and instruction cache of the target core; a portable Go benchmark
  cannot express it. [Owner issue 805](https://github.com/jxsl13/perfscan/issues/805)
  reports Apple M2 Pro medians of 892.0 ns/op looped versus 862.9 ns/op
  duplicated; these are attributed owner observations, not locally reproduced
  results.
- **PS6145 and PS6146** (packed-byte lookup advisories): the candidate remedies
  trade table size against loads and branches inside architecture-specific
  SIMD leaves; whether the larger or compact table wins depends on the target's
  L1 size, gather/widening instructions and surrounding working set, which a
  portable Go micro-benchmark would not represent.
  [Owner issue 806](https://github.com/jxsl13/perfscan/issues/806) and
  [owner issue 815](https://github.com/jxsl13/perfscan/issues/815) record the
  Apple M2 Pro measurements; they are attributed owner observations, not
  locally reproduced results.
- **PS6147** (repeated subfield offset assembly advisory): the remedy replaces
  per-iteration bitfield arithmetic with a cache-resident pair table whose
  payoff depends on the target's load ports, L1 residency and surrounding SIMD
  leaf; a portable Go micro-benchmark would not reproduce that boundary.
  [Owner issue 813](https://github.com/jxsl13/perfscan/issues/813) records the
  Apple M2 Pro measurements as attributed owner observations.
- **PS6148 and PS6149** (scalar 2-bit plane and affine-nibble row-dot
  advisories): the remedy is a fused architecture-specific assembly leaf behind
  a dispatch gate; a portable Go Before/After pair cannot express it.
  [Owner issue 818](https://github.com/jxsl13/perfscan/issues/818) and
  [owner issue 819](https://github.com/jxsl13/perfscan/issues/819) record Apple
  M2 Pro fused-leaf measurements as attributed owner observations, not locally
  reproduced results.
- **PS6150 and PS6151** (exact-arithmetic lookup table advisories): PS6150's
  remedy is a SIMD arithmetic reconstruction whose value depends on the target's
  gather support, and PS6151 concerns whole-binary data placement, which an
  isolated micro-benchmark cannot reproduce by construction.
  [Owner issue 816](https://github.com/jxsl13/perfscan/issues/816) and
  [owner issue 817](https://github.com/jxsl13/perfscan/issues/817) record Apple
  M2 Pro measurements as attributed owner observations.
- **PS6152 and PS6153** (ARM64 VBIT and structured-load schedule advisories):
  both compare instruction schedules whose cost is a property of the target
  core's execution ports and load pipeline; a portable Go benchmark cannot
  express either form. [Owner issue 844](https://github.com/jxsl13/perfscan/issues/844),
  [owner issue 845](https://github.com/jxsl13/perfscan/issues/845) and
  [owner issue 846](https://github.com/jxsl13/perfscan/issues/846) record Apple
  M2 Pro measurements as attributed owner observations.
- **PS6154 and PS6155** (ARM64 packed-header expansion advisories): the
  remedies rewrite hand-written vector assembly (bulk header decode, VTBL plus
  per-lane shifts) whose value depends on the target core; a portable Go
  benchmark cannot express either form.
  [Owner issue 841](https://github.com/jxsl13/perfscan/issues/841) and
  [owner issue 842](https://github.com/jxsl13/perfscan/issues/842) record Apple
  M2 Pro measurements as attributed owner observations.
- **PS6156, PS6157 and PS6158** (GPU shader advisories): offline shader
  artifacts, unroll directives and int8 activation staging change native GPU
  code or its packaging and are measured on the device (cold start, GPU
  timestamps, backend capability tier); no portable Go micro-benchmark can
  represent them. [Owner issue 863](https://github.com/jxsl13/perfscan/issues/863),
  [owner issue 852](https://github.com/jxsl13/perfscan/issues/852) and
  [owner issue 864](https://github.com/jxsl13/perfscan/issues/864) record the
  Apple M2 Pro evidence as attributed owner observations.
- **PS6159, PS6160 and PS6161** (GPU kernel structure advisories): lane-owned
  outputs, threadgroup-local fusion and register retention across barriers are
  shader rewrites measured with device timestamps inside one command buffer;
  a portable Go micro-benchmark cannot represent them.
  [Owner issue 857](https://github.com/jxsl13/perfscan/issues/857),
  [owner issue 858](https://github.com/jxsl13/perfscan/issues/858) and
  [owner issue 860](https://github.com/jxsl13/perfscan/issues/860) record the
  Apple M2 Pro evidence as attributed owner observations.
- **PS6162** (output-invariant nested reduction advisory): the owner evidence
  is negative (the hoisted form did not clear its gate), and whether hoisting
  pays depends on the amortization across the actual output count, scratch
  residency and producer cost of the real boundary; a toy pair would claim a
  win the check deliberately does not promise.
  [Owner issue 862](https://github.com/jxsl13/perfscan/issues/862) records the
  Apple M2 Pro campaigns as attributed owner observations.
- **PS6005–PS6059, PS6062–PS6079, PS6084, PS6104, and PS6112–PS6114** (accelerator and campaign verification advisories): their
  remedies require real device traces, independent processes, exact workload
  identities, topology/parity evidence, or project-specific kernels. A toy Go
  micro-benchmark cannot reproduce those contracts and would manufacture a
  speedup disconnected from the finding. The check documentation records the
  owner campaign measurements; validate candidates on the target device with
  the gates each rule requires.
- **PS6060–PS6061** (exact ReLU/Abs SIMD advisories): portable Go has no ordered SIMD
  compare-and-bit-select primitive to benchmark as an After implementation,
  while `FMAX`/`math.Max`, plain `FABS`, and a sign mask do not reproduce the
  required NaN and signed-zero contracts. Their documentation records the
  owner campaigns' native arm64 measurements and raw-bit/tail validation;
  benchmark the registered native sibling on each supported architecture.
- **PS6086** (caller-participation fan-out advisory): scheduler placement and
  crossover behavior are workload-, topology-, and threshold-dependent. The
  owner campaign found fewer allocations but a statistically significant
  production-latency regression, so a toy goroutine benchmark would imply the
  exact generic speedup this check warns users not to infer.
- **PS6087** (last-use in-place fusion advisory): the allocation win depends on
  a project-owned tensor representation, backend capability, and fused kernel.
  A toy tensor and fake in-place method would measure the fixture rather than
  the configured contract. The check documentation pins the permanent GoAI
  kernel benchmark and retained end-to-end campaign evidence.
- **PS6088** (repeated fan-out barrier evidence advisory): scheduler wait share
  cannot distinguish goroutine lifecycle cost from ordinary worker idleness.
  The owner campaign's bounded-pool candidate preserved exact output but failed
  its end-to-end speedup gate, so an isolated goroutine benchmark would imply
  precisely the generic pool win this rule requires callers to prove instead.
- **PS6090** (benchmark result-liveness advisory): the typed sink is deliberately
  performance-neutral hardening around a project-owned compute API. A toy pure
  function would either be optimized away (restating the vulnerability) or
  measure fixture-specific work rather than the configured call. The check
  documentation records the order-alternated sink/control campaign; retain the
  real operation and validate that adding its race-free observation is neutral.
- **PS6091** (Top-K(k=1) scalarization advisory): the allocation and latency
  delta belongs to a configured backend's generic Top-K implementation and its
  proposed scalar argmax capability. A local toy selector would benchmark
  fixture choices without proving prefix, tie, NaN, or error equivalence. The
  check documentation records the owner campaign and requires project-level
  equivalence plus end-to-end gates.
- **PS6092** (generic constraint-call dispatch advisory): dictionary dispatch is
  compiler-, version-, target-, and instantiation-shape-dependent, while the
  possible operation-specific rewrites have different code-size and semantic
  tradeoffs. A fixed toy pair would turn a machine-code verification obligation
  into a misleading universal speedup claim; inspect the exact instantiated
  symbol and benchmark the real operation mix instead.
- **PS6099** (scalar-transcendental output-staging advisory): the After arm is
  an already available architecture-specific SIMD/batched transcendental leaf,
  not portable Go. A toy scalar second pass would benchmark an extra memory
  walk without the mechanism the rule proves is present. The check documents
  the owner SVC campaign; benchmark the exact routed leaf, precision, band size,
  alias regime, and iterative solver end to end.
- **PS6102** (short-mode performance-gate advisory): the finding prevents an
  environment-sensitive threshold from running on shared or constrained test
  lanes. Its remedy is test selection and coverage structure, not a faster code
  shape, so a Before/After micro-benchmark would only recreate the flaky gate
  the check asks users to isolate.
- **PS6103** (fixed-loop caller-owned-output advisory): the gain depends on a
  project tensor layout, the routed backend leaf, runtime shape stability, and
  an optional Into capability with a real allocating fallback. A toy slice
  operation would measure fixture allocation rather than preservation of the
  optimized dispatch path. The check documentation records the retained GoAI
  Muon campaign and requires exact fixed-step plus end-to-end validation.
- **PS6115** (tiny synchronous accelerator-screen advisory): a portable toy
  cannot reproduce a real accelerator submission/completion boundary, unified
  memory placement, exact host fallback, or paired application routing. GoAI's
  rejected B8/C10 CrossEntropy candidate improved the isolated boundary about
  120x, yet the same-binary interleaved full-step screen measured only about
  1.041x median and failed the frozen 1.05x median / 1.03x every-pair gates.
  Adding a synthetic benchmark would turn that warning into a false routing
  claim. Validate exact dtype/layout/attributes/reduction semantics, forward
  and gradient parity, floating-point/error/panic/mutation/alias/ownership and
  recorder/autograd/backend-selection behavior, then use paired end-to-end
  application measurements on the configured target.
- **PS6119** (single-resident-weight benchmark advisory): this check audits
  whether accelerator evidence repeats one configured weight handle. A toy
  Before/After pair cannot reproduce device cache capacity, resident working
  sets, command encoding, or the parent graph. Keep the cache-hot cell, then
  measure rotating parent-shaped weights with GPU/encoder/wall decomposition,
  working-set versus cache bytes, a whole-workload gate, and an equal
  host/device-boundary gate.
- **PS6117** (fragmented accelerator-objective advisory): a portable toy cannot
  reproduce a backend's eager command lifecycle, reusable graph compilation,
  device placement, or dense parameter-gradient materialization. GoAI's pinned
  causal GPT campaign collapsed many synchronized operations into one cached
  MPSGraph submission and measured a 3.689x median application gain, but that is
  exact-shape evidence rather than a promised transformation. Its scatterND
  embedding-gradient prototype also lost to dense one-hot transpose GEMM, so a
  synthetic benchmark would actively erase the shape-sensitive negative result.
  Validate the scalar and every parameter gradient, repeated-index accumulation,
  immutability, fallback/recorder/backend behavior, cache reuse, and paired
  same-binary application performance at the configured geometry.
- **PS6118** (cross-step accelerator residency advisory): a portable slice
  loop cannot reproduce parameter upload, dense accelerator-gradient
  materialization, resident device storage, a host AdamW traversal, or one
  objective-plus-update command buffer. GoAI PR #1202 is the pinned evidence:
  about 1.91 ms upload, 4.56 ms gradient copy-out, and 10.5 ms host AdamW around
  a roughly 20.75 ms objective; the resident session measured 15.529600 ms
  versus 28.190119 ms, 1.81890x paired median and 1.78324x worst. The check
  reports configured bytes and requires explicit Sync/checkpoint semantics plus
  paired end-to-end validation; a synthetic benchmark would falsely imply that
  residency, numerical, lifetime, ownership, autograd, concurrency, and backend
  parity had been established. An unresolved post-merge P1 review on the pinned
  head also requires resident-session construction to be serialized with shared
  accelerator-cache operations. The owner replay is the exact receiver-owned
  AdamF32 shape: a three-result LossAndGrad call, returned-error guards, and a
  GradFn callback mapping each optimizer-owned parameter to its dense gradient.
- **PS6120** (resident accelerator codebook advisory): a portable Go timing
  cannot validate device residency, native symbol decode cost, or separation
  of resident and host-transfer routes. Require paired target-hardware evidence
  plus numerical and lifecycle validation.
- **PS6121** (monomorphic loop-callback dispatch advisory): a toy callback
  benchmark would measure an isolated indirect call, not whether that call
  survives in the exact compiled callback or matters to the enclosing
  operation. The owner removed a confirmed indirect call, yet all three
  complete CPU GELU-backward campaigns failed both the predeclared 1.05x and
  p<0.05 gates (1.0114x/0.382867, 1.0049x/0.710373, and
  1.0400x/0.620047), so the candidate was rejected. Inspect exact machine code
  and apply the documented numerical and complete-operation gates at the real
  site.
- **PS6122** (constant SIMD shift code-generation advisory): source-level Go
  benchmarks cannot establish whether a pinned compiler emits an immediate or
  broadcast variable shift. Validate disassembly first, then benchmark the
  complete consumer and preallocated leaf on the exact compiler and ISA.
- **PS6123** (eager SIMD select advisory): a portable toy select cannot establish
  target SIMD lowering, uniform-mask frequency, branch cost, or complete-operation
  profitability. Both owner variants were rejected; validation requires the
  configured backend, mixed/homogeneous lanes, scalar tails, numerical classes,
  fixed controls, and repeated alternating whole-operation campaigns.
- **PS6124** (scoped backend-routing attribution advisory): the relevant route
  crosses project-owned context, construction, model, and backend-registry
  boundaries. A toy benchmark would fabricate both routing and speed evidence.
  If independent evidence proves that the measured route already uses the
  intended backend without process-global mutation, retain that design and
  document the attribution with `//perfscan:ignore PS6124 <reason>`; otherwise
  validate a serialized scoped pin and restoration in the real benchmark.

- **PS6126** (escaping worker closure size-class advisory): the detector is
  driven by compiler layout and matching-runtime allocator evidence. Its
  hermetic allocation benchmark demonstrates the class boundary, but cannot
  reproduce a project worker pool or establish full-operation B/op, unchanged
  allocs/op, hotness, or a speedup. Measure both metrics at the real boundary.
- **PS6127** (recursive metadata-ignore consistency advisory): a portable
  micro-benchmark cannot reproduce repository-specific change selection or CI
  fan-out. The rule reports a typed policy mismatch only; validate nested
  metadata and embedded code/asset controls against the real selector and CI.
- **PS6128** (native generation-dispatch advisory): the finding is a
  correctness mismatch between reviewed hardware-generation semantics and an
  exact project-owned Go/assembly route. A portable toy cannot execute Apple
  AMX or establish M1 versus M2/M3 descriptor behavior. Validate K=1..3, K=4,
  and K=5 on each supported generation and benchmark only the retained valid
  native path; no speedup is claimed.
- **PS6129** (dense GEMM zero suffix advisory): a toy arithmetic benchmark
  cannot qualify nonfinite fallback, target SIMD dispatch, pooled scratch
  clearing and the complete backward/GPT operation. The owner's runtime
  prototype was withdrawn after fixed workload gates failed. Source-derived
  operation savings are not speedups; qualify a valid production candidate
  against the frozen backend and measure complete-workload allocations too.
- **PS6130** (SIMD coefficient address setup advisory): the predicate joins
  exact typed hot polynomial chains to replayed Mach-O ARM64 instruction
  evidence. A portable toy cannot establish target relocations, register
  pressure or complete-operation profitability. No layout variant or measured
  gain is claimed; benchmark the actual leaf and consumers with controls.
- **PS6131** (stale measured dispatch crossover advisory): an unrelated portable
  microbenchmark cannot establish a production serial/parallel threshold. The
  source-bound recorder separates preallocated policy, forced complete-operation
  diagnostics and the original unmodified benchmark; it requires below/above
  shapes, allocations and fresh-process controls. Its owner-shaped regression
  validates tooling integrity, not GoAI native performance or a numeric cutoff.
  See `docs/development/dispatch-crossover-evidence.md`; no autofix or speedup
  is claimed.
- **PS6135** (explicit active-bound capacity fallback advisory): exact typed
  interface flow plus reviewed capacity/prefix API semantics is not a measured
  runtime work ratio or capability/provider profile. The owner StepNLast16
  measurements involve complete scratch/backend changes, not isolated binElem
  fallback support. No PS6135-specific speedup is claimed; preserve every
  shape/error/overflow/tail/provider path and measure the complete operation.
- **PS6136** (maximum-context retained output workspace advisory): symbolic
  residency is source-bound constructor geometry under a reviewed one-row
  versus rare bulk policy, not a native throughput prediction. Frozen actual
  GPT/Llama before/after owner replay and adversarial source/lifetime tests
  cannot execute kernels or demonstrate allocator/completion ownership on
  every provider. Owner PR1207 measurements are attributed complete-public-API
  campaigns, not a portable toy benchmark or an isolated detector speedup.
  Preserve physical ToHost transfer, all native parity/errors, checked shapes
  and release/publication; remeasure residency and complete public workloads.
- **PS6140** (unused concrete-projection scratch advisory): source-bound
  requested float32 storage and illustrative profile ranking are not native
  residency measurements. Full before/after Metal and CUDA owner replay proves
  class-specific source uses, not native allocation, finalizer or stream/graph
  completion. The issue #890 / GoAI PR1209 figures are attributed owner
  measurements. A portable allocation toy cannot qualify deletion safety or
  establish an isolated native throughput gain; retain the exact buffer-class
  residency tests and alternating same-binary constructor/public-API campaigns.

PS6137 is an opt-in advisory with no automatic replacement benchmark. Its
complete owner cgo/source replay is not a native workload execution. GoAI
PR1184's historical native measurements combine destination/owned-label reuse
and by-value view changes; a portable toy cannot isolate ABI or lifecycle
profitability. Validate zero/one/many/error/ownership/growth/cache-overflow paths
and measure real alternating native controls and convenience-API nonregression.

PS6133 is exempt: checked native row-local shape validation is an advisory
correctness boundary, not an isolated faster guard. The owner combined exact-row
device ownership results do not isolate guard cost. A host offset-removal toy
cannot qualify native C/index ranges, errors, both bands, shader parity, provider
fallbacks or complete same-binary decode/prefill behavior.
