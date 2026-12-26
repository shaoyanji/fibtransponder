# Legacy tests

The tests in this directory (`compression_test.go`, `hilbert_render_integration_test.go`,
`image_integration_test.go`, plus helpers in `test_utils.go`) are older
integration tests for the Fibonacci coder, the Hilbert image pipeline and the
session extensions.

All files carry the `legacy` build tag, so `go test ./...`, `go vet ./...` and
`make ci` do not compile or run them.

## Running

    make test-legacy

This runs `go test -tags legacy ./test/ -count=1 -timeout=120s`. It is not part
of `make ci`.

## Status

Rescued 2026-12-26 to match current semantics:

- `fib_coder.Encode`/`Decode` operate on packed MSB-first bits, so the tests
  pack ASCII bit strings before encoding and unpack after decoding.
- `session.ProcessBits` no longer refreshes extension outputs, so the tests
  call `session.RefreshOutputs()` before reading them.

All five tests pass under the tag as of the rescue. One assertion was
corrected, not weakened: the checkerboard entropy check expected a
non-extreme window entropy, but the estimator reports only the final 6-bit
window and the checkerboard's Hilbert bitstream (period 4, `0110...`) ends in
`100110` — 3 ones in 6 bits, entropy exactly 1.00. The test now asserts
1.00.

The tests assert only what is visible in the test code (lossless round trips,
bitstream lengths, edge/texture/entropy output for checkerboard and uniform
images). They make no performance or compression-ratio claims.
