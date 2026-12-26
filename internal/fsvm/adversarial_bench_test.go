package fsvm

import "testing"

// Adversarial benchmarks.
//
// Regression guard: BenchmarkAdversarialWord64 (StepWord64) and
// BenchmarkAdversarialStep (per-bit Step) are the guards for the ~46-48ns/op
// FSVM step figure recorded in HANDOFF_VISION.md on the author's machine.
// The figure is not defined per word or per bit in that file, so both are
// provided. Measured 2026-12-26 on an AMD EPYC 9D64 (Linux, -benchtime=300ms):
// per-bit Step ~51-55ns/op across patterns (consistent with the ~46-48ns/op
// figure being per bit), StepWord64 ~476-1148ns per mixed 64-bit word and
// ~146ns for an all-zero word, all at 0 allocs/op. Compare runs on the same
// machine before and after a change; no wall-clock threshold is asserted in
// tests because hardware varies.

var (
	sinkState State
	sinkInt   int
	sinkBatch EventBatch
)

const patternWords = 1024 // power of two; patterns are cycled with a mask

type advPattern struct {
	name  string
	words []uint64 // LSB-first stream, 64 bits per word
}

func repeatWords(cycle ...uint64) []uint64 {
	w := make([]uint64, patternWords)
	for i := range w {
		w[i] = cycle[i%len(cycle)]
	}
	return w
}

func advPatterns() []advPattern {
	const dense = 0x3333333333333333 // "11" then "00", repeated: 11 every 4 bits
	return []advPattern{
		{"dense11", repeatWords(dense)},
		{"11_per32_zeros30", repeatWords(0x0000000300000003)},
		{"11_per64_zeros62", repeatWords(0x3)},
		{"dense11_then_zero_words", repeatWords(dense, 0, 0)},
		{"pure_zeros", repeatWords(0)},
	}
}

func patternBits(words []uint64) []byte {
	bits := make([]byte, 0, len(words)*64)
	for _, w := range words {
		for i := 0; i < 64; i++ {
			bits = append(bits, byte(w>>i&1))
		}
	}
	return bits
}

// BenchmarkAdversarialWord64 is a regression guard (one 64-bit word per op).
func BenchmarkAdversarialWord64(b *testing.B) {
	for _, p := range advPatterns() {
		b.Run(p.name, func(b *testing.B) {
			s := New()
			var batch EventBatch
			var events int
			b.ReportAllocs()
			b.SetBytes(8)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s, batch = StepWord64(s, p.words[i&(patternWords-1)])
				events += int(batch.DilateCount) + int(batch.MarkerCount)
			}
			b.StopTimer()
			sinkState, sinkBatch, sinkInt = s, batch, events
			b.ReportMetric(float64(events)/float64(b.N), "events/op")
		})
	}
}

// BenchmarkAdversarialStep is the per-bit regression guard (one bit per op).
func BenchmarkAdversarialStep(b *testing.B) {
	for _, p := range advPatterns() {
		bits := patternBits(p.words)
		mask := len(bits) - 1 // len is a power of two
		b.Run(p.name, func(b *testing.B) {
			s := New()
			var evs []Event
			var events int
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s, evs = Step(s, bits[i&mask])
				events += len(evs)
			}
			b.StopTimer()
			sinkState, sinkInt = s, events
			b.ReportMetric(float64(events)/float64(b.N), "events/op")
		})
	}
}

// BenchmarkAdversarialPerEventIngest measures the per-event extraction paths
// on event-dense input, threading state and counting every FeatureEvent.
func BenchmarkAdversarialPerEventIngest(b *testing.B) {
	pats := advPatterns()
	for _, p := range []advPattern{pats[0], pats[3]} {
		bits := patternBits(p.words)
		mask := len(bits) - 1
		b.Run("StepWithExtractor/"+p.name, func(b *testing.B) {
			s := New()
			ex := NewExtractor(DefaultExtractorConfig())
			var feats []FeatureEvent
			var events int
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s, feats = StepWithExtractor(s, bits[i&mask], ex)
				events += len(feats)
			}
			b.StopTimer()
			sinkState, sinkInt = s, events
			b.ReportMetric(float64(events)/float64(b.N), "events/op")
		})
		b.Run("StepWord64WithExtractor/"+p.name, func(b *testing.B) {
			s := New()
			ex := NewExtractor(DefaultExtractorConfig())
			var feats []FeatureEvent
			var events int
			b.ReportAllocs()
			b.SetBytes(8)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				s, _, feats = StepWord64WithExtractor(s, p.words[i&(patternWords-1)], ex)
				events += len(feats)
			}
			b.StopTimer()
			sinkState, sinkInt = s, events
			b.ReportMetric(float64(events)/float64(b.N), "events/op")
		})
	}
}

// churnWords returns xorshift64* words so descriptors vary from event to event.
func churnWords(n int) []uint64 {
	w := make([]uint64, n)
	x := uint64(0x9E3779B97F4A7C15)
	for i := range w {
		x ^= x >> 12
		x ^= x << 25
		x ^= x >> 27
		w[i] = x * 0x2545F4914F6CDD1D
	}
	return w
}

const (
	churnLimit      = 128 // FeatureBuffer cap; far below events produced, so eviction happens
	churnMatchEvery = 16  // words between Match calls
)

// churnStep ingests one word, appends events to fb, and matches periodically.
// It returns the number of events appended and the match distance sum.
func churnStep(s State, w uint64, i int, ex *Extractor, fb *FeatureBuffer) (State, int, int) {
	var feats []FeatureEvent
	s, _, feats = StepWord64WithExtractor(s, w, ex)
	for _, f := range feats {
		fb.Append(f)
	}
	dist := 0
	if i%churnMatchEvery == 0 && len(feats) > 0 {
		idx, d := fb.Match(feats[len(feats)-1].Desc)
		dist = idx + d
	}
	return s, len(feats), dist
}

// BenchmarkAdversarialDescriptorChurn appends varying descriptors into a
// capped FeatureBuffer (forcing eviction) with periodic nearest-neighbour Match.
func BenchmarkAdversarialDescriptorChurn(b *testing.B) {
	words := churnWords(patternWords)
	s := New()
	ex := NewExtractor(DefaultExtractorConfig())
	fb := NewFeatureBuffer(churnLimit)
	var events, sum, n, dist int
	b.ReportAllocs()
	b.SetBytes(8)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, n, dist = churnStep(s, words[i&(patternWords-1)], i, ex, fb)
		events += n
		sum += dist // consume Match result so it cannot be eliminated
	}
	b.StopTimer()
	sinkState, sinkInt = s, events+sum
	b.ReportMetric(float64(events)/float64(b.N), "events/op")
}

// TestAdversarialPatternsNonVacuous proves the benchmark inputs really produce
// dilations, markers and FeatureEvents, and that word and bit paths agree.
func TestAdversarialPatternsNonVacuous(t *testing.T) {
	wantDil := map[string]bool{"dense11": true, "11_per32_zeros30": true, "11_per64_zeros62": true,
		"dense11_then_zero_words": true, "pure_zeros": false}
	wantMark := map[string]bool{"dense11": false, "11_per32_zeros30": true, "11_per64_zeros62": true,
		"dense11_then_zero_words": true, "pure_zeros": true}
	for _, p := range advPatterns() {
		t.Run(p.name, func(t *testing.T) {
			sw, sb := New(), New()
			ex := NewExtractor(DefaultExtractorConfig())
			var feats int
			for _, w := range p.words[:64] {
				sw, _ = StepWord64(sw, w)
				var fe []FeatureEvent
				sb, _, fe = StepWord64WithExtractor(sb, w, ex)
				feats += len(fe)
			}
			if (sw.Dilations > 0) != wantDil[p.name] || (sw.Markers > 0) != wantMark[p.name] {
				t.Fatalf("dilations=%d markers=%d, want dil>0=%v mark>0=%v",
					sw.Dilations, sw.Markers, wantDil[p.name], wantMark[p.name])
			}
			if sw.Dilations != sb.Dilations || sw.Markers != sb.Markers || sw.Sketch != sb.Sketch {
				t.Fatalf("word and per-event paths disagree: %+v vs %+v", sw, sb)
			}
			if want := int(sw.Dilations + sw.Markers); feats != want {
				t.Fatalf("FeatureEvents=%d, want %d", feats, want)
			}
		})
	}

	// Churn: eviction must occur and descriptors must vary.
	s := New()
	ex := NewExtractor(DefaultExtractorConfig())
	fb := NewFeatureBuffer(churnLimit)
	total := 0
	for i, w := range churnWords(256) {
		var n int
		s, n, _ = churnStep(s, w, i, ex, fb)
		total += n
	}
	if total <= churnLimit || len(fb.Events) != churnLimit {
		t.Fatalf("no eviction: total=%d len=%d limit=%d", total, len(fb.Events), churnLimit)
	}
	distinct := map[Descriptor]bool{}
	for _, f := range fb.Events {
		distinct[f.Desc] = true
	}
	if len(distinct) < churnLimit/2 {
		t.Fatalf("descriptors not varied: %d distinct of %d", len(distinct), churnLimit)
	}
}
