// Package render produces bounded summaries and exemplars.
//
// Status: experimental. There are no production importers yet.
//
// Claim boundary: exemplars are segment metadata only (position range,
// length, ones, density, divergence). They are not an interpretation of the
// segmentation and not a reconstructed stream, because segauto.Segment does
// not retain the underlying bits.
//
// Per docs/DESIGN.md section 7, output degrades before ingest does, the
// exemplar set is bounded and deterministic, and hypotheses are never
// enumerated.
package render

import (
	"fmt"
	"sort"

	"github.com/shaoyanji/fibtransponder/internal/segauto"
)

// maxExemplars is the hard ceiling on exemplars returned by RenderSegments.
const maxExemplars = 16

type Summary struct {
	R         uint32
	Dilations uint64
	ZeroRun   uint64
	LenBits   uint64
}

type Exemplar struct {
	Name string
	// Bits is a position range such as "bits[10:42)" (end exclusive). It is
	// not reconstructed bit contents; segments do not retain bits.
	Bits  string
	Notes string
}

// Render returns the summary unchanged with nil exemplars. A Summary holds no
// segment or bit data, so this is summary-only degradation. Use
// RenderSegments to extract exemplars from completed segments.
func Render(sum Summary, budgetMicros int64) (Summary, []Exemplar) {
	return sum, nil
}

// RenderSegments returns sum unchanged plus a bounded, deterministic set of
// exemplars drawn from segs.
//
// budgetMicros is a coarse guard, not a measured timing guarantee. A value
// <= 0 yields no exemplars. Otherwise at most min(16, 1+budgetMicros/1000)
// exemplars are returned.
//
// Empty or invalid segments (End <= Start) are skipped. Segments are ranked
// by Divergence descending, then longer length, then earlier Start, then
// earlier End, so the result does not depend on input order. segs is not
// modified.
func RenderSegments(sum Summary, segs []segauto.Segment, budgetMicros int64) (Summary, []Exemplar) {
	if budgetMicros <= 0 {
		return sum, nil
	}
	limit := maxExemplars
	if c := 1 + budgetMicros/1000; c < int64(limit) {
		limit = int(c)
	}

	valid := make([]segauto.Segment, 0, len(segs))
	for _, s := range segs {
		if s.End > s.Start {
			valid = append(valid, s)
		}
	}
	if len(valid) == 0 {
		return sum, nil
	}

	sort.Slice(valid, func(i, j int) bool {
		a, b := valid[i], valid[j]
		if da, db := a.Divergence(), b.Divergence(); da != db {
			return da > db
		}
		if la, lb := a.End-a.Start, b.End-b.Start; la != lb {
			return la > lb
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		return a.End < b.End
	})
	if len(valid) > limit {
		valid = valid[:limit]
	}

	out := make([]Exemplar, len(valid))
	for i, s := range valid {
		out[i] = Exemplar{
			Name: fmt.Sprintf("segment@%d", s.Start),
			Bits: fmt.Sprintf("bits[%d:%d)", s.Start, s.End),
			Notes: fmt.Sprintf("len=%d ones=%d density=%.3f divergence=%d",
				s.End-s.Start, s.Ones, s.Density(), s.Divergence()),
		}
	}
	return sum, out
}
