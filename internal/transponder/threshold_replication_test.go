package transponder

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// runsStream builds one 32-bit-aligned block: each zero run is followed by a
// single one bit, then the block is padded with ones. The block repeats.
func runsStream(runs []int, blocks int) []byte {
	var bits []byte
	for _, n := range runs {
		bits = append(bits, make([]byte, n)...)
		bits = append(bits, 1)
	}
	for len(bits)%32 != 0 {
		bits = append(bits, 1)
	}
	block := make([]byte, len(bits)/8)
	for i, b := range bits {
		block[i/8] |= b << (7 - i%8)
	}
	return bytes.Repeat(block, blocks)
}

func replClass(label string, data []byte) ReplicationClass {
	return ReplicationClass{Label: label, Source: "synthetic test", Unpadded: true, Data: data}
}

func TestReplicationPlanFrozen(t *testing.T) {
	want := ReplicationPlan{
		Intervals: []uint64{4, 5, 6, 7},
		Pairs: []ReplicationPair{
			{"lin4", "lin6"}, {"lin5", "lin6"}, {"lin6", "lin7"},
		},
		WindowBits: []int{1024, 2048},
		Halves:     2,
	}
	if got := PreRegisteredReplicationPlan(); !reflect.DeepEqual(got, want) {
		t.Errorf("plan changed: %+v", got)
	}
}

func TestReplicationRejections(t *testing.T) {
	good := func(label string, fill byte) ReplicationClass {
		return replClass(label, bytes.Repeat([]byte{fill}, 512))
	}
	tests := []struct {
		name    string
		classes []ReplicationClass
		want    string
	}{
		{"single class", []ReplicationClass{good("a", 1)}, "at least two"},
		{"original fixture", []ReplicationClass{replClass("a", CorpusProse), good("b", 2)}, "original fixture"},
		{"padded fixture", []ReplicationClass{good("a", 1), replClass("b", PaddedCorpusClasses()[0].Data)}, "padded fixture"},
		{"duplicate hash", []ReplicationClass{good("a", 1), good("b", 1)}, "duplicate corpus"},
		{"duplicate label", []ReplicationClass{good("a", 1), good("a", 2)}, "duplicate label"},
		{"empty label", []ReplicationClass{good("", 1), good("b", 2)}, "label"},
		{"missing source", []ReplicationClass{good("a", 1), {Label: "b", Unpadded: true, Data: bytes.Repeat([]byte{2}, 512)}}, "source"},
		{"missing attestation", []ReplicationClass{good("a", 1), {Label: "b", Source: "x", Data: bytes.Repeat([]byte{2}, 512)}}, "unpadded attestation"},
		{"too short", []ReplicationClass{good("a", 1), replClass("b", bytes.Repeat([]byte{2}, 511))}, "minimum"},
	}
	for _, tc := range tests {
		_, err := RunThresholdReplication(tc.classes)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got error %v, want substring %q", tc.name, err, tc.want)
		}
	}
}

func verdict(t *testing.T, r ReplicationReport, first, second string) PairVerdict {
	t.Helper()
	for _, v := range r.Verdicts {
		if v.First == first && v.Second == second {
			return v
		}
	}
	t.Fatalf("no verdict for %s/%s", first, second)
	return PairVerdict{}
}

func TestReplicationPositiveControl(t *testing.T) {
	// Per 32-bit block, "two" has two 6-zero runs and "one" has one 7-zero run.
	// lin6 favors "two" (2 vs 1) while lin7 favors "one" (0 vs 1).
	report, err := RunThresholdReplication([]ReplicationClass{
		replClass("two", runsStream([]int{6, 6}, 256)),
		replClass("one", runsStream([]int{7}, 256)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Corpora) != 2 || report.Corpora[0].Bits != 8192 || len(report.Corpora[0].SHA256) != 64 {
		t.Errorf("corpus metadata: %+v", report.Corpora)
	}
	v := verdict(t, report, "lin6", "lin7")
	if !v.StrictReversal || !v.Repeated || len(v.Reversals) != 1 {
		t.Errorf("expected repeated reversal for lin6/lin7: %+v", v)
	}
	if r := v.Reversals[0]; r.HigherFirst != "two" || r.HigherSecond != "one" {
		t.Errorf("unexpected direction: %+v", r)
	}
	if len(report.Verdicts) != 3 {
		t.Errorf("verdicts must cover exactly the pre-registered pairs: %d", len(report.Verdicts))
	}
	if len(report.Rates) != 2 || len(report.Rates[0].Markers) != 4 ||
		report.Rates[0].Markers["lin6"].Count <= report.Rates[1].Markers["lin6"].Count ||
		report.Rates[1].Markers["lin7"].Count <= report.Rates[0].Markers["lin7"].Count {
		t.Errorf("rates must carry the pre-registered intervals: %+v", report.Rates)
	}
}

func TestReplicationNegative(t *testing.T) {
	// One class has an 8-zero run per block and the other a 2-zero run, so the
	// first class is higher under every pre-registered threshold.
	report, err := RunThresholdReplication([]ReplicationClass{
		replClass("many", runsStream([]int{8}, 256)),
		replClass("none", runsStream([]int{2}, 256)),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range report.Verdicts {
		if v.StrictReversal || v.Repeated || len(v.Reversals) != 0 {
			t.Errorf("expected no reversal: %+v", v)
		}
	}
}
