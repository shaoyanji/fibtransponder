package transponder

import (
	"bytes"
	"slices"
	"testing"
)

func runThresholds(t *testing.T, classes []CorpusClass, extended bool) ThresholdReport {
	t.Helper()
	report, err := RunThresholdExperiment(classes, extended)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Classes) != len(classes) {
		t.Fatalf("got %d classes, want %d", len(report.Classes), len(classes))
	}
	return report
}

func comparison(t *testing.T, report ThresholdReport, first, second string) ThresholdComparison {
	t.Helper()
	for _, c := range report.Comparisons {
		if c.First == first && c.Second == second {
			return c
		}
	}
	t.Fatalf("missing comparison %s vs %s", first, second)
	return ThresholdComparison{}
}

func TestSecondAxisCalibration(t *testing.T) {
	report := runThresholds(t, CorpusClasses(), false)
	wantDilations := [][3]uint64{{1605, 469, 64}, {1671, 577, 142}, {384, 0, 0}}
	for i, row := range report.Classes {
		if len(row.Dilations) != 3 || len(row.Markers) != 3 {
			t.Fatalf("%s: expected the original 3×3 grid", row.Label)
		}
		for width, want := range wantDilations[i] {
			if got := row.Dilations[AdjacencyWidth(width+1)].Count; got != want {
				t.Errorf("%s width %d: got %d dilations, want %d", row.Label, width+1, got, want)
			}
		}
		for name, rate := range row.Markers {
			if rate.Count != 0 {
				t.Errorf("%s %s: expected zero markers, got %d", row.Label, name, rate.Count)
			}
		}
	}
	if len(report.Comparisons) != 3 {
		t.Fatal("expected all three threshold pairs")
	}
	for _, c := range report.Comparisons {
		if c.KendallTauB != nil || len(c.Reversals) != 0 {
			t.Errorf("all-zero marker rates must yield undefined correlation and no reversals: %+v", c)
		}
	}
}

func TestSecondAxisShortRuns(t *testing.T) {
	report := runThresholds(t, CorpusClasses(), true)
	want := [][4]uint64{{318, 182, 159, 4}, {443, 241, 147, 50}, {1344, 1152, 960, 768}}
	for i, row := range report.Classes {
		for j, name := range []string{"lin4", "lin5", "lin6", "lin7"} {
			if got := row.Markers[name].Count; got != want[i][j] {
				t.Errorf("%s %s: got %d markers, want %d", row.Label, name, got, want[i][j])
			}
		}
	}

	c := comparison(t, report, "lin4", "lin6")
	if c.KendallTauB == nil || *c.KendallTauB != 1.0/3 || len(c.Reversals) != 1 {
		t.Fatalf("expected one reversal and tau-b = 1/3, got %+v", c)
	}
	r := c.Reversals[0]
	wantWindows := []WindowSupport{{1024, 5, 7}, {2048, 2, 3}}
	if r.HigherFirst != "code" || r.HigherSecond != "prose" || r.MatchingHalves != 2 ||
		!slices.Equal(r.Windows, wantWindows) || r.Repeated {
		t.Errorf("unexpected support for code/prose reversal: %+v", r)
	}
	t.Logf("lin4 vs lin6: %+v", r)
}

func TestSecondAxisExpanded(t *testing.T) {
	report := runThresholds(t, PaddedCorpusClasses(), true)
	wantBits := []uint64{8568, 10504, 30272}
	wantMarkers := map[string][3]uint64{
		"pow2": {7, 8, 15}, "pow3": {4, 5, 9},
		"lin4": {446, 699, 2217}, "lin8": {64, 128, 56},
		"lin12": {42, 85, 37}, "lin16": {32, 64, 28},
	}
	for i, row := range report.Classes {
		if row.Bits != wantBits[i] {
			t.Errorf("%s: got %d bits, want %d", row.Label, row.Bits, wantBits[i])
		}
		for name, counts := range wantMarkers {
			got := row.Markers[name]
			if got.Count != counts[i] || got.PerBit != float64(counts[i])/float64(wantBits[i]) {
				t.Errorf("%s %s: got %+v, want %d markers", row.Label, name, got, counts[i])
			}
		}
		t.Logf("%s: %v", row.Label, row.Markers)
	}
	c := comparison(t, report, "pow2", "pow3")
	if len(c.Reversals) != 1 {
		t.Fatalf("expected one whole-stream reversal, got %+v", c)
	}
	r := c.Reversals[0]
	if r.HigherFirst != "prose+zeros" || r.HigherSecond != "code+zeros" || r.MatchingHalves != 1 ||
		!slices.Equal(r.Windows, []WindowSupport{{1024, 0, 8}, {2048, 0, 4}}) {
		t.Errorf("unexpected padded reversal: %+v", r)
	}
	for _, pair := range report.Comparisons {
		for _, reversal := range pair.Reversals {
			if reversal.Repeated {
				t.Errorf("unexpected repeated reversal: %+v", pair)
			}
		}
	}
}

func TestThresholdRepeatedReversal(t *testing.T) {
	// Equal-length blocks: two runs of eight vs one run of nine.
	// pow2 favors the former and pow3 the latter in every full window.
	for _, blocks := range []int{64, 128} {
		classes := []CorpusClass{
			{"nine", bytes.Repeat([]byte{0, 0x7f, 0xff, 0xff}, blocks)},
			{"eight", bytes.Repeat([]byte{0, 0xff, 0, 0xff}, blocks)},
		}
		c := comparison(t, runThresholds(t, classes, false), "pow2", "pow3")
		if c.KendallTauB == nil || *c.KendallTauB != -1 || len(c.Reversals) != 1 {
			t.Fatalf("expected a strict reversal, got %+v", c)
		}
		r := c.Reversals[0]
		if r.MatchingHalves != 2 || r.Repeated != (blocks == 128) {
			t.Errorf("%d blocks: require two complete windows at each size: %+v", blocks, r)
		}
	}
}

func TestThresholdTies(t *testing.T) {
	// Equal rates at different lengths. pow2 ties eight and nine,
	// pow3 ties eight and none. Only one pair is strict under both.
	classes := []CorpusClass{
		{"eight", []byte{0, 0xff}},
		{"nine", []byte{0, 0x7f, 0, 0x7f}},
		{"none", []byte{0xff}},
	}
	c := comparison(t, runThresholds(t, classes, false), "pow2", "pow3")
	if c.KendallTauB == nil || *c.KendallTauB != 0.5 || len(c.Reversals) != 0 {
		t.Errorf("expected tau-b = 0.5 with no reversals, got %+v", c)
	}
}

func TestThresholdBoundary(t *testing.T) {
	// A 16-zero run straddles the last complete window and the partial tail.
	data := append(bytes.Repeat([]byte{0xff}, 127), 0, 0)
	report := runThresholds(t, []CorpusClass{{"tail", data}, {"ones", []byte{0xff}}}, false)
	row := report.Classes[0]
	if row.Markers["pow2"].Count != 2 || row.Markers["pow3"].Count != 1 || row.Markers["lin12"].Count != 1 {
		t.Errorf("zero-run state lost at window boundary: %v", row.Markers)
	}
}
