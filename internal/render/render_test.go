package render

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/shaoyanji/fibtransponder/internal/segauto"
)

// seg builds a segment whose divergence equals div (0..64).
func seg(start, end, ones uint64, div int) segauto.Segment {
	var mask uint64
	if div >= 64 {
		mask = ^uint64(0)
	} else {
		mask = (uint64(1) << uint(div)) - 1
	}
	return segauto.Segment{Start: start, End: end, Ones: ones, EndSketch: mask}
}

func names(ex []Exemplar) []string {
	n := make([]string, len(ex))
	for i, e := range ex {
		n[i] = e.Name
	}
	return n
}

func TestRenderSummaryOnly(t *testing.T) {
	sum := Summary{R: 3, Dilations: 2, ZeroRun: 5, LenBits: 100}
	got, ex := Render(sum, 1_000_000)
	if got != sum || ex != nil {
		t.Fatalf("got %v %v", got, ex)
	}
}

func TestBudgetNonPositive(t *testing.T) {
	sum := Summary{R: 1}
	segs := []segauto.Segment{seg(0, 10, 1, 1)}
	for _, b := range []int64{0, -1, -1000} {
		got, ex := RenderSegments(sum, segs, b)
		if got != sum || ex != nil {
			t.Fatalf("budget %d: %v %v", b, got, ex)
		}
	}
}

func TestRankingAndTieBreaks(t *testing.T) {
	segs := []segauto.Segment{
		seg(50, 60, 1, 2),   // low divergence
		seg(30, 40, 1, 5),   // div 5, len 10
		seg(10, 30, 1, 5),   // div 5, len 20 -> before 30..40
		seg(100, 120, 1, 5), // div 5, len 20, later start
		seg(0, 5, 1, 9),     // highest divergence
	}
	_, ex := RenderSegments(Summary{}, segs, 1_000_000)
	want := []string{"segment@0", "segment@10", "segment@100", "segment@30", "segment@50"}
	if !reflect.DeepEqual(names(ex), want) {
		t.Fatalf("got %v want %v", names(ex), want)
	}
}

func TestEndTieBreakUnreachableButStable(t *testing.T) {
	// Same Start, same length implies same End; verify equal segments are stable.
	segs := []segauto.Segment{seg(5, 15, 1, 3), seg(5, 15, 2, 3)}
	_, ex := RenderSegments(Summary{}, segs, 1000)
	if len(ex) != 2 || ex[0].Bits != "bits[5:15)" {
		t.Fatalf("got %v", ex)
	}
}

func TestCapRule(t *testing.T) {
	var segs []segauto.Segment
	for i := uint64(0); i < 40; i++ {
		segs = append(segs, seg(i*10, i*10+5, 1, int(i%60)))
	}
	cases := []struct {
		budget int64
		want   int
	}{
		{1, 1}, {999, 1}, {1000, 2}, {2500, 3}, {14999, 15},
		{15000, 16}, {16000, 16}, {1 << 62, 16},
	}
	for _, c := range cases {
		_, ex := RenderSegments(Summary{}, segs, c.budget)
		if len(ex) != c.want {
			t.Errorf("budget %d: got %d want %d", c.budget, len(ex), c.want)
		}
	}
	// Fewer segments than cap.
	_, ex := RenderSegments(Summary{}, segs[:3], 1_000_000)
	if len(ex) != 3 {
		t.Fatalf("got %d", len(ex))
	}
}

func TestSkipsInvalid(t *testing.T) {
	segs := []segauto.Segment{
		seg(10, 10, 0, 8), // empty
		seg(20, 15, 0, 8), // inverted
		seg(1, 4, 1, 1),
	}
	_, ex := RenderSegments(Summary{}, segs, 1_000_000)
	if len(ex) != 1 || ex[0].Name != "segment@1" {
		t.Fatalf("got %v", ex)
	}
	_, ex = RenderSegments(Summary{}, segs[:2], 1_000_000)
	if ex != nil {
		t.Fatalf("want nil, got %v", ex)
	}
}

func TestInputNotMutated(t *testing.T) {
	segs := []segauto.Segment{seg(50, 60, 1, 1), seg(0, 5, 1, 9), seg(10, 30, 1, 4)}
	orig := append([]segauto.Segment(nil), segs...)
	RenderSegments(Summary{}, segs, 1_000_000)
	if !reflect.DeepEqual(segs, orig) {
		t.Fatalf("input mutated: %v", segs)
	}
}

func TestDeterministicUnderShuffle(t *testing.T) {
	var base []segauto.Segment
	for i := uint64(0); i < 30; i++ {
		base = append(base, seg(i*7, i*7+1+i%4, i, int(i%5)))
	}
	_, want := RenderSegments(Summary{}, base, 8000)
	rng := rand.New(rand.NewSource(1))
	for n := 0; n < 50; n++ {
		s := append([]segauto.Segment(nil), base...)
		rng.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
		_, got := RenderSegments(Summary{}, s, 8000)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("shuffle %d differs", n)
		}
	}
}

func TestExemplarFields(t *testing.T) {
	sum := Summary{R: 2, LenBits: 42}
	got, ex := RenderSegments(sum, []segauto.Segment{seg(10, 42, 8, 3)}, 1000)
	if got != sum || len(ex) != 1 {
		t.Fatalf("got %v %v", got, ex)
	}
	e := ex[0]
	if e.Name != "segment@10" {
		t.Errorf("name %q", e.Name)
	}
	if e.Bits != "bits[10:42)" {
		t.Errorf("bits %q", e.Bits)
	}
	if want := "len=32 ones=8 density=0.250 divergence=3"; e.Notes != want {
		t.Errorf("notes %q want %q", e.Notes, want)
	}
}
