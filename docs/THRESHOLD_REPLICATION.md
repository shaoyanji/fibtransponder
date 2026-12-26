# Threshold replication protocol

Status: harness and protocol only. No independent corpus has been measured.

## Background

On the original prose and code samples, the whole-stream marker-rate order of
the two classes reverses for the linear-interval pairs lin4/lin6, lin5/lin6
and lin6/lin7. None of those reversals was `Repeated`. The exploratory
samples were small, and the zero-padded variants were built to differ in
run-length distribution. The next step named in `HANDOFF_VISION.md` is a
replication on independent, unpadded streams, with intervals and window sizes
fixed before measuring.

## Pre-registered plan

Defined in `internal/transponder/threshold_replication.go`
(`PreRegisteredReplicationPlan`). Do not change it after seeing results.

- Intervals: linear thresholds with minimum 4, 5, 6 and 7 zeros.
- Pairs: lin4/lin6, lin5/lin6, lin6/lin7.
- Window sizes: 1024 and 2048 bits, plus the two halves of each stream.

A pair has a strict reversal when two classes are ordered one way by the first
threshold's whole-stream rate and strictly the other way by the second's.

The reversal is `Repeated` (the existing `RankReversal.Repeated` criterion)
only if the same direction holds in both halves and in every paired complete
1024-bit and 2048-bit window, with at least two complete windows at each size.
Ties count against it.

Only these three pairs enter the verdict. The underlying run
(`RunThresholdExperiment(classes, true)`) also measures other thresholds, and
those results are not part of the plan.

## Running

    go run ./cmd/thresholds -replicate fileA fileB [fileC ...]

`-replicate` needs at least two files and cannot be combined with `-padded` or
`-extended`. Each file's path is used as both its label and its source.
Output is JSON: the plan, per-corpus label, source, bit count and SHA-256,
whole-stream marker counts and rates for the four pre-registered intervals,
and one verdict per pair (`strictReversal`, `repeated`, and the reversals).

## Requirements on the corpora

- Independent of the original exploratory samples.
- Unpadded: no zero blocks inserted to shape run-length distributions.
- Each at least 4096 bits (two complete 2048-bit windows).
- Distinct from each other.

## Attestation limits

Source and the unpadded property are the caller's attestation, not proof. Passing
`-replicate` is that attestation. The harness checks only that no corpus is
byte-identical to an original or padded fixture, that no two corpora share a
SHA-256, and the length, label and source-presence rules. It cannot detect
derived, excerpted, re-encoded or padded copies of the same material.

## Claim boundary

This change ships the harness and protocol. Whether the reversal replicates,
and whether the detectors are independent, remain open. Someone must run it on
genuinely independent unpadded streams and report whatever comes out,
including a null result.
