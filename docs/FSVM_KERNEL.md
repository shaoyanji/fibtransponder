# FSVM kernel model

The FSVM (Fibonacci-radix streaming state machine) is the reusable kernel
contract of this repository: a deterministic, bounded-work sensor over an
unbounded boolean stream.

## Contract

- State: 96 bytes on 64-bit (`fsvm.State`), O(1) work per input bit.
- Dilation: observing adjacent `11` increments the global dilation exponent `R`
  (retrospective virtual stuffing; no zeros are materialized).
- Markers: `ZERO_RUN(k)` is tracked continuously; `MARKER(m)` is emitted when a
  zero run crosses a sparse threshold family (default powers of two >= 8).
- Sketch v1: XOR fold with the odd window multiplier `0x9E3779B97F4A7C15`
  (load-bearing: without it the window term only perturbs low bits).
- Sketch v2 (preferred): `mixSketch(sk,a,b,r) = RotateLeft64(sk*a + b, r)`,
  with an odd multiplier `a`; even multipliers are rejected.
- Events and probes are lazy: `r(t)`, zero-run, marker frequency and sparse `1`
  positions; no gigantic integers are materialized.

## Not claimed

- The sketch is not a universal or cryptographic hash and has no collision bound.
- About 1.5% of random streams of length 1..200 collide (observed in this repo);
  an all-zero stream yields only 2 distinct sketches at any length.
- Pure-XOR folding is parity-limited on degenerate input.
- Width thresholds are nested; width is not an independent detector axis.
- No tokenizer replacement, transformer replacement, or agent superiority is
  claimed. See `docs/SPEC.md` §7 for the full list.

## Standalone implementation

The kernel is implemented as a standalone dependency-free Go package and CLI at
[shaoyanji/fsvm-kernel](https://github.com/shaoyanji/fsvm-kernel), with xs
ingestion and Bagua tags. This repository remains the source for the FSVM
semantics and claim boundaries.
