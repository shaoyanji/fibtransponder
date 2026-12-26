package fib_coder

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func FuzzDecode(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0x01, 0x02, 0x03})
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 5, 0xB0, 0x6D})
	f.Add(bytes.Repeat([]byte{0xFF}, 16))
	f.Add(make([]byte, 16))

	f.Fuzz(func(t *testing.T, data []byte) {
		// Property A: Decode must not panic or hang on arbitrary input.
		// Any returned error is acceptable.
		if len(data) >= 8 {
			claimed := binary.BigEndian.Uint64(data[:8])
			// Decode writes bit-by-bit up to the claimed length, so an
			// unbounded header in a tiny fuzz input would hang/OOM the fuzzer
			// rather than find bugs. This bound is a fuzz-harness guard, not a
			// claim that Decode rejects large headers.
			if claimed <= 1<<20 {
				_, _ = Decode(bytes.NewReader(data), io.Discard)
			}
		} else {
			_, _ = Decode(bytes.NewReader(data), io.Discard)
		}

		// Property B: round-trip. Not affected by the header bound above.
		if len(data) > 4096 {
			t.Skip("input too large for round-trip; capped for speed")
		}
		bits := uint64(len(data)) * 8
		var enc bytes.Buffer
		if err := Encode(bytes.NewReader(data), &enc, bits); err != nil {
			t.Fatalf("Encode failed: %v", err)
		}
		var dec bytes.Buffer
		n, err := Decode(bytes.NewReader(enc.Bytes()), &dec)
		if err != nil {
			t.Fatalf("Decode of encoded data failed: %v", err)
		}
		if n != bits {
			t.Fatalf("Decode returned %d bits, want %d", n, bits)
		}
		if !bytes.Equal(dec.Bytes(), data) {
			t.Fatalf("round-trip mismatch: got %x, want %x", dec.Bytes(), data)
		}
	})
}
