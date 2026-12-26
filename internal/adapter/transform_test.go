package adapter

import (
	"math"
	"reflect"
	"testing"

	"github.com/shaoyanji/fibtransponder/internal/signal/window"
)

// runFrame pushes exactly one frame and drains the output.
func runFrame(t *testing.T, tr Transform, levels int, samples []float64) []byte {
	t.Helper()
	p, err := NewPipeline(PipelineConfig{
		FrameSize:   len(samples),
		Transform:   tr,
		QuantLevels: levels,
		WindowFn:    window.Rectangular,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range samples {
		p.PushFloat(v)
	}
	var out []byte
	for {
		b, ok := p.Next()
		if !ok {
			return out
		}
		out = append(out, b)
	}
}

func gen(n int, f func(i int) float64) []float64 {
	s := make([]float64, n)
	for i := range s {
		s[i] = f(i)
	}
	return s
}

func constant(v float64) []float64 { return gen(16, func(int) float64 { return v }) }
func alternating() []float64 {
	return gen(16, func(i int) float64 { return float64(1 - i%2) })
}
func block() []float64 {
	return gen(16, func(i int) float64 {
		if i < 8 {
			return 1
		}
		return 0
	})
}
func tone(k int) []float64 {
	return gen(16, func(i int) float64 { return math.Cos(2 * math.Pi * float64(k) * float64(i) / 16) })
}

func check(t *testing.T, name string, got, want []byte) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %v want %v", name, got, want)
	}
}

func TestFFTQuantizer(t *testing.T) {
	check(t, "constant", runFrame(t, TransformFFT, 2, constant(1)), []byte{0})
	check(t, "alternating", runFrame(t, TransformFFT, 2, alternating()), []byte{1})
	check(t, "low tone", runFrame(t, TransformFFT, 2, tone(1)), []byte{0})
	check(t, "high tone", runFrame(t, TransformFFT, 2, tone(7)), []byte{1})
	check(t, "silence q4", runFrame(t, TransformFFT, 4, constant(0)), []byte{0, 0, 0})
	check(t, "high tone q4", runFrame(t, TransformFFT, 4, tone(7)), []byte{1, 1, 1})
}

func TestWHTQuantizer(t *testing.T) {
	check(t, "constant", runFrame(t, TransformWHT, 2, constant(1)), []byte{0})
	check(t, "alternating", runFrame(t, TransformWHT, 2, alternating()), []byte{1})
	check(t, "block", runFrame(t, TransformWHT, 2, block()), []byte{0})
	check(t, "silence q4", runFrame(t, TransformWHT, 4, constant(0)), []byte{0, 0, 0})
	got := runFrame(t, TransformWHT, 4, alternating())
	check(t, "alternating q4", got, []byte{1, 1, 1})
	if len(got) != 3 {
		t.Errorf("WHT output length = %d, want QuantLevels-1 = 3", len(got))
	}
}

func TestAutocorrQuantizer(t *testing.T) {
	check(t, "constant", runFrame(t, TransformAutocorr, 2, constant(1)), []byte{1})
	check(t, "alternating", runFrame(t, TransformAutocorr, 2, alternating()), []byte{0})
	check(t, "block", runFrame(t, TransformAutocorr, 2, block()), []byte{1})
}

func TestValidateTransforms(t *testing.T) {
	mk := func(tr Transform, n int) PipelineConfig {
		return PipelineConfig{FrameSize: n, Transform: tr, QuantLevels: 2}
	}
	for _, c := range []PipelineConfig{
		mk(TransformFFT, 12), mk(TransformWHT, 12), mk(TransformFFT, 1), mk(Transform(99), 16),
	} {
		if err := c.Validate(); err == nil {
			t.Errorf("expected error for %v frame %d", c.Transform, c.FrameSize)
		}
	}
	if err := mk(TransformAutocorr, 12).Validate(); err != nil {
		t.Errorf("autocorr frame 12 should be valid: %v", err)
	}
}
