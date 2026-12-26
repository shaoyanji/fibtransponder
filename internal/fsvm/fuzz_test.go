package fsvm

import "testing"

// FuzzStepWord64Equivalence checks that word-at-a-time StepWord64 matches 64
// per-bit Step calls (state, dilate/marker counts, FinalR) from reachable
// pre-states. Claim boundary: this covers only the v1 Step/StepWord64 pair.
// It says nothing about sketch quality, thresholds, or v2.
func FuzzStepWord64Equivalence(f *testing.F) {
	const ones = ^uint64(0)
	f.Add(uint64(0), uint64(0), uint64(0))
	f.Add(uint64(0), ones, uint64(0))
	f.Add(ones, ones, ones)
	f.Add(uint64(0xAAAAAAAAAAAAAAAA), uint64(0x5555555555555555), uint64(0xAAAAAAAAAAAAAAAA))
	f.Add(uint64(0x5555555555555555), uint64(0xAAAAAAAAAAAAAAAA), uint64(0x5555555555555555))
	// Long zero run across words, then a set bit at the top of the next word.
	f.Add(uint64(0), uint64(0), uint64(1)<<63)
	f.Add(uint64(1)<<63, uint64(0), uint64(0))

	f.Fuzz(func(t *testing.T, prefix, word, word2 uint64) {
		pre := New()
		for i := 0; i < 64; i++ {
			pre, _ = Step(pre, uint8((prefix>>uint(i))&1))
		}

		for idx, w := range []uint64{word, word2} {
			ref := pre
			var dilates, markers int
			for i := 0; i < 64; i++ {
				var evs []Event
				ref, evs = Step(ref, uint8((w>>uint(i))&1))
				for _, e := range evs {
					switch e.Kind {
					case EventDilate:
						dilates++
					case EventMarker:
						markers++
					}
				}
			}

			got, batch := StepWord64(pre, w)
			if got != ref {
				t.Fatalf("word %d (%#x): state mismatch\n got: %+v\nwant: %+v", idx, w, got, ref)
			}
			if int(batch.DilateCount) != dilates {
				t.Fatalf("word %d (%#x): DilateCount=%d, want %d", idx, w, batch.DilateCount, dilates)
			}
			if int(batch.MarkerCount) != markers {
				t.Fatalf("word %d (%#x): MarkerCount=%d, want %d", idx, w, batch.MarkerCount, markers)
			}
			if batch.FinalR != got.R {
				t.Fatalf("word %d (%#x): FinalR=%d, want %d", idx, w, batch.FinalR, got.R)
			}
			pre = got
		}
	})
}
