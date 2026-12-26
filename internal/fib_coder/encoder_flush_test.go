package fib_coder

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/shaoyanji/fibtransponder/internal/bitio"
)

var errBoom = errors.New("boom")

// failNthWriter fails the n-th Write call (1-based) and records successful bytes.
type failNthWriter struct {
	n, calls int
	buf      bytes.Buffer
}

func (w *failNthWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == w.n {
		return 0, errBoom
	}
	return w.buf.Write(p)
}

// bitsToBytes packs a '0'/'1' string MSB-first, zero-padded, using bitio.
func bitsToBytes(t *testing.T, bits string) []byte {
	t.Helper()
	var buf bytes.Buffer
	bw := bitio.NewBitWriter(&buf)
	if err := bw.WriteString(bits); err != nil {
		t.Fatal(err)
	}
	if err := bw.Flush(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testInput is 5 bits "11100" (one byte, partial), encoding to a non-byte-aligned stream.
func testInput(t *testing.T) ([]byte, uint64) {
	return bitsToBytes(t, "11100"), 5
}

func TestEncodeFlushError(t *testing.T) {
	in, n := testInput(t)
	// Dry run: count writes (header + bytes + final partial flush).
	dry := &failNthWriter{}
	if err := Encode(bytes.NewReader(in), dry, n); err != nil {
		t.Fatal(err)
	}
	// The last write must be the partial-byte flush, otherwise the test is meaningless.
	// Encoded bits: 1+code(4)+011 and 0+code(3)+011 => not a multiple of 8.
	w := &failNthWriter{n: dry.calls}
	err := Encode(bytes.NewReader(in), w, n)
	if err == nil {
		t.Fatal("expected error from failing flush")
	}
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "flush") {
		t.Fatalf("expected wrapped flush error, got %v", err)
	}
}

func TestEncodeEmptyInputFlushError(t *testing.T) {
	dry := &failNthWriter{}
	if err := Encode(bytes.NewReader(nil), dry, 0); err != nil {
		t.Fatal(err)
	}
	err := Encode(bytes.NewReader(nil), &failNthWriter{n: dry.calls}, 0)
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "flush") {
		t.Fatalf("expected wrapped flush error, got %v", err)
	}
}

func TestDecodeFlushError(t *testing.T) {
	in, n := testInput(t)
	var enc bytes.Buffer
	if err := Encode(bytes.NewReader(in), &enc, n); err != nil {
		t.Fatal(err)
	}
	// 5 decoded bits: all writes are buffered until the single flush write.
	err := func() error {
		_, err := Decode(bytes.NewReader(enc.Bytes()), &failNthWriter{n: 1})
		return err
	}()
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "flush") {
		t.Fatalf("expected wrapped flush error, got %v", err)
	}
}

func TestDecodeRejectsRunOvershootingHeader(t *testing.T) {
	code, err := IntToFibonacciCode(10 + 1) // run of 10 bits
	if err != nil {
		t.Fatal(err)
	}
	stream := make([]byte, 8)
	binary.BigEndian.PutUint64(stream, 5) // header claims 5 bits
	stream = append(stream, bitsToBytes(t, "1"+code+"011")...)

	var out bytes.Buffer
	_, err = Decode(bytes.NewReader(stream), &out)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected overshoot error, got %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("expected no output, got %d bytes", out.Len())
	}
}

func TestRoundTrip(t *testing.T) {
	in, n := testInput(t)
	var enc, dec bytes.Buffer
	if err := Encode(bytes.NewReader(in), &enc, n); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(bytes.NewReader(enc.Bytes()), &dec)
	if err != nil {
		t.Fatal(err)
	}
	if got != n || !bytes.Equal(dec.Bytes(), in) {
		t.Fatalf("round trip mismatch: n=%d out=%08b want=%08b", got, dec.Bytes(), in)
	}
}
