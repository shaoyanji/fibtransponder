# fib_coder Format v2: Plan

Status: proposal. No code is changed by this document. It plans on top of
PR #26 (`fix/fib-coder-caps`), which adds `MaxCodewordBits = 49`,
`MaxEncodableValue = F_51 - 1 = 20365011073`, `DecodeOptions.MaxOutputBits`
(default `DefaultMaxOutputBits = 1<<33`) and canonical-form rejection. Merge
#26 first. Research background is in `docs/FIBONACCI_CODING.md` (PR #25),
sections 5 and 8.

## 1. Goals, non-goals, expected gain

Goals:

- Shorter output: use the standard Fibonacci code (smallest term first,
  terminator `11`) and drop redundant per-run bits.
- A versioned, self-identifying header, so old and new files are told apart
  without a flag.
- Corruption detection, which v1 has only incidentally and the standard code
  has not at all.
- Keep reading v1 indefinitely.

Non-goals:

- No error correction. No entropy coder, no context modelling, no change to
  the run-length model. Random input still expands.
- No change to the FSVM (`internal/fsvm`). Nothing in `internal/fsvm` or
  `docs/SPEC.md` references `fib_coder`. They are unaffected.
- No claim about compression of real-world data beyond the synthetic inputs
  measured below.

### Where the bits go

v1 per run: 1 type bit + m word bits + 3 (`011`) = m + 4. Three things in it
are avoidable:

| Step | Per-run cost | Saves vs v1 |
| --- | --- | --- |
| A. Standard terminator (`11` replaces `011`), type bit kept | m + 2 | 2 bits |
| B. A, and drop the type bit (maximal runs strictly alternate; keep only the first run's type, in the header) | m + 1 | 3 bits |
| C. B, and code the run length n directly instead of n+1 (runs are >= 1, so zero is never needed) | m' + 1 | 3 bits plus about 0.4 on average |

C is exactly the textbook Fibonacci code of the run length. The type bit is
the finding that the task description did not list: after the first run it
carries no information, because `Encode` starts a new run on every bit change.

### Measurement

Method: a throwaway Python model of the three variants, kept outside the repo.
The v1 model was checked against the real `fibcompress` binary built from
master and matched the file size byte for byte on four inputs (random 1000 B,
5% sparse 8000 B, 1% sparse 8192 B, all zeros). Inputs are Bernoulli bit
streams with the generators the repo's own `test/compression_test.go` uses
(`generateRandomBitstream`, `generateSparseBitstream`), at larger sizes.
Seeds are fixed in the model, not in the repo. Body savings is
`1 - v2_bits / v1_bits`, before byte padding.

| Input | Runs | v1 file | Body saved: A | B | C |
| --- | --- | --- | --- | --- | --- |
| Random 100 bits | 41 | 44 B | 29% | 44% | 55% |
| Random 1000 bits | 493 | 419 B | 30% | 45% | 57% |
| Random 64 Kbit | 33001 | 27372 B | 30% | 45% | 58% |
| Sparse 5%, 1000 bits | 95 | 103 B | 25% | 38% | 45% |
| Sparse 5%, 64 Kbit | 6045 | 5991 B | 25% | 38% | 46% |
| Sparse 1%, 64 Kbit | 1251 | 1479 B | 21% | 32% | 38% |
| Sparse 0.1%, 1 Mbit | 2093 | 3063 B | 17% | 26% | 30% |
| All zeros, 100 bits / 1 Mbit | 1 | 10 B / 13 B | 14% / 6% | 21% / 9% | 21% / 9% |

Reading the table:

- The saving is a fixed number of bits per run, so it scales with the number
  of runs, not with input size. Short-run (random-like) inputs gain most in
  relative terms. Long-run inputs gain least, and a single-run input gains
  about a byte.
- Absolute: A saves 0.25 byte per run, B 0.375 byte, C about 0.425 byte.
  Example: 5% sparse 64 Kbit, 6045 runs, 5991 B in v1, about 3262 B in C
  without a trailer.
- Random input is still expanded: C gives about 1.4 times the input size
  (v1: about 3.3 times). This is not a compressor for random data.
- The ratio table in `docs/COMPRESSION.md` (iterations 6 and 8: 1.60 random,
  0.44 sparse) does not reproduce against the current coder. The binary gives
  3.38 (random) and 0.74 (5% sparse, 8000-byte file). That table appears to
  predate the byte-level coder. This plan uses the measured numbers. The old
  table should be annotated, not silently edited (see PR 5).
- Header and trailer cost (section 3 and 4) eat into the gain for tiny
  inputs: see the file-size row below.

File size including the proposed v2 header and CRC (bytes; "CRC / no CRC"):

| Input | v1 | C with CRC / without |
| --- | --- | --- |
| Random 100 bits | 44 | 25 / 21 |
| Sparse 5%, 1000 bits | 103 | 62 / 58 |
| Sparse 5%, 64 Kbit | 5991 | 3262 / 3258 |
| All zeros 100 bits | 10 | 11 / 7 |
| All zeros 1 Mbit | 13 | 15 / 11 |

Single-run inputs get larger with the CRC trailer (+1 to +2 B). That is the
cost of detection and is the reason the CRC is a header flag.

Not claimed: gains on real data; any speed effect; that C is optimal for run
models (Elias delta or a tuned code may win for long runs; not measured).

## 2. Header and versioning

v1 header: 8-byte big-endian bit length, no magic. A valid v1 length is at
most `DefaultMaxOutputBits` = 2^33 by default, so bytes 0 to 2 are `0x00`.
Even with a raised cap, a non-zero byte 0 means a length of at least 2^56
bits (8 PiB), which no real file has.

Options:

| Option | Verdict |
| --- | --- |
| Magic with a non-zero leading byte | Recommended. No valid v1 file can start with it. |
| Flag in a side channel (CLI flag, file extension) | Rejected. Files lose their identity; the `.fibimg` container and wasm callers have no side channel. |
| Reuse high bits of the v1 length | Rejected. Ambiguous once a cap is raised; and v1 decoders would misread. |

Recommended v2 header:

```
byte 0..2   0xFB 'F' 'C'          magic (0xFB is never a v1 first byte in practice)
byte 3      version/flags         low nibble = 2 (version); 0x10 = CRC-32C trailer
                                  present; 0x20 = first run is ones; other bits
                                  must be 0 (reject)
byte 4..    uvarint(bitLength)    minimal encoding required (reject padded forms), at
                                  most 10 bytes, checked against MaxOutputBits
```

Header cost: 5 to 8 bytes for ordinary sizes (uvarint of 64000 bits is 3
bytes). v1 is always 8 bytes.

Detection rule (decoder): read 4 bytes. If bytes 0..2 equal the magic, parse
v2; an unknown version nibble is a hard error (never fall back to v1). Else
treat the 4 bytes as the start of a v1 header and read 4 more. A stream
shorter than 4 bytes is a truncated-header error.

Forward failure: a v1-only decoder (any release up to the one that adds v2)
reads `0xFB464302...` as a bit count far above `DefaultMaxOutputBits` and
returns the existing "exceeding limit" error before decoding anything. With
the cap lifted to 2^60 bytes it would still stop at EOF. It cannot silently
misdecode a v2 file into output. This is the property that makes a staged
rollout (readers first) safe.

Writer policy: `Encode(in, out, bits)` keeps its signature and emits the
current default. Add `EncodeWithOptions(in, out, bits, EncodeOptions{Version,
Checksum})`. `Version` 0 means "default"; 1 forces v1 (no magic, 8-byte
header, `011` marker, byte-identical to today). Default stays v1 for the
first release that contains v2 (see section 6) and flips later.

## 3. Codeword form

Recommended: variant C, the standard Fibonacci code of the run length.

- Order: smallest term first, final `1` appended, so every word ends in `11`
  and `11` occurs nowhere else. Decoder reads until the first `11`.
- Canonical form is structural: the first `11` ends the word, so adjacent
  ones inside cannot occur, and the last bit before the terminator is a 1,
  so the word is the unique Zeckendorf form. The #26 rule "leading zero
  rejected" has no v2 analogue (the leading position is now the F_2 term).
- Type bit: not kept per run. Header flag 0x20 gives the first run's type;
  later runs alternate. Trade-off: removes 1 bit per run but also removes the
  type bit's incidental redundancy. With the CRC (section 4) this is covered.
  Keeping the type bit (variant A) is the conservative fallback: 2 bits per
  run instead of 3.
- Value coded: run length n >= 1 directly. `IntToFibonacciCode` keeps its
  current meaning for v1 (largest first, raw word). Add new functions
  (working names `AppendFibCode` and `readFibCode`) rather than changing
  the old ones; v1 and the wasm mirror depend on them.
- Empty input: header only (length 0), no body. This also removes a v1
  oddity: `Encode` writes a one-codeword body for empty input that `Decode`
  never reads.

Callers affected (from grep of `internal/`, `cmd/`, `pkg/`, `test/`):

| Caller | Effect |
| --- | --- |
| `cmd/fibcompress` | New `--format v1|v2` on compress (default follows writer policy); decompress auto-detects. |
| `cmd/hilbert_gen`, `pkg/hilbertgen` | Write a `.fibimg`: width, height, then `Encode` output. Pin to v1 until the container is versioned (PR 4). |
| `cmd/hilbert_render` | Reads width and height, then `Decode`. Works with auto-detect. Must surface the end-of-stream CRC error (it renders progressively). |
| `internal/wasmapi/hilbert.go` | Re-implements the layout in `encodeWithRuns` and strips `payload[8:]` to report the body. Both assume a 8-byte header and `011`. Needs its own v2 branch; `wasmapi_test.go` (around line 831) asserts equality with `Encode` output and will fail loudly if they drift. |
| `docs/SPEC.md`, FSVM | No reference to `fib_coder`; no change. |
| `docs/COMPRESSION.md`, `docs/FIBONACCI_CODING.md` 8.1 | Describe v1; add v2 entries (PR 5). |

## 4. Integrity

Standard Fibonacci is complete, so v2 detects nothing by itself, and the
research says a flipped bit damages at most about 3 codewords silently and
the decoder resynchronises at the next `11` (FIBONACCI_CODING.md 5.1). Resync
bounds damage; it does not report it. Plausible-looking integers after a
resync need a checksum (5.2).

| Option | Cost | Catches | Verdict |
| --- | --- | --- | --- |
| Nothing | 0 | nothing | Only as the opt-out. |
| Header CRC over the length | 4 B | header damage only | Not enough: body corruption passes. |
| Trailing CRC-32C of the decoded bytes | 4 B | any body or length damage, with overwhelming probability | Recommended. |
| Per-block CRC with resync markers | 4 B per block plus a bit-level restart rule | localizes damage | Rejected for now: needs byte-aligned block boundaries, a block index, and gives back the bits saved. Revisit only if partial recovery becomes a requirement. |

Recommendation: trailing CRC-32C (`hash/crc32`, Castagnoli table, stdlib) over
the decoded output bytes, written after the last body byte (padding bits
are zero). Flag 0x10 marks its presence; `--no-checksum` clears it.
Cost: 4 bytes per file.

Consequences to document:

- Verification happens at end of stream. `Decode` writes output as it goes
  (the renderer relies on that). Output is unverified until `Decode`
  returns nil. A mismatch returns a distinct error (`ErrChecksum`).
- Padding must be zero and nothing may follow the trailer. Both are
  rejections, a stream-level canonical form.
- A damaged length is caught by the CRC at the end, or earlier by the overrun
  and EOF errors. Memory is bounded by `MaxOutputBits`.
- Not claimed: a detection rate for the legacy v1 path. That measurement
  (FIBONACCI_CODING.md section 10, first question) is not a prerequisite;
  v2 replaces incidental detection with a defined one.

## 5. Limits

The v2 word for value n is its Zeckendorf word of m bits plus the terminator:
m + 1 wire bits. `fibNumbers` holds F_0..F_50. A word of L bits has top term
F_(L+1), so L <= 49 and the wire codeword is at most 50 bits.

| Constant | v1 (after #26) | v2 |
| --- | --- | --- |
| `MaxCodewordBits` (raw word) | 49 | 49 (same table) |
| Longest wire codeword | 52 (49 + `011`) | 50 (49 + 1) |
| `MaxEncodableValue` | F_51 - 1 = 20365011073 | same |
| `MaxRunLength` | `MaxEncodableValue - 1` = 20365011072 (coded as n+1) | `MaxEncodableValue` = 20365011073 (coded as n) |
| Decoder cap on word length | stops after 49 + 3 bits without `011` | stops after 50 bits without `11` |

Note: `DefaultMaxOutputBits` = 2^33 (8589934592) is below F_51 - 1 (about 2.04 x
10^10), so no run can reach the cap under defaults. It matters only when
`--max-output-bytes` exceeds about 2.5 GB. Since runs alternate, an
over-long run cannot be split in v2 (a split would need a zero-length run).
Encoder returns the existing "run too long" error. Extending `fibNumbers` to
F_92 (int64 limit) is possible but not proposed; no known need.

Other rules carried over unchanged: overrun is an error (run longer than the
remaining declared bits), a stream ending before the declared length is an
error, header length above `MaxOutputBits` is rejected before any codeword
is read. New in v2: unknown version or flag bits, non-minimal uvarint,
non-zero padding, trailing bytes, and CRC mismatch are errors.

## 6. Migration and compatibility

- Dual-version decoder: `Decode` and `DecodeWithOptions` handle both by the
  section 2 rule. v1 reading is permanent; the v1 code path is not edited
  except for the shared detection prologue.
- Writer: staged. Release N adds the v2 reader and `--format v2` (opt-in),
  writer default stays v1. Release N+1 flips the default to v2 once
  readers are widely in place. `--format v1` remains.
- CLI: `fibcompress compress [--format v1|v2] [--no-checksum]`;
  `decompress` takes no format flag, prints the detected version to stderr
  under `-v` (new). `--max-output-bytes` unchanged.
- Tests (all in `internal/fib_coder` unless noted):
  - Golden vectors: committed byte files for both versions (empty,
    single bit, alternating, all ones, sparse, a 49-bit word, a run at
    `MaxRunLength` where feasible via a counting reader). v1 vectors are
    generated from master before any change, so they prove v1 is frozen.
    Replace `TestEncodedFormatUnchanged` with a golden-file test.
  - Round trip: v1 and v2 over the existing corpus (`TestRoundTripCorpus`)
    plus the section 1 generators.
  - Cross-version: encode v1, decode through the dual decoder; encode v2,
    decode; both decode to identical bytes. A v2 stream fed to a v1-only
    decoder (kept as a test helper copy) must error, not misdecode.
  - Detection: no valid v1 header (length <= cap) matches the magic;
    truncated, wrong-version and flag-garbage headers.
  - Integrity: flip every bit of a small v2 stream; assert error or
    identical output for each (expect no silent difference with CRC on).
    Without CRC, assert no panic and bounded output only.
  - Fuzz: extend `FuzzDecode` seeds with v2 streams; add `FuzzRoundTripV2`
    and a differential fuzz (v1 and v2 encode of the same input decode
    equal).
  - Benchmark: `BenchmarkEncode/Decode` for v1 and v2 on random, 5% sparse
    and all-zero inputs at 64 Kbit and 8 Mbit; report B/op and size. No
    benchmark exists today; record results in `docs/BENCHMARKS.md` with the
    machine, not as a claim.
- Docs: `docs/COMPRESSION.md` gets an "Iteration 14: Format v2" entry (the
  spec of the layout, the measured table above, and a note that the
  iteration 6/8 ratio tables predate the current coder); `docs/SPEC.md` no
  change; `docs/FIBONACCI_CODING.md` section 8.1 gains a "superseded by v2"
  paragraph and section 10's standard-terminator question is marked
  answered; `docs/RELATED_WORK.md` "error-correcting" wording is fixed as
  the research suggests (separate small PR if not already done).
- Versioning: `VERSION` is 0.1.1 and `docs/ROADMAP_0.1.1.md` / README
  reserve 0.2.0 for science work. Propose: reader plus opt-in writer ships
  as 0.1.2 (additive, default output unchanged); the default flip ships as
  0.2.0 with a CHANGELOG "Changed" entry that says output files from the
  default writer are not readable by earlier releases. Release notes follow
  `docs/RELEASE_CHECKLIST.md`.

## 7. Work breakdown

Each PR leaves `go test ./...` and `go vet ./...` green. Use
`GOTOOLCHAIN=auto`.

1. Land #26. Add v1 golden vectors and the benchmark harness on top (tests
   only, no behavior change). Acceptance: vectors generated from unmodified
   encoder; benchmarks run; `TestEncodedFormatUnchanged` superseded.
2. v2 codeword and header in `internal/fib_coder`: new encode/decode
   functions, `EncodeOptions`, dual-version `Decode`, `ErrChecksum`,
   limits from section 5. Writer default stays v1. Acceptance: round trip,
   cross-version, detection, integrity-flip and golden v2 tests pass;
   `FuzzDecode` and new fuzz targets run 60 s without a crash; v1 vectors
   unchanged.
3. `cmd/fibcompress`: `--format`, `--no-checksum`, `-v`. Acceptance: CLI
   tests (or a script test) compress with each format, decompress
   without flags, equal bytes; corrupted v2 file exits non-zero with the
   checksum error; v1 file from before the change still decompresses.
4. Containers: `pkg/hilbertgen`, `cmd/hilbert_gen`, `cmd/hilbert_render`,
   `internal/wasmapi` (`encodeWithRuns`, `payload[8:]`, container header
   hex, `wasmapi_test.go`). Decision needed (open question 3). Acceptance:
   `test/hilbert_render_integration_test.go` and wasm tests pass for v1 and
   v2; renderer shows a checksum error on a damaged file.
5. Docs: COMPRESSION.md iteration, FIBONACCI_CODING.md 8.1 and 10,
   BENCHMARKS.md numbers, README one-liner, CHANGELOG, VERSION 0.1.2.
   Acceptance: every number in the docs is reproducible from a command
   in the doc.
6. Default flip (0.2.0): change the writer default, update CHANGELOG
   "Changed", release notes. Acceptance: only the default constant and
   docs change; tests for both defaults.

Order: 1, 2, then 3 and 4 in parallel, then 5, later 6.

## 8. Risks

- Silent drift between `fib_coder` and the wasm mirror in `wasmapi`. Mitigation:
  the existing equality test, extended per version.
- Progressive consumers act on unverified output. Mitigation: documented;
  renderer reports the late error.
- Dropping the type bit couples correctness to the alternation invariant. If a
  future encoder emitted split runs it would break. Mitigation: the encoder
  is the only writer; a test asserts alternation; fall back to variant A if
  rejected in review.
- The measured savings are on synthetic Bernoulli data; real inputs
  (images through the Hilbert path) were not measured.
- Format ossification: the 3-byte magic and flag bits reserve little room.
  Unknown flag bits are errors so future flags are unambiguous.

## 9. Open questions

1. Is any v1 file in the wild (outside test fixtures and `.fibimg` samples)?
   If none, the staged writer flip can collapse into one release.
2. Do browser/wasm callers (the site under `docs/index.html` and the wasm
   build) need to keep producing v1, for example because a published decoder
   exists elsewhere?
3. Should the `.fibimg` container get its own magic and version (so dims and
   body are covered by one CRC), or stay as width, height plus a fib stream?
4. Is a compatibility window needed (how many releases the default stays v1)?
5. Variant C or the conservative variant A (keep the type bit)? C saves
   about 15 to 25 percentage points more of the body.
6. CRC on by default for all callers, or off for the wasm/Hilbert path where
   the 4 bytes matter on small images?
7. Is extending `fibNumbers` past F_50 wanted, given the 2^33-bit default cap?
