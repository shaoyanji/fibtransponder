package transponder

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// Threshold replication harness (queue task 13).
//
// This file ships a protocol and a harness only. It makes no empirical claim:
// the exploratory result (prose/code order reverses between some linear
// intervals on the original samples, never Repeated) has not been replicated
// by anything here. The plan below is frozen before any independent corpus
// has been measured.

// ReplicationPair names two linear-interval thresholds whose whole-stream
// rank order is pre-registered for a reversal test. First and Second match
// the threshold names used by RunThresholdExperiment's extended grid.
type ReplicationPair struct {
	First  string `json:"first"`
	Second string `json:"second"`
}

// ReplicationPlan is the pre-registered plan. Do not edit it after seeing
// results from independent corpora; a different plan is a different protocol.
//
// Repeated criterion (unchanged from RankReversal.Repeated): the reversal
// direction must hold in both halves of the stream and in every paired
// complete window at each size in WindowBits, with at least two complete
// windows at each size. Ties never count as supporting evidence.
type ReplicationPlan struct {
	Intervals  []uint64          `json:"intervals"`
	Pairs      []ReplicationPair `json:"pairs"`
	WindowBits []int             `json:"windowBits"`
	Halves     int               `json:"halves"`
}

// PreRegisteredReplicationPlan returns a fresh copy of the frozen plan.
func PreRegisteredReplicationPlan() ReplicationPlan {
	return ReplicationPlan{
		Intervals: []uint64{4, 5, 6, 7},
		Pairs: []ReplicationPair{
			{"lin4", "lin6"},
			{"lin5", "lin6"},
			{"lin6", "lin7"},
		},
		WindowBits: []int{1024, 2048},
		Halves:     2,
	}
}

// minReplicationBits is the smallest corpus for which the Repeated criterion
// is assessable: two complete 2048-bit windows.
const minReplicationBits = 2 * 2048

// ReplicationClass is a caller-supplied corpus with provenance.
//
// Source and Unpadded are caller attestations, not proof. The harness can
// only check mechanically that the bytes differ from the original and padded
// fixtures and from each other (by SHA-256). It cannot verify that the data
// is truly independent, correctly described, or free of inserted padding.
type ReplicationClass struct {
	Label    string
	Source   string // free-text description of where the data came from
	Unpadded bool   // caller attests no zero padding was inserted
	Data     []byte
}

// ReplicationCorpus records the provenance of a measured corpus.
type ReplicationCorpus struct {
	Label  string `json:"label"`
	Source string `json:"source"`
	Bits   uint64 `json:"bits"`
	SHA256 string `json:"sha256"`
}

// PairVerdict is the outcome for one pre-registered pair. StrictReversal is
// true if any class pair has a strict whole-stream reversal. Repeated is true
// only if at least one such reversal satisfies the Repeated criterion.
type PairVerdict struct {
	ReplicationPair
	StrictReversal bool           `json:"strictReversal"`
	Repeated       bool           `json:"repeated"`
	Reversals      []RankReversal `json:"reversals"`
}

// ReplicationRates carries the whole-stream marker counts and rates for the
// pre-registered intervals only, so a verdict can be audited without rerunning.
type ReplicationRates struct {
	Label   string               `json:"label"`
	Markers map[string]EventRate `json:"markers"`
}

// ReplicationReport embeds the frozen plan and the corpus provenance. The
// verdicts cover only the pre-registered pairs.
type ReplicationReport struct {
	ReplicationPlan
	Corpora  []ReplicationCorpus `json:"corpora"`
	Rates    []ReplicationRates  `json:"rates"`
	Verdicts []PairVerdict       `json:"verdicts"`
}

// RunThresholdReplication validates the classes and evaluates the
// pre-registered plan using RunThresholdExperiment(classes, true).
//
// The extended run also measures other thresholds (pow2, pow3, lin12, lin8,
// lin16) and all other pairs. Those are not part of the plan and do not enter
// the verdicts.
func RunThresholdReplication(classes []ReplicationClass) (ReplicationReport, error) {
	if len(classes) < 2 {
		return ReplicationReport{}, fmt.Errorf("replication needs at least two classes, got %d", len(classes))
	}
	fixtures := make(map[[32]byte]string)
	for _, c := range CorpusClasses() {
		fixtures[sha256.Sum256(c.Data)] = "original fixture " + c.Label
	}
	for _, c := range PaddedCorpusClasses() {
		fixtures[sha256.Sum256(c.Data)] = "padded fixture " + c.Label
	}

	report := ReplicationReport{ReplicationPlan: PreRegisteredReplicationPlan()}
	labels := make(map[string]bool)
	hashes := make(map[[32]byte]string)
	measured := make([]CorpusClass, len(classes))
	for i, c := range classes {
		switch {
		case c.Label == "":
			return ReplicationReport{}, fmt.Errorf("class %d: label must be nonempty", i)
		case labels[c.Label]:
			return ReplicationReport{}, fmt.Errorf("class %q: duplicate label", c.Label)
		case c.Source == "":
			return ReplicationReport{}, fmt.Errorf("class %q: source description must be nonempty", c.Label)
		case !c.Unpadded:
			return ReplicationReport{}, fmt.Errorf("class %q: unpadded attestation is required", c.Label)
		case uint64(len(c.Data))*8 < minReplicationBits:
			return ReplicationReport{}, fmt.Errorf("class %q: %d bits is below the %d-bit minimum (two complete 2048-bit windows)", c.Label, len(c.Data)*8, minReplicationBits)
		}
		labels[c.Label] = true
		sum := sha256.Sum256(c.Data)
		if name, ok := fixtures[sum]; ok {
			return ReplicationReport{}, fmt.Errorf("class %q: bytes identical to %s; corpus must be independent of the exploratory samples", c.Label, name)
		}
		if other, ok := hashes[sum]; ok {
			return ReplicationReport{}, fmt.Errorf("class %q: duplicate corpus (same SHA-256 as %q)", c.Label, other)
		}
		hashes[sum] = c.Label
		measured[i] = CorpusClass{Label: c.Label, Data: bytes.Clone(c.Data)}
		report.Corpora = append(report.Corpora, ReplicationCorpus{
			Label:  c.Label,
			Source: c.Source,
			Bits:   uint64(len(c.Data)) * 8,
			SHA256: hex.EncodeToString(sum[:]),
		})
	}

	full, err := RunThresholdExperiment(measured, true)
	if err != nil {
		return ReplicationReport{}, err
	}
	for _, class := range full.Classes {
		rates := ReplicationRates{Label: class.Label, Markers: make(map[string]EventRate, len(report.Intervals))}
		for _, interval := range report.Intervals {
			name := fmt.Sprintf("lin%d", interval)
			rates.Markers[name] = class.Markers[name]
		}
		report.Rates = append(report.Rates, rates)
	}
	for _, pair := range report.Pairs {
		v := PairVerdict{ReplicationPair: pair, Reversals: []RankReversal{}}
		found := false
		for _, cmp := range full.Comparisons {
			if cmp.First != pair.First || cmp.Second != pair.Second {
				continue
			}
			found = true
			v.Reversals = cmp.Reversals
			v.StrictReversal = len(cmp.Reversals) > 0
			for _, r := range cmp.Reversals {
				v.Repeated = v.Repeated || r.Repeated
			}
		}
		if !found {
			return ReplicationReport{}, fmt.Errorf("pre-registered pair %s/%s missing from experiment", pair.First, pair.Second)
		}
		report.Verdicts = append(report.Verdicts, v)
	}
	return report, nil
}
