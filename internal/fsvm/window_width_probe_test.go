package fsvm

import (
	"math/rand"
	"strconv"
	"testing"
)

// Window-width probe (queue task 16).
//
// This probes the hexagram WINDOW width W (6 bits in production), not the
// adjacency width probed in REPORT_STRUCTURAL.md. Everything here is a
// test-local simulation; production State/Step/SketchTerm are untouched.
//
// The simulator's sketch fold is generalized WITHOUT the 0x3F mask used by
// SketchTerm, because k=8 windows exceed 63. For k<=6 the mask is a no-op, so
// the k=6 simulation must equal production exactly (asserted below). The k=8
// fold is a probe definition, not shipped code.

type wwSim struct {
	k         uint
	W         uint64
	Sketch    uint64
	Dilations uint64
	Markers   uint64
	R         uint32
	ZeroRun   uint64
	last      uint8
}

func (s *wwSim) step(b uint8) {
	b &= 1
	if b == 0 {
		s.ZeroRun++
		if s.ZeroRun >= 8 && isPow2(s.ZeroRun) {
			s.Markers++
		}
	} else {
		s.ZeroRun = 0
	}
	if s.last == 1 && b == 1 {
		s.R++
		s.Dilations++
	}
	s.last = b
	s.W = ((s.W << 1) | uint64(b)) & ((1 << s.k) - 1)
	s.Sketch ^= DefaultSeeds[b] + s.W*sketchWindowSpread
}

var wwWidths = [3]uint{4, 6, 8}

// wwRun feeds bits to production and k=4/6/8 simulators, asserting at every
// step: k=6 anchor to production, nesting, and event invariance.
func wwRun(t *testing.T, name string, bits []uint8) (prod State, sims [3]wwSim) {
	t.Helper()
	prod = New()
	sims = [3]wwSim{{k: 4}, {k: 6}, {k: 8}}
	for i, b := range bits {
		prod, _ = Step(prod, b)
		for j := range sims {
			sims[j].step(b)
		}
		s4, s6, s8 := &sims[0], &sims[1], &sims[2]
		if uint64(prod.W) != s6.W || prod.Sketch != s6.Sketch ||
			prod.Dilations != s6.Dilations || prod.Markers != s6.Markers ||
			prod.R != s6.R || prod.ZeroRun != s6.ZeroRun {
			t.Fatalf("%s step %d: k=6 sim diverges from production: prod=%+v sim=%+v", name, i, prod, *s6)
		}
		if s4.W != s6.W&0xF || s6.W != s8.W&0x3F || s4.W != s8.W&0xF {
			t.Fatalf("%s step %d: nesting violated: w4=%x w6=%x w8=%x", name, i, s4.W, s6.W, s8.W)
		}
		for _, s := range []*wwSim{s4, s8} {
			if s.Dilations != prod.Dilations || s.Markers != prod.Markers ||
				s.R != prod.R || s.ZeroRun != prod.ZeroRun {
				t.Fatalf("%s step %d: k=%d events differ from production", name, i, s.k)
			}
		}
	}
	return
}

func wwRandBits(rng *rand.Rand, n int) []uint8 {
	bits := make([]uint8, n)
	for i := range bits {
		bits[i] = uint8(rng.Intn(2))
	}
	return bits
}

func TestWindowWidthAnchorNestingEvents(t *testing.T) {
	rng := rand.New(rand.NewSource(16))
	streams := map[string][]uint8{}

	rep := func(n int, f func(i int) uint8) []uint8 {
		b := make([]uint8, n)
		for i := range b {
			b[i] = f(i)
		}
		return b
	}
	streams["zeros"] = rep(600, func(int) uint8 { return 0 })
	streams["ones"] = rep(600, func(int) uint8 { return 1 })
	streams["alternating"] = rep(600, func(i int) uint8 { return uint8(i & 1) })
	// zero runs of 5,8,9,16,33,64 separated by single ones
	var zr []uint8
	for _, n := range []int{5, 8, 9, 16, 33, 64, 130} {
		for i := 0; i < n; i++ {
			zr = append(zr, 0)
		}
		zr = append(zr, 1)
	}
	streams["zero-runs"] = zr
	streams["frequent-11"] = rep(600, func(i int) uint8 {
		if i%3 == 2 {
			return 0
		}
		return 1
	})
	for _, n := range []int{1, 7, 64, 1000, 20000} {
		for r := 0; r < 20; r++ {
			streams["rand-"+string(rune('a'+r))+"-"+strconv.Itoa(n)] = wwRandBits(rng, n)
		}
	}
	for name, bits := range streams {
		wwRun(t, name, bits)
	}
	// structured sanity: events actually fire so invariance is not vacuous
	p, _ := wwRun(t, "zeros", streams["zeros"])
	if p.Markers == 0 {
		t.Fatal("zeros stream produced no markers")
	}
	p, _ = wwRun(t, "ones", streams["ones"])
	if p.Dilations == 0 {
		t.Fatal("ones stream produced no dilations")
	}
}

func TestWindowWidthSeparation(t *testing.T) {
	const streams = 20000
	// Fold-term alphabet per width is length-independent; check it once.
	for _, k := range wwWidths {
		terms := map[uint64]struct{}{}
		for b := 0; b < 2; b++ {
			for w := uint64(0); w < 1<<k; w++ {
				terms[DefaultSeeds[b]+w*sketchWindowSpread] = struct{}{}
			}
		}
		t.Logf("k=%d fold terms distinct: %d/%d", k, len(terms), 2<<k)
		if len(terms) != 2<<k {
			t.Errorf("k=%d: fold terms not all distinct: %d of %d", k, len(terms), 2<<k)
		}
	}

	for _, length := range []int{16, 64, 256} {
		rng := rand.New(rand.NewSource(1616))
		var wins, sks [3]map[uint64]int
		for j := range wins {
			wins[j] = map[uint64]int{}
			sks[j] = map[uint64]int{}
		}
		for n := 0; n < streams; n++ {
			bits := wwRandBits(rng, length)
			sims := [3]wwSim{{k: 4}, {k: 6}, {k: 8}}
			for _, b := range bits {
				for j := range sims {
					sims[j].step(b)
				}
			}
			for j := range sims {
				wins[j][sims[j].W]++
				sks[j][sims[j].Sketch]++
			}
		}

		t.Logf("%d seeded random streams x %d bits (seed 1616)", streams, length)
		t.Logf("%-3s %-10s %-16s %-16s %-14s", "k", "2^k", "distinct-window", "distinct-sketch", "sketch-collide")
		var dw, ds [3]int
		for j, k := range wwWidths {
			// pairwise sketch collisions: sum over sketch values of C(n,2)
			var pairs int64
			for _, c := range sks[j] {
				pairs += int64(c) * int64(c-1) / 2
			}
			dw[j], ds[j] = len(wins[j]), len(sks[j])
			t.Logf("%-3d %-10d %-16d %-16d %-14d", k, 1<<k, dw[j], ds[j], pairs)
			if dw[j] > 1<<k {
				t.Errorf("length %d k=%d: %d distinct windows exceeds 2^k", length, k, dw[j])
			}
		}
		// Distinct windows are bounded by nesting: a coarser window is a
		// function of a finer one, so distinct counts cannot shrink as k
		// grows. This is a structural fact (projection), hence asserted.
		if !(dw[0] <= dw[1] && dw[1] <= dw[2]) {
			t.Errorf("length %d: distinct windows not non-decreasing: %v", length, dw)
		}
		// Sketch counts are NOT a function of the window alone (XOR over
		// history), so sketch monotonicity is sample-dependent; logged only.
		t.Logf("length %d sketch distinct non-decreasing in k (logged, not asserted): %v",
			length, ds[0] <= ds[1] && ds[1] <= ds[2])
	}
}

// wwFinal returns final simulators for a stream.
func wwFinal(t *testing.T, name string, bits []uint8) [3]wwSim {
	_, s := wwRun(t, name, bits)
	return s
}

func TestWindowWidthConflationExamples(t *testing.T) {
	const length = 24
	rng := rand.New(rand.NewSource(99))
	base := wwRandBits(rng, length)

	// back = 1 is the most recent bit. Window width k covers back = 1..k.
	cases := []struct {
		back                   int
		agree4, agree6, agree8 bool
		label                  string
	}{
		{5, true, false, false, "5 back"},
		{6, true, false, false, "6 back"},
		{7, true, true, false, "7 back"},
		{8, true, true, false, "8 back"},
		{9, true, true, true, "9 back"},
		{12, true, true, true, "12 back"},
	}
	t.Logf("final windows equal at k=4/6/8 for streams differing in one bit, by distance back:")
	for _, c := range cases {
		other := append([]uint8(nil), base...)
		other[length-c.back] ^= 1
		a := wwFinal(t, "base", base)
		b := wwFinal(t, "other-"+c.label, other)
		got := [3]bool{a[0].W == b[0].W, a[1].W == b[1].W, a[2].W == b[2].W}
		want := [3]bool{c.agree4, c.agree6, c.agree8}
		if got != want {
			t.Errorf("%s: window agreement %v, want %v", c.label, got, want)
		}
		// Sketches are XOR folds over the whole history; the differing bit
		// perturbs earlier terms too, so no sketch relation is asserted.
		t.Logf("%-8s %-8v %-8v %-8v sketch equal: k4=%v k6=%v k8=%v", c.label, got[0], got[1], got[2],
			a[0].Sketch == b[0].Sketch, a[1].Sketch == b[1].Sketch, a[2].Sketch == b[2].Sketch)
	}
}
