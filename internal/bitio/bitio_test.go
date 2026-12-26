package bitio

import (
	"bytes"
	"io"
	"math/rand"
	"strings"
	"testing"
)

func writeBits(t *testing.T, bits string) ([]byte, uint64) {
	t.Helper()
	var buf bytes.Buffer
	bw := NewBitWriter(&buf)
	if err := bw.WriteString(bits); err != nil {
		t.Fatalf("WriteString: %v", err)
	}
	if err := bw.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	return buf.Bytes(), bw.TotalWrittenBits()
}

func readBits(t *testing.T, data []byte, n int) string {
	t.Helper()
	br := NewBitReader(bytes.NewReader(data))
	var sb strings.Builder
	for i := 0; i < n; i++ {
		b, err := br.ReadBit()
		if err != nil {
			t.Fatalf("ReadBit %d: %v", i, err)
		}
		sb.WriteByte(b)
	}
	return sb.String()
}

func randomBits(seed int64, n int) string {
	r := rand.New(rand.NewSource(seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = '0' + byte(r.Intn(2))
	}
	return string(b)
}

func TestRoundTrip(t *testing.T) {
	cases := map[string]string{
		"empty":        "",
		"one zero":     "0",
		"one one":      "1",
		"eight bits":   "10110010",
		"sixteen bits": "1010101001010101",
		"three bits":   "101",
		"seven bits":   "1111111",
		"nine bits":    "101010101",
		"long zeros":   strings.Repeat("0", 1003),
		"long ones":    strings.Repeat("1", 1003),
		"random 1":     randomBits(1, 1),
		"random 63":    randomBits(2, 63),
		"random 64":    randomBits(3, 64),
		"random 1000":  randomBits(4, 1000),
		"random 4099":  randomBits(5, 4099),
		"alternating":  strings.Repeat("01", 333),
		"mixed runs":   strings.Repeat("0", 17) + strings.Repeat("1", 9) + "0",
	}
	for name, bits := range cases {
		t.Run(name, func(t *testing.T) {
			data, total := writeBits(t, bits)
			if total != uint64(len(bits)) {
				t.Errorf("TotalWrittenBits = %d, want %d", total, len(bits))
			}
			if want := (len(bits) + 7) / 8; len(data) != want {
				t.Errorf("bytes written = %d, want %d", len(data), want)
			}
			if got := readBits(t, data, len(bits)); got != bits {
				t.Errorf("round trip mismatch")
			}
		})
	}
}

func TestMSBFirstLayout(t *testing.T) {
	data, _ := writeBits(t, "10000001")
	if !bytes.Equal(data, []byte{0x81}) {
		t.Errorf("got %x, want 81", data)
	}
	data, _ = writeBits(t, "1")
	if !bytes.Equal(data, []byte{0x80}) {
		t.Errorf("got %x, want 80", data)
	}
}

func TestFlushPadsWithZeros(t *testing.T) {
	data, total := writeBits(t, "101")
	if !bytes.Equal(data, []byte{0xA0}) {
		t.Errorf("got %x, want a0", data)
	}
	if total != 3 {
		t.Errorf("TotalWrittenBits = %d, want 3 (padding not counted)", total)
	}
	// Padding bits read back as zeros.
	if got := readBits(t, data, 8); got != "10100000" {
		t.Errorf("got %s", got)
	}
}

func TestFlushWithoutPartialByteWritesNothing(t *testing.T) {
	var buf bytes.Buffer
	bw := NewBitWriter(&buf)
	if err := bw.Flush(); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("empty flush wrote %d bytes", buf.Len())
	}
	if err := bw.WriteString("11111111"); err != nil {
		t.Fatal(err)
	}
	if err := bw.Flush(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), []byte{0xFF}) {
		t.Errorf("got %x, want ff", buf.Bytes())
	}
}

func TestWriteBitAndWriteStringEquivalent(t *testing.T) {
	bits := randomBits(42, 77)
	var a, b bytes.Buffer
	wa, wb := NewBitWriter(&a), NewBitWriter(&b)
	for i := 0; i < len(bits); i++ {
		if err := wa.WriteBit(bits[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := wb.WriteString(bits); err != nil {
		t.Fatal(err)
	}
	wa.Flush()
	wb.Flush()
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Errorf("WriteBit and WriteString outputs differ")
	}
	if wa.TotalWrittenBits() != wb.TotalWrittenBits() {
		t.Errorf("bit counts differ")
	}
}

func TestTotalWrittenBitsAccumulates(t *testing.T) {
	var buf bytes.Buffer
	bw := NewBitWriter(&buf)
	if bw.TotalWrittenBits() != 0 {
		t.Fatal("initial count not 0")
	}
	bw.WriteString("101")
	if bw.TotalWrittenBits() != 3 {
		t.Errorf("got %d, want 3", bw.TotalWrittenBits())
	}
	bw.WriteBit('1')
	bw.WriteString("0000000000")
	if bw.TotalWrittenBits() != 14 {
		t.Errorf("got %d, want 14", bw.TotalWrittenBits())
	}
	bw.Flush()
	if bw.TotalWrittenBits() != 14 {
		t.Errorf("Flush changed count to %d", bw.TotalWrittenBits())
	}
}

func TestReadBitEOF(t *testing.T) {
	br := NewBitReader(bytes.NewReader(nil))
	if _, err := br.ReadBit(); err != io.EOF {
		t.Errorf("empty reader: err = %v, want io.EOF", err)
	}

	br = NewBitReader(bytes.NewReader([]byte{0xFF}))
	for i := 0; i < 8; i++ {
		b, err := br.ReadBit()
		if err != nil || b != '1' {
			t.Fatalf("bit %d: %c, %v", i, b, err)
		}
	}
	if _, err := br.ReadBit(); err != io.EOF {
		t.Errorf("after 8 bits: err = %v, want io.EOF", err)
	}
}

func TestInvalidCharacters(t *testing.T) {
	var buf bytes.Buffer
	bw := NewBitWriter(&buf)
	if err := bw.WriteBit('2'); err == nil {
		t.Error("WriteBit('2') returned nil error")
	}
	if err := bw.WriteBit(0); err == nil {
		t.Error("WriteBit(0) returned nil error")
	}
	if bw.TotalWrittenBits() != 0 {
		t.Errorf("invalid bits were counted: %d", bw.TotalWrittenBits())
	}
	if err := bw.WriteString("01x"); err == nil {
		t.Error("WriteString with invalid char returned nil error")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestWriteErrorsPropagate(t *testing.T) {
	bw := NewBitWriter(failWriter{})
	if err := bw.WriteString("1111111"); err != nil {
		t.Fatalf("unexpected early error: %v", err)
	}
	if err := bw.WriteBit('1'); err == nil {
		t.Error("expected error when full byte cannot be written")
	}
	bw = NewBitWriter(failWriter{})
	bw.WriteBit('1')
	if err := bw.Flush(); err == nil {
		t.Error("expected Flush error")
	}
}
