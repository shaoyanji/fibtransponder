# Fibonacci Coding in Practice, and Its Relevance to fibtransponder

## 1. Purpose and scope

This document records a literature and implementation survey of Fibonacci coding (the self-delimiting integer code built on Zeckendorf representations) and relates it to the run-length codec in `internal/fib_coder`. It is a research note, not a specification. It changes no behavior.

The material comes from a user-supplied research report dated 2026-12-28 plus six spot checks against primary or near-primary sources. Every claim below carries one of these labels:

- **Confirmed**: checked against a source on 2026-12-28.
- **Unconfirmed**: could not be checked, or the source post-dates the checker's knowledge. Not known to be wrong.
- **Contradicted**: a check found the report wrong; the corrected statement is given.
- **Carried**: taken from the report without checking.
- **Inference**: reasoning not found in any source.

"Not used in X" statements are "no evidence found", not proof of absence.

## 2. Summary

- Fibonacci coding has one clear large-scale deployment: the IAB Global Privacy Platform (GPP) consent string. The motive is compact, length-free integers around 100 to 4000, not robustness.
- A single bit error in a Fibonacci-coded stream damages at most about three codewords, but the standard code is complete, so the damaged stream still parses and nothing signals the error.
- Codeword length is about 1.4404 log2 n. Elias gamma is strictly shorter only for n = 1 and 3.
- Maintained implementations are GPP decoders and research or hobby libraries.
- `internal/fib_coder` is not the standard Fibonacci code. It uses a raw Zeckendorf word plus a `011` marker, which costs bits but makes some corruption detectable (section 8).
- The claim in `docs/RELATED_WORK.md` that Zeckendorf has "error-correcting properties" is overstated relative to the sources (section 8.2).

## 3. Definition

A Fibonacci codeword is the Zeckendorf representation of n (no two adjacent 1s) written least-significant digit first, with one extra `1` appended. Every codeword therefore ends in `11` and contains no other `11`. The code is universal, self-delimiting and complete (Kraft sum 1). A decoder needs no length field and no table.

**Confirmed** (Wikipedia, Fibonacci coding): the `11` terminator and uniqueness. The length factor 1/log2(phi) = 1.44042 is derived by computation, not quoted by Wikipedia.

## 4. Where it is deployed

### 4.1 IAB Global Privacy Platform consent strings

**Confirmed** in the GPP Core consent string specification: it has a section "Fibonacci Encoding to Deal with String Length" and a `Range(Fibonacci)` type used in the header for section IDs. It states the saving applies "when encoding numbers that are around 100 to 4000" and that no bit-sequence length is needed in advance.

- The `iabgpp-java` README does not mention Fibonacci coding (confirmed by reading it).
- **Unconfirmed**: the Canada TCF vendor-range claim, `iabgpp-java` PR #71 (decoder limits) and 4.0.0-RC2.
- **Carried**: a 2026 measurement study (arXiv 2611.02014) and its 7,896-site crawl.

### 4.2 Varicode (PSK31), a close relative

Varicode is a prefix code for text, not an integer code. Character codes are built so the number of codes of length n equals the Fibonacci number F(n), no code contains `00`, and `00` separates characters.

- **Confirmed** (Wikipedia, Varicode): self-synchronizing, `00` between characters, F(n) codes of length n, 88 codes up to 9 bits plus 40 of 55 at length 10.
- Wikipedia calls it "an implementation of Fibonacci coding", so the report's "not Zeckendorf integer coding" is a fair distinction but not the only framing.
- **Unconfirmed**: the Martinez 1998 attribution, the 3.89 to 5.89 bits per letter figure, decoder length limits (more than 10 bits without `00`, or more than 9 consecutive 1s).

## 5. Length and resilience comparison

Lengths for n, with L = floor(log2 n).

| Code | Length | Needs table or distribution | Single bit error | Fit |
| --- | --- | --- | --- | --- |
| Fibonacci | about 1.44 log2 n + 1; n = 1 costs 2 bits | No | at most about 2 to 3 codewords damaged, silently | compact IDs and ranges in tiny strings |
| Elias gamma | 2L + 1; n = 1 costs 1 bit | No | can desynchronize the rest of the stream | very small values |
| Elias delta | L + 2 log2(L+1) + 1, asymptotically optimal among these | No | not stated for delta; the report calls the omega family unbounded | large values |
| Huffman | optimal for the known distribution | Yes | unbounded worst case, often resyncs by luck, no signal | skewed symbol alphabets |
| varint / LEB128 | 7 payload bits per byte | No | not covered by the report | byte-aligned, fast integer streams |

**Contradicted and corrected:** the report's phrasing implied Elias gamma beats Fibonacci more broadly. Checked for n < 100000, Elias gamma is strictly shorter only for n = 1 and 3, ties at several small values, and is longer afterwards. Elias delta wins asymptotically.

### 5.1 Error behavior

- After a flipped bit the decoder resynchronizes at the next `11`. A changed bit can make one token read as two, or two as one. The edit distance between damaged and original streams is at most three (**confirmed** via Wikipedia, citing Fraenkel and Klein 1996).
- Away from the last three bits of a codeword one codeword is lost and may be read as two. An error in the penultimate bit can cause up to three false interpretations (**confirmed** against the paper's analysis; the literal phrase "edit distance" was not found in the extracted PDF text).
- The sensitivity factor SF is the expected maximum number of codewords lost to one error. For the paper's C1 code the report gives SF = 1 + (4 - p1)/L1, about 1.6 to 1.9. **Unconfirmed**: that formula was not re-checked.
- Wikipedia says most other universal codes corrupt everything after a single altered bit.

### 5.2 Cost of robustness: Fraenkel and Klein, Table 3

**Confirmed** against the paper PDF. Bits per 1000 symbols:

| Alphabet | Huffman length | Huffman SF' | Fibonacci C1 length | Overhead vs Huffman | C1 SF |
| --- | --- | --- | --- | --- | --- |
| English letters (26) | 4185 | 14.84 | 4895 | +17% | 1.849 |
| Hebrew letters (30) | 4285 | 166.5 | 4824 | +13% | 1.874 |
| Sparse bit-vectors (256) | 1415 | 18259 | 2326 | +64% | 2.436 |

- Variants C2 and C3 trade length for SF, with SF between 1.55 and 1.65 on the text alphabets (paper Table 3: C2 1.551 and 1.653, C3 1.633 and 1.632).
- Blocked Huffman can compete: with m-bit blocks, m of 12 or 13 on English beats C3 on both length and SF'' in the paper's Table 4. The report adds that this holds for substitutions only (carried).
- The guarantee is weak in practice. A resync that yields plausible integers needs a CRC, FEC, a length limit or a re-encode-and-compare check. Most systems handle errors in a lower layer.

### 5.3 Corrupted-stream detector (inference, not sourced)

A detector that watches boundary statistics could flag corruption the code itself cannot: the codeword-length distribution, the 1-density and the gap distribution against the expected values (mean waiting time for `11` in fair random bits is 6 bits). The report's author found no published work on this. Treat it as an idea, not a result. Falsifier: a measurement showing the statistics of corrupted streams stay inside the expected band for typical error rates.

## 6. Zeckendorf statistics

The arithmetic is checked. The gap and entropy claims are carried from the report.

- **Confirmed** (arXiv 1008.3204, Lekkerkerker): the average number of Zeckendorf summands for integers in [F(n), F(n+1)) is n/(phi^2+1) + O(1), about 0.2764n, with a Gaussian limit. The report's "0.276n/(phi^2+1)" is garbled; the correct form is n/(phi^2+1).
- So the 1-density is about 0.2764, against 0.5 for binary. Per bit of value that is about 0.398 log2 n ones against 0.5 log2 n.
- **Carried**: the no-adjacent-1s constraint has entropy log2 phi, about 0.6942 bits per digit. The maximum-entropy Markov chain has P(0 to 1) of about 0.382 and a stationary 1-density of about 0.276.
- **Carried**: gaps between 1s are at least 2 and geometric, P(gap = k) = phi^-k. A codeword of length l implies a prior of 2^-l, so p(n) falls like n^-1.44.

## 7. Implementations and why it is not mainstream

### 7.1 Implementations (condensed)

"Checked" means verified on 2026-12-28. "URL checked" means only that the repository resolves.

| Implementation | Language | Licence | Notes | Status |
| --- | --- | --- | --- | --- |
| fastfibonacci 1.4.0 | Rust | GPL-3.0-or-later | table-driven decoder, 2026-01-02. Author benchmarks per 1M integers: encode 75 ms, bitwise decode 92 ms, u16-segment decode 30 ms, vs fibonacci_codec decode 108 ms | checked |
| fibonacci_codec 0.2.0 | Rust | MIT | 2021, cannot encode 0 | carried |
| iabgpp-rs | Rust | n/a | GPP, work in progress | URL checked |
| iabgpp-java | Java | Apache-2.0 | official GPP library | carried |
| openx/iabconsent | Go | MIT | `ReadFibonacciInt`, `ReadFibonacciRange` | carried |
| zinbrox/fibonacci-compression | Go, TypeScript | n/a | hobby | carried |
| fibbit | TypeScript | n/a | 2025, RLE plus Fibonacci run lengths, author claims unverified | URL checked |
| komm FibonacciCode 0.38.0 | Python | GPL-3.0 | | carried |
| zeckendorf 0.1.5 | Python | n/a | 2024 | carried |
| SDSL-lite `coder::fibonacci` | C++ | GPLv3 | beside elias_gamma and elias_delta; no named production user documented | carried |
| tomgibara/coding | Java | n/a | 2016 | URL checked |

The fastfibonacci licence, version and benchmarks were confirmed on crates.io and docs.rs; the benchmarks are the author's own. lib.rs returned HTTP 403.

Research uses, all carried: higher-order Fibonacci codes versus byte-aligned dense codes on text (Klein and Kopel Ben-Nissan); a Fibonacci compressed suffix array in 1.44 n H_k + n + o(n) bits; flash rewriting (sum-rate about 1.19 best, 1.145 average, against Rivest-Shamir 1.333); modular exponentiation with about 0.398 log2 m multiplications; Cambricon-M (MICRO 2024) and FIBRA+ (2026), both **unconfirmed**. Inverted-index engines (Lucene, Terrier, PISA) show no evidence of a Fibonacci codec.

### 7.2 Why it is not mainstream

- Resynchronization is silent: the code is complete, so a corrupted stream parses into plausible integers.
- Length is about 1.44 log2 n. Elias delta wins asymptotically.
- Bit-serial decoding loses to byte-aligned and SIMD block codecs (varint/LEB128, variable-byte, FastPFOR, Elias-Fano) in speed and skipping.
- Error handling is normally solved lower in the stack (CRC, FEC, RAID).
- Zero and negatives need a shift (x + 1) or zigzag, and unbounded codeword length is an overflow and denial-of-service hazard for decoders.

**Where it wins**, per the report: bit-packed ID or range lists in size-constrained strings; streams with no ECC layer where bounded silent local loss beats total loss (rare; pair with a checksum); settings where no-adjacent-1s is itself the resource (research stage).

## 8. Relevance to fibtransponder

Each observation below was checked against the code on this branch.

### 8.1 `internal/fib_coder` is not the standard Fibonacci code

`internal/fib_coder/encoder.go` (`encodeRun`) writes, per run: one type bit, `IntToFibonacciCode(length + 1)`, then the literal marker `011`. `IntToFibonacciCode` (`internal/fib_coder/fib_numbers.go`) returns the raw Zeckendorf word, largest Fibonacci number first, with no appended terminator. `Decode` reads bits until the accumulated string ends in `011`, strips the marker and calls `FibonacciCodeToInt`.

Observations:

1. **Overhead.** The standard code for n is the Zeckendorf word of length m plus one terminator bit, m + 1 bits. This codec writes m + 3 bits (raw word plus `011`), before the type bit. That is two extra bits per run codeword relative to the standard form, for example n = 1 costs 4 bits here (`1011`) against 2 (`11`). A first reading of the code suggested one extra bit; counting `011` against a single `1` terminator gives two. The extra `0` keeps a raw word ending in `1` from running into the marker's `11`.
2. **The code is not complete.** The raw part cannot contain `11`. Decoding of the raw part rejects adjacent ones (`FibonacciCodeToInt` returns an error for consecutive set bits), and an empty raw word decodes to 0, which `Decode` rejects. So some single-bit flips are detectable, unlike in the standard complete code where none are. Flips that stay inside valid space (for example turning one valid raw word into another valid one) are not detected, a flip that creates `011` early truncates a codeword and shifts framing, and the decoder also accepts leading zeros in the raw word, so some corrupted inputs decode to a different value silently.
3. This is an **observation to be measured, not a proven rate.** No detection rate for single-bit flips has been measured for this codec. A fault-injection test over `Encode` output would give one.
4. The decoder also stops after `originalLengthInBits` bits are produced, and the 8-byte length header is outside the coded stream, so header corruption is not covered by any of the above. `fibNumbers` stops at F_50, which caps encodable run lengths.

### 8.2 The "error-correcting properties" claim in RELATED_WORK.md is overstated

`docs/RELATED_WORK.md` (section "Fibonacci Representations") says Zeckendorf representation "has error-correcting properties: the no-adjacency constraint means single-bit errors produce detectable violations". The sources do not support that wording:

- In the standard Fibonacci code, a single-bit error is bounded to about three damaged codewords, but it is not detected, because the code is complete (section 5).
- In a codec with extra framing, such as `011` here, detection happens only when a flip creates adjacent ones in the raw word or breaks the marker framing (section 8.1).
- Nothing in either form corrects errors.

`RELATED_WORK.md` was not edited. **Suggested follow-up:** reword that sentence to "bounds error propagation in the standard code; detects some corruption in a codec with additional framing; corrects nothing", and cite Fraenkel and Klein 1996.

### 8.3 The FSVM coherency idea is related but distinct

The FSVM treats adjacency `11` as an event: `DILATE` fires when `11` is observed in the input stream and the exponent `r` counts dilations (`docs/SPEC.md` sections 0 to 2). That is a streaming measurement of an arbitrary input bitstream. The codec in `internal/fib_coder` is a lossless run-length encoder whose output happens to avoid `11` inside the raw word. The two share the no-adjacent-1s property and nothing else: no code path connects the FSVM's DILATE events to the codec's validity check, and evidence about one says nothing about the other. This document does not claim otherwise.

## 9. Not claimed

- No measured single-bit-flip detection rate for `internal/fib_coder`.
- No claim that the codec beats, or loses to, any other code on compression ratio. Only the per-codeword bit counts in section 8.1 are stated.
- No claim that Zeckendorf or Fibonacci coding corrects errors.
- No claim that the boundary-statistics detector (section 5.3) works. It is an inference.
- No claim of production use beyond GPP consent strings. Absence from other systems is "no evidence found".
- No claim about Fibonacci coding in the FSVM's DILATE logic (section 8.3).
- Rows labelled carried or unconfirmed above were not verified.

## 10. Open questions

- What fraction of single-bit flips in `fib_coder` output are detected, by position (type bit, raw word, marker)? What fraction decode silently to a wrong stream?
- Would the standard terminator form (or a CRC on the header and stream) be a better trade for this codec than `011`? That is a design question, outside this document.
- Any shipped product built on US 8,250,043 (virtual-tape dedup) or on flash Fibonacci rewriting.
- Any production system that selects SDSL `coder::fibonacci`.
- Licences and activity of zinbrox, fibbit, zeckendorf and PFC.
- GPP adoption beyond the report's 7,896-site crawl.

## 11. Sources

- [Fraenkel and Klein, Robust Universal Complete Codes](https://u.cs.biu.ac.il/~tomi/Postscripts/robust.pdf)
- [GPP consent string specification, Fibonacci section](https://github.com/InteractiveAdvertisingBureau/Global-Privacy-Platform/blob/main/Core/Consent%20String%20Specification.md)
- [GPP June 2022 draft](https://business.cch.com/CybersecurityPrivacy/GPPJune2022.pdf)
- [GPP consent string decoder](https://adsovereign.com/tools/gpp-consent-string-decoder)
- [IAB GPP overview](https://webiano.digital/knowledge-base/privacy/cookies-consent/iab-gpp/)
- [arXiv 2611.02014, GPP measurement study](https://arxiv.org/html/2611.02014v1)
- [iabgpp-java](https://github.com/IABTechLab/iabgpp-java), [PR #71](https://github.com/IABTechLab/iabgpp-java/pull/71), [4.0.0-RC2](https://newreleases.io/project/github/IABTechLab/iabgpp-java/release/4.0.0-RC2), [iabgpp-rs](https://github.com/noirotm/iabgpp-rs), [openx/iabconsent](https://pkg.go.dev/github.com/openx/iabconsent)
- Wikipedia: [Fibonacci coding](https://en.wikipedia.org/wiki/Fibonacci_coding), [Universal code](https://en.wikipedia.org/wiki/Universal_code_(data_compression)), [Varicode](https://en.wikipedia.org/wiki/Varicode)
- [John D. Cook on Varicode](https://www.johndcook.com/blog/2022/03/01/varicode/)
- [PSK31 DCC 2013 talk text](https://dn720006.ca.archive.org/0/items/DCC2013-BPSK31-NN7F/DCC2013-BPSK31-NN7F_djvu.txt)
- [metafunctor: Fibonacci wire formats](https://metafunctor.com/post/2023-04-fibonacci-wire-formats/)
- [Klein and Kopel Ben-Nissan, Fibonacci compression codes](http://www.cs.biu.ac.il/~tomi/Postscripts/fib-rev.pdf)
- [Pibiri and Venturini survey, arXiv 1908.10598](https://arxiv.org/pdf/1908.10598)
- [Klein and Shapira, flash rewriting](https://u.cs.biu.ac.il/~tomi/Postscripts/flash-cj.pdf), [US20150143197](https://www.patentsencyclopedia.com/app/20150143197), [US 8,250,043](https://patents.justia.com/patent/8250043)
- [Lekkerkerker summands, arXiv 1008.3204](https://arxiv.org/pdf/1008.3204), [Zeckendorf gaps, arXiv 1402.3912](https://arxiv.org/pdf/1402.3912), [Duda on constrained coding](https://tfml.gmum.net/assets/files/2015/Duda.pdf)
- [Cambricon-M, MICRO 2024](https://www.computer.org/csdl/proceedings-article/micro/2024/505700b663/22nit8QVgJy), [Fibbinary, arXiv 2511.01921](https://arxiv.org/abs/2511.01921v1), [FIBRA+](https://academic.oup.com/bioinformatics/advance-article/doi/10.1093/bioinformatics/btag921/9204590), [multidimensional Fibonacci coding](https://www.mdpi.com/2227-7390/10/3/386), [dense non-binary Fibonacci codes](https://www.springerprofessional.de/en/dense-non-binary-fibonacci-codes/50370732)
- Implementations: [fastfibonacci](https://docs.rs/fastfibonacci/1.4.0/fastfibonacci/), [fibonacci_codec](https://lib.rs/crates/fibonacci_codec), [komm](https://pypi.org/project/komm/), [zeckendorf 0.1.5](https://pypi.org/project/zeckendorf/0.1.5/), [zinbrox/fibonacci-compression](https://github.com/zinbrox/fibonacci-compression), [fibbit](https://github.com/zmxv/fibbit), [tomgibara/coding](https://github.com/tomgibara/coding), [SDSL-lite](https://github.com/simongog/sdsl-lite), [sdsl4py](https://github.com/algorithms-diicc/sdsl4py/)
- Stringology proceedings: [2016 n=01](http://www.stringology.org/cgi-bin/getfile.cgi?t=pdf&c=-&y=2016&n=01), [2016 n=07](http://www.stringology.org/cgi-bin/getfile.cgi?t=pdf&c=-&y=2016&n=07), [2014 n=10](http://www.stringology.org/cgi-bin/getfile.cgi?c=-&n=10&t=pdf&y=2014), [2018 n=02](http://www.stringology.org/cgi-bin/getfile.cgi?t=pdf&c=-&y=2018&n=02)
