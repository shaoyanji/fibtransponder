# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

Work after `0.1.1`.

### Added

- Marker threshold experiment comparing threshold rankings across slices and windows (`internal/transponder/threshold_experiment.go`, #5).
- Go Nix eval engine with Zeckendorf epoch channels (`internal/nixeval/`, #4).
- `internal/deltaqueue` canonical log replay and epoch replay cache. Equivalence tests pin segmented replay to full replay, including tombstone state. The commit message for the cache reports warm `EpochCache.Replay` at 168µs against 375µs for full replay on a 10k-op log. That figure is as measured in that commit, not a general guarantee.
- FSVM kernel contract (`docs/FSVM_KERNEL.md`) and Bagua annotation pass (`docs/BAGUA.md`).

### Changed

- License changed from MIT to MITNC-1.0, then to MITNC-1.1 (current `LICENSE`).
- Corrected the `0.1.0` and `0.1.1` claim-boundary lines on adjacency width (see below).

### Withdrawn Claims

- Adjacency width is not an independent detector axis. `Width1/2/3` test 1-runs of length >= 2/3/4, so event sets are nested and dilation counts are non-increasing in width. The earlier independence / orthogonal-axes claim is withdrawn.
- The "2^-64" sketch collision figure is withdrawn. The sketch has no collision guarantee.

### Claim Boundaries

- The threshold experiment is a comparison, not proof. Threshold second-axis calibration is not thereby demonstrated.
- Seed-only calibration remains falsified.
- No tokenizer replacement, transformer replacement, or agent-superiority claims are introduced.

## [0.1.1] - 2026-04-03

Polish/sync release to align the public repo surface with the released research baseline.

### Added

- MIT `LICENSE` at repo root.
- `RELEASE_NOTES_v0.1.1.md` for public-surface consistency release notes.

### Changed

- Synced `README.md` status/version language to `v0.1.1` polish/sync scope.
- Clarified roadmap/checklist wording for settled licensing and release hygiene.

### Claim Boundaries (Unchanged)

- FSVM remains the contribution under test.
- Seed-only calibration remains falsified.
- Varying adjacency width changes the class sensitivity ranking. Width is an ordered (nested) threshold, not an independent detector axis (see `[Unreleased]`).
- Threshold second-axis work remains future work.
- No tokenizer replacement, transformer replacement, or agent-superiority claims are introduced.

### Next Work

- `0.1.1` is polish-only.
- Science-facing expansion is deferred to `0.2.0`.

## [0.1.0] - 2026-04-03

Initial public research-baseline release.

### Added

- `VERSION` file for release identification.
- `RELEASE_NOTES_v0.1.0.md` for the release narrative and scope.
- `docs/RELEASE_CHECKLIST.md` for repeatable release hygiene.
- GitHub Actions CI workflow running the canonical `make ci` check.

### Changed

- Rewrote `README.md` to make the current thesis, evidence, non-claims, and reading order explicit.
- Re-scoped `BUILD_ORDER.md`, `CONFORMANCE_TARGETS.md`, and `IMPLEMENTATION_GAPS.md` as subsystem-specific / historical documents instead of top-level repo story.

### Proven In This Release

- The FSVM remains the contribution under test.
- Seed-only calibration is falsified.
- Varying adjacency width changes the class sensitivity ranking.
- Width is an ordered (nested) threshold, not an independent detector axis. The original wording here overstated this and is corrected (see `[Unreleased]`).

### Not Claimed In This Release

- Threshold-based second-axis calibration is not yet demonstrated.
- No tokenizer replacement, transformer replacement, or agent-superiority claims are made.
