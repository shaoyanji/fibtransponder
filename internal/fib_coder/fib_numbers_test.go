package fib_coder

import (
	"strings"
	"testing"
)

func TestIntToFibonacciCodeKnownValues(t *testing.T) {
	// Hand-computed Zeckendorf codes, F_2=1, F_3=2, F_4=3, F_5=5, F_6=8, ...
	// leftmost bit is the largest Fibonacci number used.
	known := map[int]string{
		1:  "1",
		2:  "10",
		3:  "100",
		4:  "101",
		5:  "1000",
		6:  "1001",
		7:  "1010",
		8:  "10000",
		9:  "10001",
		10: "10010",
		11: "10100",
		12: "10101",
		13: "100000",
		20: "101010",
		21: "1000000",
	}
	for n, want := range known {
		got, err := IntToFibonacciCode(n)
		if err != nil {
			t.Errorf("IntToFibonacciCode(%d) error: %v", n, err)
			continue
		}
		if got != want {
			t.Errorf("IntToFibonacciCode(%d) = %q, want %q", n, got, want)
		}
		back, err := FibonacciCodeToInt(want)
		if err != nil || back != n {
			t.Errorf("FibonacciCodeToInt(%q) = %d, %v; want %d", want, back, err, n)
		}
	}
}

func TestIntToFibonacciCodeZeroAndNegative(t *testing.T) {
	got, err := IntToFibonacciCode(0)
	if err != nil || got != "" {
		t.Errorf("IntToFibonacciCode(0) = %q, %v; want \"\", nil", got, err)
	}
	for _, n := range []int{-1, -100} {
		if _, err := IntToFibonacciCode(n); err == nil {
			t.Errorf("IntToFibonacciCode(%d) returned nil error", n)
		}
	}
}

func TestFibonacciCodeToIntEmpty(t *testing.T) {
	n, err := FibonacciCodeToInt("")
	if err != nil || n != 0 {
		t.Errorf("FibonacciCodeToInt(\"\") = %d, %v; want 0, nil", n, err)
	}
}

func TestFibonacciCodeToIntConsecutiveOnesError(t *testing.T) {
	for _, code := range []string{"11", "110", "0110", "1011", "10011"} {
		if _, err := FibonacciCodeToInt(code); err == nil {
			t.Errorf("FibonacciCodeToInt(%q) returned nil error", code)
		}
	}
}

func TestFibonacciCodeToIntOutOfBounds(t *testing.T) {
	// A leading '1' in a code of length 50 maps to F_51, beyond the table (F_0..F_50).
	if _, err := FibonacciCodeToInt("1" + strings.Repeat("0", 49)); err == nil {
		t.Error("expected error for code needing F_51")
	}
	// Length 49 maps the leading '1' to F_50, which is in the table.
	n, err := FibonacciCodeToInt("1" + strings.Repeat("0", 48))
	if err != nil || n != fibNumbers[50] {
		t.Errorf("got %d, %v; want %d, nil", n, err, fibNumbers[50])
	}
}

func TestFibNumbersTable(t *testing.T) {
	if len(fibNumbers) != 51 {
		t.Fatalf("len(fibNumbers) = %d, want 51", len(fibNumbers))
	}
	want := []int{0, 1, 1, 2, 3, 5, 8, 13, 21, 34, 55}
	for i, w := range want {
		if fibNumbers[i] != w {
			t.Errorf("fibNumbers[%d] = %d, want %d", i, fibNumbers[i], w)
		}
	}
	for i := 2; i < len(fibNumbers); i++ {
		if fibNumbers[i] != fibNumbers[i-1]+fibNumbers[i-2] {
			t.Errorf("recurrence fails at %d", i)
		}
	}
}

func checkCanonical(t *testing.T, n int, code string) {
	t.Helper()
	if code == "" || code[0] != '1' {
		t.Fatalf("n=%d: code %q must start with '1'", n, code)
	}
	if strings.Contains(code, "11") {
		t.Fatalf("n=%d: code %q has consecutive ones", n, code)
	}
	if strings.Trim(code, "01") != "" {
		t.Fatalf("n=%d: code %q has non-binary characters", n, code)
	}
}

func TestFibonacciRoundTripRange(t *testing.T) {
	for n := 1; n <= 5000; n++ {
		code, err := IntToFibonacciCode(n)
		if err != nil {
			t.Fatalf("encode %d: %v", n, err)
		}
		checkCanonical(t, n, code)
		got, err := FibonacciCodeToInt(code)
		if err != nil || got != n {
			t.Fatalf("round trip %d: got %d, %v (code %q)", n, got, err, code)
		}
		// With the "011" marker used by the encoder, the first "011" must be the marker.
		if idx := strings.Index(code+"011", "011"); idx != len(code) {
			t.Fatalf("n=%d: marker found early at %d in %q", n, idx, code+"011")
		}
	}
}

func TestFibonacciRoundTripLargeValues(t *testing.T) {
	// Values below F_51, the range the 51-entry table represents.
	limit := fibNumbers[50]*2 - 1 // F_51 - 1
	values := []int{
		10000, 65535, 65536, 1 << 20, 1<<31 - 1, 1 << 31,
		fibNumbers[40] - 1, fibNumbers[40], fibNumbers[40] + 1,
		fibNumbers[49], fibNumbers[50] - 1, fibNumbers[50], fibNumbers[50] + 1,
	}
	for _, n := range values {
		if n > limit {
			continue
		}
		code, err := IntToFibonacciCode(n)
		if err != nil {
			t.Fatalf("encode %d: %v", n, err)
		}
		checkCanonical(t, n, code)
		got, err := FibonacciCodeToInt(code)
		if err != nil || got != n {
			t.Errorf("round trip %d: got %d, %v", n, got, err)
		}
	}
}

func TestFibonacciExactFibNumbersHaveSingleOne(t *testing.T) {
	for i := 2; i <= 50; i++ {
		code, err := IntToFibonacciCode(fibNumbers[i])
		if err != nil {
			t.Fatal(err)
		}
		want := "1" + strings.Repeat("0", i-2)
		if code != want {
			t.Errorf("F_%d: got %q, want %q", i, code, want)
		}
	}
}
