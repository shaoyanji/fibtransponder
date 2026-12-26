package fib_coder

import (
	"strings"
	"testing"
)

func TestFibonacciCodeHardeningInvalidChars(t *testing.T) {
	for _, c := range []string{"2", "a", " ", "10a01", "1 01", "1002"} {
		if _, err := FibonacciCodeToInt(c); err == nil {
			t.Errorf("expected error for %q", c)
		}
	}
}

func TestFibonacciCodeHardeningLeadingZeros(t *testing.T) {
	for _, c := range []string{"0", "01", "001001"} {
		if _, err := FibonacciCodeToInt(c); err == nil {
			t.Errorf("expected error for %q", c)
		}
	}
	if n, err := FibonacciCodeToInt(""); err != nil || n != 0 {
		t.Errorf("empty: got %d, %v", n, err)
	}
}

func TestFibonacciCodeHardeningOverlong(t *testing.T) {
	ok := "10" + strings.Repeat("0", 47) // length 49
	if _, err := FibonacciCodeToInt(ok); err != nil {
		t.Errorf("length 49 should decode: %v", err)
	}
	for _, l := range []int{50, 51, 100} {
		if _, err := FibonacciCodeToInt("1" + strings.Repeat("0", l-1)); err == nil {
			t.Errorf("expected error for length %d", l)
		}
	}
}

func TestFibonacciCodeHardeningEncodeBoundaries(t *testing.T) {
	f50 := fibNumbers[50]
	f51 := fibNumbers[50] + fibNumbers[49]
	for _, n := range []int{f50, f50 + 1, f51 - 1} {
		code, err := IntToFibonacciCode(n)
		if err != nil {
			t.Fatalf("encode %d: %v", n, err)
		}
		got, err := FibonacciCodeToInt(code)
		if err != nil || got != n {
			t.Errorf("round-trip %d: got %d, %v", n, got, err)
		}
	}
	if f51-1 != 20365011073 {
		t.Errorf("unexpected F51-1: %d", f51-1)
	}
	for _, n := range []int{f51, f51 + 1, 1 << 40} {
		if _, err := IntToFibonacciCode(n); err == nil {
			t.Errorf("expected error encoding %d", n)
		}
	}
	if _, err := IntToFibonacciCode(-1); err == nil {
		t.Error("expected error for negative")
	}
	if c, err := IntToFibonacciCode(0); err != nil || c != "" {
		t.Errorf("zero: %q, %v", c, err)
	}
}

func TestFibonacciCodeHardeningRoundTrip(t *testing.T) {
	for n := 0; n <= 5000; n++ {
		code, err := IntToFibonacciCode(n)
		if err != nil {
			t.Fatal(err)
		}
		got, err := FibonacciCodeToInt(code)
		if err != nil || got != n {
			t.Errorf("round-trip %d: code %q got %d, %v", n, code, got, err)
		}
	}
	if n, err := FibonacciCodeToInt("1001"); err != nil || n != 6 {
		t.Errorf("1001: %d, %v", n, err)
	}
}
