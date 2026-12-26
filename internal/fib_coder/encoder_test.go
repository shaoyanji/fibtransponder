package fib_coder

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"strings"
	"testing"
)

// packBits packs a '0'/'1' string MSB first, zero-padding the last byte.
func packBits(bits string) []byte {
	out := make([]byte, (len(bits)+7)/8)
	for i := 0; i < len(bits); i++ {
		if bits[i] == '1' {
			out[i/8] |= 1 << (7 - uint(i%8))
		}
	}
	return out
}

func bytesToBits(data []byte) string {
	var sb strings.Builder
	for _, b := range data {
		for i := 7; i >= 0; i-- {
			sb.WriteByte('0' + (b>>uint(i))&1)
		}
	}
	return sb.String()
}

func roundTripBits(t *testing.T, bits string) {
	t.Helper()
	input := packBits(bits)
	var enc bytes.Buffer
	if err := Encode(bytes.NewReader(input), &enc, uint64(len(bits))); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	var dec bytes.Buffer
	n, err := Decode(bytes.NewReader(enc.Bytes()), &dec)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if n != uint64(len(bits)) {
		t.Fatalf("decoded bit length = %d, want %d", n, len(bits))
	}
	if !bytes.Equal(dec.Bytes(), input) {
		t.Fatalf("decoded bytes differ from input (len %d vs %d)", dec.Len(), len(input))
	}
	// Bits within the original length must match exactly.
	if got := bytesToBits(dec.Bytes())[:len(bits)]; got != bits {
		t.Fatalf("decoded bits differ")
	}
}

func randomBitString(seed int64, n int) string {
	r := rand.New(rand.NewSource(seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = '0' + byte(r.Intn(2))
	}
	return string(b)
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	cases := map[string]string{
		"single zero":      "0",
		"single one":       "1",
		"two equal":        "00",
		"two different":    "01",
		"all zeros 8":      strings.Repeat("0", 8),
		"all ones 8":       strings.Repeat("1", 8),
		"all zeros 1000":   strings.Repeat("0", 1000),
		"all ones 1000":    strings.Repeat("1", 1000),
		"alternating 8":    "01010101",
		"alternating 1001": strings.Repeat("10", 500) + "1",
		"long runs":        strings.Repeat("0", 300) + strings.Repeat("1", 450) + strings.Repeat("0", 5) + "1",
		"7 bits":           "1011001",
		"9 bits":           "110000111",
		"15 bits":          randomBitString(7, 15),
		"17 bits":          randomBitString(8, 17),
	}
	for name, bits := range cases {
		t.Run(name, func(t *testing.T) { roundTripBits(t, bits) })
	}
}

func TestEncodeDecodeRandomLengths(t *testing.T) {
	seed := int64(100)
	for _, n := range []int{1, 2, 3, 7, 8, 9, 31, 32, 33, 63, 64, 65, 127, 255, 256, 1000, 1023, 4096, 10001} {
		seed++
		bits := randomBitString(seed, n)
		t.Run(strings.Repeat("b", 0)+itoa(n), func(t *testing.T) { roundTripBits(t, bits) })
	}
}

func TestEncodeDecodeRandomBytes(t *testing.T) {
	r := rand.New(rand.NewSource(2024))
	for _, n := range []int{1, 2, 5, 16, 100, 1024, 5000} {
		data := make([]byte, n)
		r.Read(data)
		var enc, dec bytes.Buffer
		if err := Encode(bytes.NewReader(data), &enc, uint64(n)*8); err != nil {
			t.Fatalf("n=%d Encode: %v", n, err)
		}
		got, err := Decode(bytes.NewReader(enc.Bytes()), &dec)
		if err != nil {
			t.Fatalf("n=%d Decode: %v", n, err)
		}
		if got != uint64(n)*8 {
			t.Errorf("n=%d: bit length %d", n, got)
		}
		if !bytes.Equal(dec.Bytes(), data) {
			t.Errorf("n=%d: bytes differ", n)
		}
	}
}

func TestEncodeDecodeIgnoresPaddingBeyondLength(t *testing.T) {
	// Input byte has trailing bits set beyond the declared 3-bit length.
	input := []byte{0xBF} // 10111111
	var enc, dec bytes.Buffer
	if err := Encode(bytes.NewReader(input), &enc, 3); err != nil {
		t.Fatal(err)
	}
	n, err := Decode(bytes.NewReader(enc.Bytes()), &dec)
	if err != nil || n != 3 {
		t.Fatalf("Decode = %d, %v", n, err)
	}
	if !bytes.Equal(dec.Bytes(), []byte{0xA0}) { // 101 then zero padding
		t.Errorf("got %x, want a0", dec.Bytes())
	}
}

func TestEncodeEmpty(t *testing.T) {
	var enc bytes.Buffer
	if err := Encode(bytes.NewReader(nil), &enc, 0); err != nil {
		t.Fatal(err)
	}
	b := enc.Bytes()
	if len(b) < 8 || binary.BigEndian.Uint64(b[:8]) != 0 {
		t.Fatalf("header not zero length: %x", b)
	}
	var dec bytes.Buffer
	n, err := Decode(bytes.NewReader(b), &dec)
	if err != nil || n != 0 || dec.Len() != 0 {
		t.Errorf("Decode empty = %d, %v, %d bytes", n, err, dec.Len())
	}
}

func TestEncodeHeaderAndKnownStream(t *testing.T) {
	// "0" -> header(1) then type '0', code(2)="10", marker "011" => 0 10 011 => 01 0011 00 (padded)
	var enc bytes.Buffer
	if err := Encode(bytes.NewReader([]byte{0x00}), &enc, 1); err != nil {
		t.Fatal(err)
	}
	want := append([]byte{0, 0, 0, 0, 0, 0, 0, 1}, 0x4C) // 01001100
	if !bytes.Equal(enc.Bytes(), want) {
		t.Errorf("got %x, want %x", enc.Bytes(), want)
	}
}

func TestEncodeInputTooShort(t *testing.T) {
	var enc bytes.Buffer
	if err := Encode(bytes.NewReader([]byte{0xFF}), &enc, 16); err == nil {
		t.Error("expected error when input has fewer bits than declared")
	}
	if err := Encode(bytes.NewReader(nil), &enc, 8); err == nil {
		t.Error("expected error on empty input with nonzero length")
	}
}

func TestDecodeErrors(t *testing.T) {
	var dec bytes.Buffer
	if _, err := Decode(bytes.NewReader([]byte{1, 2, 3}), &dec); err == nil {
		t.Error("expected error for truncated header")
	}
	// Header claims 8 bits but no body.
	hdr := make([]byte, 8)
	binary.BigEndian.PutUint64(hdr, 8)
	if _, err := Decode(bytes.NewReader(hdr), &dec); err == nil {
		t.Error("expected error for missing body")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for n > 0 {
		d = append([]byte{'0' + byte(n%10)}, d...)
		n /= 10
	}
	return string(d)
}
