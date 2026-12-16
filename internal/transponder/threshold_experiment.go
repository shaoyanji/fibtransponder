package transponder

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
)

const markerWindow = 1024 // bits

// ThresholdReport stores each marginal once. Every width × threshold cell
// is measured, and the shared counts are checked before collapsing the grid.
type ThresholdReport struct {
	Classes     []ThresholdClass      `json:"classes"`
	Comparisons []ThresholdComparison `json:"comparisons"`
}

type ThresholdClass struct {
	Label     string                       `json:"label"`
	Bits      uint64                       `json:"bits"`
	Dilations map[AdjacencyWidth]EventRate `json:"dilations"`
	Markers   map[string]EventRate         `json:"markers"`
}

type EventRate struct {
	Count  uint64  `json:"count"`
	PerBit float64 `json:"perBit"`
}

// KendallTauB is nil if either threshold ties all classes.
type ThresholdComparison struct {
	First       string         `json:"first"`
	Second      string         `json:"second"`
	KendallTauB *float64       `json:"kendallTauB"`
	Reversals   []RankReversal `json:"reversals"`
}

// RankReversal records only strict reversals of whole-stream marker rates.
// The two labels name the higher-rate class under each threshold.
type RankReversal struct {
	HigherFirst    string          `json:"higherFirst"`
	HigherSecond   string          `json:"higherSecond"`
	MatchingHalves int             `json:"matchingHalves"`
	Windows        []WindowSupport `json:"windows"`
	Repeated       bool            `json:"repeated"`
}

type WindowSupport struct {
	Bits     int `json:"bits"`
	Matching int `json:"matching"`
	Total    int `json:"total"`
}

type markerSeries struct {
	total    uint64
	midpoint uint64
	// Cumulative marker counts at complete 1024-bit boundaries, including zero.
	prefix []uint64
}

// RunThresholdExperiment uses the original three thresholds by default.
// Extended runs sweep the short zero runs in the original fixtures and the
// proposed 16-zero interval. Each class starts with fresh default seeds.
func RunThresholdExperiment(classes []CorpusClass, extended bool) (ThresholdReport, error) {
	if len(classes) < 2 {
		return ThresholdReport{}, fmt.Errorf("need at least two classes")
	}
	thresholds := []JointCalibration{
		{Name: "pow2", Threshold: ThresholdDefault},
		{Name: "pow3", Threshold: ThresholdPow3},
		{Name: "lin12", Threshold: ThresholdLinear},
	}
	if extended {
		for _, interval := range []uint64{4, 5, 6, 7, 8, 16} {
			thresholds = append(thresholds, JointCalibration{
				Name:      fmt.Sprintf("lin%d", interval),
				Threshold: MarkerThresholdConfig{Family: Linear, Min: interval},
			})
		}
	}
	var grid []JointCalibration
	for _, width := range []AdjacencyWidth{Width1, Width2, Width3} {
		for _, cal := range thresholds {
			cal.Width = width
			grid = append(grid, cal)
		}
	}

	var report ThresholdReport
	var samples [][]markerSeries
	seen := make(map[string]bool)
	for _, class := range classes {
		if class.Label == "" || seen[class.Label] || len(class.Data) == 0 {
			return ThresholdReport{}, fmt.Errorf("class %q requires a unique nonempty label and nonempty input", class.Label)
		}
		seen[class.Label] = true
		row, series, err := measureThresholds(class, grid, len(thresholds))
		if err != nil {
			return ThresholdReport{}, err
		}
		report.Classes = append(report.Classes, row)
		samples = append(samples, series)
	}

	for i, first := range thresholds {
		for j := i + 1; j < len(thresholds); j++ {
			comparison := compareThresholds(report.Classes, samples, i, j)
			comparison.First = first.Name
			comparison.Second = thresholds[j].Name
			report.Comparisons = append(report.Comparisons, comparison)
		}
	}
	return report, nil
}

func measureThresholds(class CorpusClass, grid []JointCalibration, thresholdCount int) (ThresholdClass, []markerSeries, error) {
	row := ThresholdClass{
		Label:     class.Label,
		Bits:      uint64(len(class.Data)) * 8,
		Dilations: make(map[AdjacencyWidth]EventRate),
		Markers:   make(map[string]EventRate),
	}
	array := NewJointArray(grid)
	series := make([]markerSeries, thresholdCount)
	for i := range series {
		series[i].prefix = []uint64{0}
	}

	// Sample one continuous MSB-first stream. A run spanning a boundary
	// contributes to the interval in which the marker actually fires.
	var pos uint64
	for _, b := range class.Data {
		for shift := 7; shift >= 0; shift-- {
			array.advance((b >> shift) & 1)
			pos++
			if pos != row.Bits/2 && pos%markerWindow != 0 && pos != row.Bits {
				continue
			}
			if err := checkGrid(array.Transponders, thresholdCount); err != nil {
				return row, nil, fmt.Errorf("%s at bit %d: %w", class.Label, pos, err)
			}
			for i, detector := range array.Transponders[:thresholdCount] {
				count := detector.State.Markers
				if pos == row.Bits/2 {
					series[i].midpoint = count
				}
				if pos%markerWindow == 0 {
					series[i].prefix = append(series[i].prefix, count)
				}
				series[i].total = count
			}
		}
	}
	rate := func(count uint64) EventRate {
		return EventRate{Count: count, PerBit: float64(count) / float64(row.Bits)}
	}
	for _, detector := range array.Transponders {
		row.Dilations[detector.Width] = rate(detector.State.Dilations)
		row.Markers[detector.Name] = rate(detector.State.Markers)
	}
	return row, series, nil
}

// The grid is width-major. Compare each cell to its row's first threshold
// for dilation and to its column's first width for markers.
func checkGrid(grid []JointTransponder, columns int) error {
	for i := range grid {
		cell := &grid[i]
		if cell.State.Dilations != grid[i-i%columns].State.Dilations {
			return fmt.Errorf("dilation count varies by threshold at width %d", cell.Width)
		}
		if cell.State.Markers != grid[i%columns].State.Markers {
			return fmt.Errorf("marker count varies by width for %s", cell.Name)
		}
	}
	return nil
}

// Compare a/aBits and b/bBits exactly, including for large files.
func compareRates(a, aBits, b, bBits uint64) int {
	ah, al := bits.Mul64(a, bBits)
	bh, bl := bits.Mul64(b, aBits)
	if ah != bh {
		return cmp.Compare(ah, bh)
	}
	return cmp.Compare(al, bl)
}

func compareThresholds(rows []ThresholdClass, samples [][]markerSeries, first, second int) ThresholdComparison {
	out := ThresholdComparison{Reversals: []RankReversal{}}
	var score, untiedFirst, untiedSecond float64
	for i, a := range rows {
		for j := i + 1; j < len(rows); j++ {
			b := rows[j]
			x := compareRates(samples[i][first].total, a.Bits, samples[j][first].total, b.Bits)
			y := compareRates(samples[i][second].total, a.Bits, samples[j][second].total, b.Bits)
			if x != 0 {
				untiedFirst++
			}
			if y != 0 {
				untiedSecond++
			}
			score += float64(x * y)
			if x*y == -1 {
				higher, lower := i, j
				if x < 0 {
					higher, lower = j, i
				}
				reversal := checkReversal(rows[higher], rows[lower], samples[higher], samples[lower], first, second)
				out.Reversals = append(out.Reversals, reversal)
			}
		}
	}
	if untiedFirst > 0 && untiedSecond > 0 {
		tau := score / math.Sqrt(untiedFirst*untiedSecond)
		out.KendallTauB = &tau
	}
	return out
}

func checkReversal(a, b ThresholdClass, left, right []markerSeries, first, second int) RankReversal {
	r := RankReversal{HigherFirst: a.Label, HigherSecond: b.Label}
	for half := range 2 {
		order := func(index int) int {
			x, y := left[index], right[index]
			if half == 0 {
				return compareRates(x.midpoint, a.Bits, y.midpoint, b.Bits)
			}
			return compareRates(x.total-x.midpoint, a.Bits, y.total-y.midpoint, b.Bits)
		}
		if order(first) > 0 && order(second) < 0 {
			r.MatchingHalves++
		}
	}

	// Compare only full windows present on both sides. Equal window lengths
	// let us compare counts directly. Ties never count as supporting evidence.
	r.Repeated = r.MatchingHalves == 2
	for _, stride := range []int{1, 2} {
		w := WindowSupport{Bits: markerWindow * stride}
		w.Total = (min(len(left[first].prefix), len(right[first].prefix)) - 1) / stride
		for i := range w.Total {
			start := i * stride
			count := func(s markerSeries) uint64 {
				return s.prefix[start+stride] - s.prefix[start]
			}
			if count(left[first]) > count(right[first]) && count(left[second]) < count(right[second]) {
				w.Matching++
			}
		}
		r.Windows = append(r.Windows, w)
		r.Repeated = r.Repeated && w.Total >= 2 && w.Matching == w.Total
	}
	return r
}
