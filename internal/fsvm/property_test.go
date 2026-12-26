package fsvm

import (
	"encoding/binary"
	"math/rand"
	"testing"
)

// Property tests pin current Step/Distance semantics only. They make no claim
// about detection quality or thresholds.

func oracleDistance(a, b Descriptor) int {
	var ba, bb [32]byte
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint64(ba[i*8:], a[i])
		binary.LittleEndian.PutUint64(bb[i*8:], b[i])
	}
	sum := 0
	for i := range ba {
		d := int(ba[i]) - int(bb[i])
		if d < 0 {
			d = -d
		}
		sum += d
	}
	return sum
}

func edgeDescriptors() []Descriptor {
	ds := []Descriptor{
		{},
		{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)},
		{0xAAAAAAAAAAAAAAAA, 0x5555555555555555, 0xAAAAAAAAAAAAAAAA, 0x5555555555555555},
		{0x5555555555555555, 0xAAAAAAAAAAAAAAAA, 0x5555555555555555, 0xAAAAAAAAAAAAAAAA},
	}
	for w := 0; w < 4; w++ {
		for byteIdx := 0; byteIdx < 8; byteIdx += 7 {
			for _, v := range []uint64{0x00, 0x7F, 0x80, 0xFF} {
				var d Descriptor
				d[w] = v << (8 * byteIdx)
				ds = append(ds, d)
			}
		}
	}
	return ds
}

func TestPropertyMetricDescriptorL1(t *testing.T) {
	rng := rand.New(rand.NewSource(15))
	pool := edgeDescriptors()
	for i := 0; i < 2000; i++ {
		var d Descriptor
		for j := range d {
			d[j] = rng.Uint64()
		}
		pool = append(pool, d)
	}

	check := func(a, b, c Descriptor) {
		t.Helper()
		ab, ba, bc, ac := Distance(a, b), Distance(b, a), Distance(b, c), Distance(a, c)
		if ab < 0 {
			t.Fatalf("negative distance %d for %v %v", ab, a, b)
		}
		if ab > 32*255 {
			t.Fatalf("distance %d exceeds 32*255", ab)
		}
		if Distance(a, a) != 0 {
			t.Fatalf("Distance(a,a) != 0 for %v", a)
		}
		if ab != ba {
			t.Fatalf("asymmetric: %d vs %d", ab, ba)
		}
		if ac > ab+bc {
			t.Fatalf("triangle violated: d(a,c)=%d > %d+%d", ac, ab, bc)
		}
		if ab != oracleDistance(a, b) {
			t.Fatalf("Distance=%d, oracle=%d for %v %v", ab, oracleDistance(a, b), a, b)
		}
	}

	// Exhaustive over structured edges.
	edges := edgeDescriptors()
	for _, a := range edges {
		for _, b := range edges {
			for _, c := range edges {
				check(a, b, c)
			}
		}
	}
	// Random triples, plus random mixed with edges.
	for i := 0; i < 20000; i++ {
		check(pool[rng.Intn(len(pool))], pool[rng.Intn(len(pool))], pool[rng.Intn(len(pool))])
	}
	if got := Distance(Descriptor{}, Descriptor{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)}); got != 32*255 {
		t.Fatalf("max distance = %d, want %d", got, 32*255)
	}
}

func oracleDilations(bits []uint8) uint64 {
	var n uint64
	for i := 1; i < len(bits); i++ {
		if bits[i] == 1 && bits[i-1] == 1 {
			n++
		}
	}
	return n
}

func oracleMarkers(bits []uint8) uint64 {
	var n uint64
	run := 0
	flush := func() {
		for p := 8; p <= run; p <<= 1 {
			n++
		}
		run = 0
	}
	for _, b := range bits {
		if b == 0 {
			run++
		} else {
			flush()
		}
	}
	flush()
	return n
}

func genBits(rng *rand.Rand, n int, density float64) []uint8 {
	bits := make([]uint8, n)
	for i := range bits {
		if rng.Float64() < density {
			bits[i] = 1
		}
	}
	return bits
}

func TestPropertyMonotonicDilationMarker(t *testing.T) {
	rng := rand.New(rand.NewSource(15))
	lengths := []int{0, 1, 2, 7, 8, 9, 16, 17, 33, 64, 100, 500, 2000}
	densities := []float64{0, 0.02, 0.1, 0.5, 0.9, 0.99, 1}

	for iter := 0; iter < 400; iter++ {
		n := lengths[rng.Intn(len(lengths))]
		if iter%5 == 0 {
			n = rng.Intn(1500)
		}
		bits := genBits(rng, n, densities[rng.Intn(len(densities))])

		s := New()
		var evDil, evMark uint64
		dils := make([]uint64, 0, n+1)
		marks := make([]uint64, 0, n+1)
		dils = append(dils, 0)
		marks = append(marks, 0)
		for i, b := range bits {
			prev := s
			var evs []Event
			s, evs = Step(s, b)
			for _, e := range evs {
				switch e.Kind {
				case EventDilate:
					evDil++
				case EventMarker:
					evMark++
				}
			}
			if s.Dilations < prev.Dilations || s.Dilations > prev.Dilations+1 {
				t.Fatalf("iter %d bit %d: Dilations %d -> %d", iter, i, prev.Dilations, s.Dilations)
			}
			if s.Markers < prev.Markers || s.Markers > prev.Markers+1 {
				t.Fatalf("iter %d bit %d: Markers %d -> %d", iter, i, prev.Markers, s.Markers)
			}
			if s.R < prev.R || s.R > prev.R+1 {
				t.Fatalf("iter %d bit %d: R %d -> %d", iter, i, prev.R, s.R)
			}
			if s.BitsProcessed != prev.BitsProcessed+1 {
				t.Fatalf("iter %d bit %d: BitsProcessed %d -> %d", iter, i, prev.BitsProcessed, s.BitsProcessed)
			}
			if uint64(s.R) != s.Dilations {
				t.Fatalf("iter %d bit %d: R=%d Dilations=%d", iter, i, s.R, s.Dilations)
			}
			if evDil != s.Dilations || evMark != s.Markers {
				t.Fatalf("iter %d bit %d: events (%d,%d) != counters (%d,%d)", iter, i, evDil, evMark, s.Dilations, s.Markers)
			}
			dils = append(dils, s.Dilations)
			marks = append(marks, s.Markers)
		}

		if s.BitsProcessed != uint64(n) {
			t.Fatalf("iter %d: BitsProcessed=%d want %d", iter, s.BitsProcessed, n)
		}
		if want := oracleDilations(bits); s.Dilations != want {
			t.Fatalf("iter %d: Dilations=%d oracle=%d", iter, s.Dilations, want)
		}
		if want := oracleMarkers(bits); s.Markers != want {
			t.Fatalf("iter %d: Markers=%d oracle=%d", iter, s.Markers, want)
		}
		// Prefix property: counters after any prefix match the oracle on that
		// prefix and never exceed the full-stream counters.
		for k := 0; k <= n; k += 1 + n/16 {
			if dils[k] != oracleDilations(bits[:k]) || marks[k] != oracleMarkers(bits[:k]) {
				t.Fatalf("iter %d prefix %d: counters (%d,%d) != oracle (%d,%d)",
					iter, k, dils[k], marks[k], oracleDilations(bits[:k]), oracleMarkers(bits[:k]))
			}
			if dils[k] > s.Dilations || marks[k] > s.Markers {
				t.Fatalf("iter %d prefix %d: prefix counter exceeds full", iter, k)
			}
		}
	}
}

func TestPropertyMonotonicExtension(t *testing.T) {
	rng := rand.New(rand.NewSource(1515))
	for iter := 0; iter < 300; iter++ {
		base := genBits(rng, rng.Intn(200), []float64{0, 0.1, 0.5, 0.9, 1}[rng.Intn(5)])
		ext := genBits(rng, rng.Intn(200), []float64{0, 0.1, 0.5, 0.9, 1}[rng.Intn(5)])
		s := New()
		for _, b := range base {
			s, _ = Step(s, b)
		}
		before := s
		for _, b := range ext {
			s, _ = Step(s, b)
		}
		if s.Dilations < before.Dilations || s.Markers < before.Markers {
			t.Fatalf("iter %d: extension decreased counters", iter)
		}
	}
}
