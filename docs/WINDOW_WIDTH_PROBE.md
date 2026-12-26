# Window-Width Probe: W = 4 / 6 / 8

**Date:** 2026-12-26
**Experiment:** Fixed seeds (`DefaultSeeds`), varying hexagram window width
k ∈ {4, 6, 8}. Production is k = 6 (`State.W`, mask `0x3F`).
**Question source:** `REPORT_CORPUS.md` §8 lists window width
(4-bit vs 6-bit vs 8-bit) as an untested variation axis.

> **Regenerate with:** `go test ./internal/fsvm/ -run WindowWidth -v -count=1`
>
> This is the window width W, **not** the adjacency width probed in
> `REPORT_STRUCTURAL.md`. Adjacency width thresholds 1-run length; window
> width sets how much recent history the sketch fold can see. Both turn out
> nested, for different reasons (below).

## Method

Test-local simulation only (`internal/fsvm/window_width_probe_test.go`);
production `State`/`Step`/`SketchTerm` are unchanged and no configurable
width is added. Per width k: window update `w = ((w<<1)|b) & ((1<<k)-1)`,
event rules copied exactly from `Step` (DILATE on adjacent `11`, marker at
zero-run powers of two ≥ 8), sketch fold XOR of
`DefaultSeeds[b] + uint64(w)*sketchWindowSpread`.

The fold is generalized **without** the `0x3F` mask `SketchTerm` applies,
because k = 8 windows exceed 63. For k ≤ 6 the mask is a no-op, so the
k = 6 simulation must equal production exactly; the test asserts this
(W, Sketch, Dilations, Markers, R, ZeroRun) at every step of every stream.
The k = 8 fold is a probe definition, not shipped code.

Streams: structured patterns (all zeros/ones, alternating, zero runs of
5–130, frequent `11`, 600 bits unless noted) and seeded random streams
(`math/rand`, seed 16 for the invariant checks at lengths 1/7/64/1000/20000;
seed 1616 for the separation counts). Synthetic streams only — no corpus.

## Results

### Nesting and event invariance (asserted, every step)

- `W4 == W6 & 0xF` and `W6 == W8 & 0x3F` (hence `W4 == W8 & 0xF`) at every
  step of every stream.
- Dilations, Markers, R, ZeroRun are identical across k = 4/6/8 and equal
  to production, on every stream. This is by construction: the event rules
  read `LastBit` and `ZeroRun`, never W. Window width cannot change event
  structure at any width, on any input.

### Separation (20,000 seeded random streams per length, seed 1616)

Distinct final windows saturate the alphabet at every length
(16/64/256 for k = 4/6/8). Fold terms `seeds[b] + w*spread` are all
distinct: 32/32, 128/128, 512/512.

| length | k | distinct sketches / 20,000 | pairwise sketch collisions |
|---|---|---|---|
| 16  | 4 | 1,719  | 175,623 |
| 16  | 6 | 15,453 | 6,129 |
| 16  | 8 | 17,083 | 3,342 |
| 64  | 4 | 2,048  | 98,114 |
| 64  | 6 | 20,000 | 0 |
| 64  | 8 | 20,000 | 0 |
| 256 | 4 | 2,048  | 97,017 |
| 256 | 6 | 20,000 | 0 |
| 256 | 8 | 20,000 | 0 |

k = 4 sketch identity collapses: exactly 2,048 distinct sketches at both
64 and 256 bits in this sample, i.e. longer streams stop buying identity.
That is consistent with the XOR fold's image being a low-dimensional parity
space over a 32-term alphabet; this probe measures the saturation, it does
not prove 2,048 is a hard cap. k = 6 and k = 8 are collision-free in sample
at 64/256 bits; at 16 bits k = 8 separates measurably better than k = 6
(17,083 vs 15,453 distinct, roughly half the colliding pairs). Sketch
monotonicity in k held in every sample here but is logged, not asserted:
the sketch is a fold over history, not a function of the final window, so
monotonicity is not a structural guarantee.

### Conflation horizon (asserted)

Stream pairs differing in a single bit, by distance back from the end
(1 = most recent): final windows agree at k = 4 but differ at k = 6/8 when
the bit is 5–6 back; agree at k = 4/6, differ at k = 8 at 7–8 back; agree
at all widths at 9+ back. Window width k is exactly a k-bit suffix
equivalence on histories. In all six measured pairs the final sketches
still differed at every width, including where windows agreed — window
conflation is not sketch conflation, because the differing bit also
perturbed earlier fold terms.

## Nesting analysis

The widths form a projection chain, not three detectors. W4 is the low
4 bits (the 4-bit suffix) of W6, which is the 6-bit suffix of W8. In
partition terms, each W8 equivalence class projects onto one W6 class, and
each W6 class is the merge of exactly 4 W8 classes (the forgotten top
2 bits); likewise W6 → W4 merges 4 classes. A finer width only refines the
suffix partition a coarser width already defines, and the refinement is
fully determined by the finer window — there is no reading a k = 4
transponder produces that is not a function of the k = 6 or k = 8 state on
the same stream. Combined with event invariance, an array varying only
window width is one detector with three sketch-identity granularities,
the same shape of result as seed variation (`REPORT_CORPUS.md` §7) and
adjacency width (`REPORT_STRUCTURAL.md` §4), arrived at by projection
rather than by thresholding.

Where width does bite is sketch identity quality, and there it is not
smooth: k = 4 is catastrophically lossy (2,048 sketches), k = 6 is
collision-free in sample from 64 bits up, k = 8 adds separation only on
short (16-bit) streams in this probe. On this evidence the shipped k = 6
sits at the knee; nothing here motivates changing it.

## Claim boundaries

- Measured: nesting, event invariance (also true by construction), sketch
  separation counts on seeded synthetic streams at lengths 16/64/256, and
  the conflation horizon examples. Numbers above are exactly what the test
  logs; regenerate before quoting.
- Not measured: any corpus, class separability, or downstream task. No
  claim that a wider window improves detection — events provably do not
  change, and sketch-identity gains at k = 8 appeared only at 16 bits.
- The k = 8 fold (unmasked w) is defined by this probe. Shipping k ≠ 6
  would be a spec change (window alphabet, `SketchTerm` mask, every
  consumer assuming W ≤ 63), not a parameter tweak.
- Production stays fixed 6-bit. This PR adds a test and this doc only.
