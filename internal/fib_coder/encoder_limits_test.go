package fib_coder

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"

	"github.com/shaoyanji/fibtransponder/internal/bitio"
)

// bitsToBytes packs a '0'/'1' string MSB first, zero padded.
func bitsToBytes(bits string) []byte {
	out := make([]byte, (len(bits)+7)/8)
	for i := 0; i < len(bits); i++ {
		if bits[i] == '1' {
			out[i/8] |= 1 << (7 - uint(i%8))
		}
	}
	return out
}

func stream(header uint64, bits string) []byte {
	h := make([]byte, 8)
	binary.BigEndian.PutUint64(h, header)
	return append(h, bitsToBytes(bits)...)
}

// word49 is a canonical 49-bit word (top bit F_50): value F_50.
func word49() string { return "1" + strings.Repeat("0", 48) }

func TestLimitConstants(t *testing.T) {
	if got := fibNumbers[50] + fibNumbers[49] - 1; got != MaxEncodableValue {
		t.Fatalf("MaxEncodableValue = %d, want F_51-1 = %d", MaxEncodableValue, got)
	}
	if MaxCodewordBits != len(fibNumbers)-2 {
		t.Fatalf("MaxCodewordBits %d inconsistent with table size %d", MaxCodewordBits, len(fibNumbers))
	}
}

func TestIntToFibonacciCodeBoundary(t *testing.T) {
	code, err := IntToFibonacciCode(MaxEncodableValue)
	if err != nil {
		t.Fatalf("max value failed: %v", err)
	}
	if len(code) != MaxCodewordBits || code[0] != '1' {
		t.Fatalf("max value code len=%d first=%c", len(code), code[0])
	}
	back, err := FibonacciCodeToInt(code)
	if err != nil || back != MaxEncodableValue {
		t.Fatalf("round trip = %d, %v", back, err)
	}
	if _, err := IntToFibonacciCode(MaxEncodableValue + 1); err == nil {
		t.Fatal("max+1 should fail")
	}
	for n := 1; n < 5000; n++ {
		c, err := IntToFibonacciCode(n)
		if err != nil || c[0] != '1' {
			t.Fatalf("n=%d code=%q err=%v", n, c, err)
		}
	}
}

func TestEncodeRunTooLong(t *testing.T) {
	// Call encodeRun directly to avoid a multi-gigabyte input.
	bw := bitio.NewBitWriter(io.Discard)
	if err := encodeRun(bw, '0', MaxRunLength); err != nil {
		t.Fatalf("MaxRunLength should be accepted: %v", err)
	}
	if err := encodeRun(bw, '0', MaxRunLength+1); err == nil {
		t.Fatal("MaxRunLength+1 should be rejected")
	}
}

func TestCanonicalForm(t *testing.T) {
	for _, c := range []string{"0", "01", "0100", "00001"} {
		if _, err := FibonacciCodeToInt(c); err == nil {
			t.Errorf("%q should be rejected", c)
		}
	}
	if _, err := FibonacciCodeToInt(strings.Repeat("0", 1) + word49()); err == nil {
		t.Error("50-bit word should be rejected")
	}
	if n, err := FibonacciCodeToInt(word49()); err != nil || n != fibNumbers[50] {
		t.Errorf("49-bit word = %d, %v", n, err)
	}
	if n, err := FibonacciCodeToInt(""); err != nil || n != 0 {
		t.Errorf("empty = %d, %v", n, err)
	}
}

func TestDecodeLeadingZeroRejected(t *testing.T) {
	// type 0, raw "01" (leading zero), marker.
	_, err := Decode(bytes.NewReader(stream(3, "0"+"01"+"011")), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "leading") {
		t.Fatalf("err = %v", err)
	}
}

func TestDecodeEmptyWordRejected(t *testing.T) {
	if _, err := Decode(bytes.NewReader(stream(3, "0"+"011")), io.Discard); err == nil {
		t.Fatal("empty codeword must error")
	}
}

func TestDecodeOverrunRejected(t *testing.T) {
	// header 2 bits, but run of 3 (N+1=4 -> "101").
	_, err := Decode(bytes.NewReader(stream(2, "0"+"101"+"011")), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "overrun") {
		t.Fatalf("err = %v", err)
	}
}

func TestDecodeShortStream(t *testing.T) {
	// one run of 1 bit, but header says 5.
	if _, err := Decode(bytes.NewReader(stream(5, "0"+"10"+"011")), io.Discard); err == nil {
		t.Fatal("truncated stream must error")
	}
}

func TestDecodeCodewordCap(t *testing.T) {
	// 49-bit raw word is syntactically accepted by the framing; the overrun
	// check (huge run vs tiny header) then fires, proving it got past the cap.
	_, err := Decode(bytes.NewReader(stream(1, "0"+word49()+"011")), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "overrun") {
		t.Fatalf("49-bit word: err = %v", err)
	}
	// 50-bit raw word: framing error.
	w50 := "1" + strings.Repeat("0", 49)
	_, err = Decode(bytes.NewReader(stream(1, "0"+w50+"011")), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "without '011'") {
		t.Fatalf("50-bit word: err = %v", err)
	}
}

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestDecodeFailsFastOnLongRun(t *testing.T) {
	// 1 MiB of zero bits after the type bit: no marker ever appears.
	body := make([]byte, 1<<20)
	h := make([]byte, 8)
	binary.BigEndian.PutUint64(h, 100)
	cr := &countingReader{r: io.MultiReader(bytes.NewReader(h), bytes.NewReader(body))}
	_, err := Decode(cr, io.Discard)
	if err == nil {
		t.Fatal("expected error")
	}
	// header + type bit + (MaxCodewordBits+3) bits fit in 8 bytes.
	if cr.n > 8+8 {
		t.Fatalf("consumed %d bytes, want <= 16", cr.n)
	}
}

func TestDecodeHeaderCap(t *testing.T) {
	// Header above default: rejected before any codeword is read.
	cr := &countingReader{r: bytes.NewReader(stream(DefaultMaxOutputBits+1, "0"))}
	_, err := Decode(cr, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "exceeding limit") {
		t.Fatalf("default cap: %v", err)
	}
	if cr.n != 8 {
		t.Fatalf("read %d bytes, want header only", cr.n)
	}
	// Custom cap.
	good := stream(3, "0"+"101"+"011") // 3 zeros... N+1=4 is "101", run 3
	if _, err := DecodeWithOptions(bytes.NewReader(good), io.Discard, DecodeOptions{MaxOutputBits: 2}); err == nil {
		t.Fatal("custom cap 2 should reject header 3")
	}
	if n, err := DecodeWithOptions(bytes.NewReader(good), io.Discard, DecodeOptions{MaxOutputBits: 3}); err != nil || n != 3 {
		t.Fatalf("custom cap 3: %d, %v", n, err)
	}
	// Exactly the default is accepted at the header stage.
	if _, err := Decode(bytes.NewReader(stream(DefaultMaxOutputBits, "")), io.Discard); err != nil && strings.Contains(err.Error(), "exceeding") {
		t.Fatalf("default cap boundary: %v", err)
	}
}

func TestRoundTripCorpus(t *testing.T) {
	cases := []string{"0", "1", "0000", "1111", "01010101", "0010110001",
		"000000000010000000001", strings.Repeat("1", 100), strings.Repeat("0", 1000)}
	for _, c := range cases {
		bits := bitsToBytes(c)
		var enc bytes.Buffer
		if err := Encode(bytes.NewReader(bits), &enc, uint64(len(bits)*8)); err != nil {
			t.Fatal(err)
		}
		var dec bytes.Buffer
		n, err := Decode(&enc, &dec)
		if err != nil || n != uint64(len(bits)*8) || !bytes.Equal(dec.Bytes(), bits) {
			t.Fatalf("round trip failed for %q: n=%d err=%v", c, n, err)
		}
	}
}

func TestEncodedFormatUnchanged(t *testing.T) {
	// 8 bits 00001111: header 8; run0 len4 -> '0' + code(5)="1000" + 011;
	// run1 len4 -> '1' + "1000" + 011. Bits: 0 1000 011 1 1000 011.
	var enc bytes.Buffer
	if err := Encode(bytes.NewReader([]byte{0x0F}), &enc, 8); err != nil {
		t.Fatal(err)
	}
	want := stream(8, "01000011"+"11000011")
	if !bytes.Equal(enc.Bytes(), want) {
		t.Fatalf("got %x want %x", enc.Bytes(), want)
	}
}

func FuzzDecode(f *testing.F) {
	for _, in := range []byte{0x00, 0x0F, 0xA5, 0xFF} {
		var enc bytes.Buffer
		_ = Encode(bytes.NewReader([]byte{in, in ^ 0x3C}), &enc, 16)
		f.Add(enc.Bytes())
	}
	f.Add(stream(3, "0"+"101"+"011"))
	f.Add(stream(1<<40, ""))
	f.Fuzz(func(t *testing.T, data []byte) {
		const maxBits = 256
		var out bytes.Buffer
		n, err := DecodeWithOptions(bytes.NewReader(data), &out, DecodeOptions{MaxOutputBits: maxBits})
		if len(data) >= 8 {
			if hdr := binary.BigEndian.Uint64(data[:8]); err == nil {
				if hdr > maxBits || n != hdr {
					t.Fatalf("header %d, returned %d, cap %d", hdr, n, maxBits)
				}
			}
		}
		if out.Len()*8 > maxBits+7 {
			t.Fatalf("output %d bytes exceeds cap", out.Len())
		}
	})
}
