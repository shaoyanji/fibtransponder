package adapter

// Package adapter is the universal bridge between the sensorium and FSVM.
//
// Architecture
//
//	Sensorium (photonic, acoustic, electrical, visual)
//	        │
//	        ▼
//	  [Transducer] → native samples (float64, byte, photon count)
//	        │
//	        ▼
//	  [Adapter Pipeline] → buffering, windowing, transforms, quantization
//	        │
//	        ▼
//	      FSVM ← uniform bit/token stream
//
// The adapter layer is the ONLY medium-specific code in the system.
// FSVM core is substrate-agnostic — the same state machine runs unchanged
// whether its input comes from a microphone, a photodiode, or a file.
//
// Design principles
//
//   1. Push in, pull out. Sensors push data asynchronously; FSVM pulls
//      bits synchronously. The adapter decouples these rates.
//   2. Windowing is primitive. Every medium can configure frame size and
//      overlap. Transforms operate on frames, not the whole stream.
//   3. Transforms are pluggable. FFT, WHT, autocorrelation, or none.
//      The adapter quantizes transform output into bits.
//   4. Quantization is adaptive. Fixed thresholds, learned thresholds,
//      or entropy-preserving coding — all live here, not in FSVM.

import (
	"errors"
	mbits "math/bits"
	"sync"

	"github.com/shaoyanji/fibtransponder/internal/signal/autocorr"
	"github.com/shaoyanji/fibtransponder/internal/signal/fft"
	"github.com/shaoyanji/fibtransponder/internal/signal/multiscale"
	"github.com/shaoyanji/fibtransponder/internal/signal/wht"
	"github.com/shaoyanji/fibtransponder/internal/signal/window"
)

// Medium identifies the physical or virtual substrate.
type Medium uint8

const (
	MediumUnknown    Medium = iota
	MediumElectrical        // Direct digital bits
	MediumPhotonic          // Light intensity → threshold
	MediumAcoustic          // Sound amplitude → FFT → spectral tokens
	MediumVisual            // Pixel/feature vectors
)

func (m Medium) String() string {
	switch m {
	case MediumElectrical:
		return "electrical"
	case MediumPhotonic:
		return "photonic"
	case MediumAcoustic:
		return "acoustic"
	case MediumVisual:
		return "visual"
	default:
		return "unknown"
	}
}

// Transform selects the signal decomposition applied per frame.
type Transform uint8

const (
	TransformNone Transform = iota
	TransformFFT
	TransformWHT
	TransformAutocorr
)

func (t Transform) String() string {
	switch t {
	case TransformNone:
		return "none"
	case TransformFFT:
		return "fft"
	case TransformWHT:
		return "wht"
	case TransformAutocorr:
		return "autocorr"
	default:
		return "unknown"
	}
}

// PipelineConfig tunes the adapter for a specific medium and use case.
type PipelineConfig struct {
	Medium      Medium    // substrate identifier (telemetry only)
	FrameSize   int       // samples per analysis frame (power of 2 recommended)
	Overlap     int       // samples overlapped between consecutive frames
	Transform   Transform // signal decomposition per frame
	QuantLevels int       // quantization levels (2 = binary, 4 = 2-bit, etc.)
	WindowFn    window.Kind

	// Medium-specific tuning
	Threshold float64 // for photonic/electrical thresholding

	// Multiscale analysis on the quantized output bit stream.
	// If AnalysisWindowSize > 0, a multiscale.Slider is attached
	// to the pipeline and summaries are computed as bits are produced.
	AnalysisWindowSize int
	AnalysisOverlap    int
}

// DefaultConfig returns a sensible default for electrical/bit streams.
func DefaultConfig() PipelineConfig {
	return PipelineConfig{
		Medium:      MediumElectrical,
		FrameSize:   64,
		Overlap:     0,
		Transform:   TransformNone,
		QuantLevels: 2,
		WindowFn:    window.Rectangular,
	}
}

// Validate checks configuration consistency.
func (c PipelineConfig) Validate() error {
	if c.FrameSize <= 0 {
		return errors.New("frame size must be > 0")
	}
	if c.Overlap < 0 || c.Overlap >= c.FrameSize {
		return errors.New("overlap must be in [0, frameSize)")
	}
	if c.QuantLevels < 2 {
		return errors.New("quant levels must be >= 2")
	}
	if c.Transform > TransformAutocorr {
		return errors.New("unknown transform")
	}
	if c.Transform == TransformFFT || c.Transform == TransformWHT {
		if c.FrameSize < 2 || c.FrameSize&(c.FrameSize-1) != 0 {
			return errors.New("fft/wht transforms require frame size to be a power of two >= 2")
		}
	}
	return nil
}

// Pipeline is the universal adapter: push samples in, pull bits out.
//
// It implements fsvm.Adapter so it plugs directly into the state machine.
// The zero value is NOT usable — use NewPipeline.
type Pipeline struct {
	cfg PipelineConfig

	// Input side: samples accumulate here
	samples []float64 // circular buffer, length = frameSize
	write   int       // write head in samples
	filled  bool      // true once samples has wrapped at least once
	pending bool      // true if new data arrived since last frame process

	// Output side: quantized bits queued for FSVM
	out    []byte
	outPos int

	// Frame processing state
	frameCount uint64
	dropCount  uint64 // samples dropped due to backpressure

	// Overlap management
	hop int // frameSize - overlap

	// Optional multiscale analysis on output bits
	slider *multiscale.Slider

	// Thread safety (optional — disabled if mu == nil, but we always init)
	mu sync.Mutex
}

// NewPipeline creates an adapter pipeline for a given configuration.
func NewPipeline(cfg PipelineConfig) (*Pipeline, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	p := &Pipeline{
		cfg:     cfg,
		samples: make([]float64, cfg.FrameSize),
		out:     make([]byte, 0, cfg.FrameSize),
		hop:     cfg.FrameSize - cfg.Overlap,
	}
	if p.hop <= 0 {
		p.hop = cfg.FrameSize // full frames, no overlap
	}
	if cfg.AnalysisWindowSize > 0 {
		slider, err := multiscale.NewSlider(cfg.AnalysisWindowSize, cfg.AnalysisOverlap)
		if err != nil {
			return nil, err
		}
		p.slider = slider
	}
	return p, nil
}

// Medium returns the substrate this pipeline is configured for.
func (p *Pipeline) Medium() Medium { return p.cfg.Medium }

// ------------------------------------------------------------------
// Push side: medium-specific sample injection
// ------------------------------------------------------------------

// PushFloat feeds a floating-point sample (acoustic amplitude, photon
// intensity, etc.) into the pipeline.
func (p *Pipeline) PushFloat(v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.samples[p.write] = v
	p.write++
	p.pending = true
	if p.write >= len(p.samples) {
		p.write = 0
		p.filled = true
	}

	// When we have a complete frame, process it
	if p.filled && p.write%p.hop == 0 {
		p.processFrame()
		p.pending = false
	}
}

// PushBit feeds a single binary sample (electrical/digital).
func (p *Pipeline) PushBit(b byte) {
	var v float64
	if b&1 == 1 {
		v = 1.0
	}
	p.PushFloat(v)
}

// PushByte feeds 8 bits from a byte, LSB-first.
func (p *Pipeline) PushByte(b byte) {
	for i := 0; i < 8; i++ {
		p.PushBit((b >> i) & 1)
	}
}

// ------------------------------------------------------------------
// Pull side: fsvm.Adapter implementation
// ------------------------------------------------------------------

// Next returns the next quantized bit (0 or 1) and true, or false if
// the output queue is empty.
func (p *Pipeline) Next() (byte, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.outPos >= len(p.out) {
		return 0, false
	}
	b := p.out[p.outPos] & 1
	p.outPos++
	// Compact slice if we've consumed a lot
	if p.outPos > 1024 {
		p.out = p.out[p.outPos:]
		p.outPos = 0
	}
	return b, true
}

// NextWord returns up to 64 bits packed into a uint64. The second
// return value is the actual number of bits (0–64).
func (p *Pipeline) NextWord() (uint64, int, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	avail := len(p.out) - p.outPos
	if avail <= 0 {
		return 0, 0, false
	}
	n := avail
	if n > 64 {
		n = 64
	}
	var w uint64
	for i := 0; i < n; i++ {
		if p.out[p.outPos+i]&1 == 1 {
			w |= 1 << i
		}
	}
	p.outPos += n
	if p.outPos > 1024 {
		p.out = p.out[p.outPos:]
		p.outPos = 0
	}
	return w, n, true
}

// Flush forces any partial frame through the transform pipeline.
func (p *Pipeline) Flush() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.pending {
		p.processFrame()
		p.pending = false
	}
}

// ------------------------------------------------------------------
// Internal frame processing
// ------------------------------------------------------------------

func (p *Pipeline) processFrame() {
	p.frameCount++

	// Extract frame from circular buffer in chronological order
	frame := make([]float64, p.cfg.FrameSize)
	start := p.write // oldest sample is at write (circular)
	for i := 0; i < p.cfg.FrameSize; i++ {
		idx := (start + i) % p.cfg.FrameSize
		frame[i] = p.samples[idx]
	}

	// Apply window function
	window.Apply(frame, p.cfg.WindowFn)

	// Apply transform
	before := len(p.out)
	switch p.cfg.Transform {
	case TransformNone:
		p.quantizeDirect(frame)
	case TransformFFT:
		p.quantizeFFT(frame)
	case TransformWHT:
		p.quantizeWHT(frame)
	case TransformAutocorr:
		p.quantizeAutocorr(frame)
	default:
		p.quantizeDirect(frame)
	}

	// Feed newly produced bits into multiscale analysis
	if p.slider != nil {
		p.slider.Push(p.out[before:])
	}
}

// thresholdBits maps each sample to 1 if sample >= cfg.Threshold, else 0.
// A Threshold of 0 means the default midpoint 0.5.
func (p *Pipeline) thresholdBits(frame []float64) []byte {
	thr := p.cfg.Threshold
	if thr == 0 {
		thr = 0.5 // default midpoint
	}
	bits := make([]byte, len(frame))
	for i, v := range frame {
		if v >= thr {
			bits[i] = 1
		}
	}
	return bits
}

// emitThermometer appends QuantLevels-1 bits for a ratio in [0,1].
// Bit i (0-indexed) is 1 iff ratio >= (i+1)/QuantLevels.
func (p *Pipeline) emitThermometer(ratio float64) {
	levels := p.cfg.QuantLevels
	for i := 0; i < levels-1; i++ {
		if ratio >= float64(i+1)/float64(levels) {
			p.out = append(p.out, 1)
		} else {
			p.out = append(p.out, 0)
		}
	}
}

// quantizeDirect thresholds each sample independently (see thresholdBits).
// Output arity: FrameSize bits.
func (p *Pipeline) quantizeDirect(frame []float64) {
	p.out = append(p.out, p.thresholdBits(frame)...)
}

// quantizeFFT emits a thermometer code of the high-frequency share of the
// spectral power of the raw (already windowed) frame. It is an energy-ratio
// quantizer only.
//
// Computation: FFT of the frame, power per bin. Only bins 1..n/2 inclusive
// are used: DC (bin 0) and the mirror bins above n/2 are excluded. With
// m = n/2 usable bins, the low band is the first m/2 bins (1..m/2) and the
// high band is the remainder (m/2+1..n/2). ratio = high/(low+high), or 0 if
// the total is 0 (so silence yields all zeros).
//
// Output arity: QuantLevels-1 bits (see emitThermometer). Requires FrameSize
// to be a power of two >= 2 (enforced by Validate).
func (p *Pipeline) quantizeFFT(frame []float64) {
	n := len(frame)
	buf := make([]complex128, n)
	for i, v := range frame {
		buf[i] = complex(v, 0)
	}
	fft.FFT(buf)
	pow := make([]float64, n)
	fft.PowerInto(pow, buf)

	m := n / 2
	split := m / 2 // bins 1..split are low, split+1..m are high
	var low, high float64
	for k := 1; k <= m; k++ {
		if k <= split {
			low += pow[k]
		} else {
			high += pow[k]
		}
	}
	p.emitThermometer(ratioOf(high, low+high))
}

// quantizeWHT emits a thermometer code of the high-sequency share of the
// Walsh-Hadamard power of the thresholded frame. It is an energy-ratio
// quantizer only.
//
// The frame is thresholded to bits (amplitude beyond the threshold is
// discarded), mapped to +/-1, and transformed with wht.FWHT. FWHT yields
// coefficients in natural (Hadamard) order, so each index is first mapped to
// its sequency rank (bit-reverse, then Gray-decode); rank 0 is the constant
// term. Coefficient 0 (DC-like) is excluded. Of ranks 1..n-1, low is
// 1..n/2-1 and high is n/2..n-1. ratio = high/(low+high), or 0 if the total
// is 0.
//
// Output arity: QuantLevels-1 bits. This intentionally differs from the
// earlier placeholder, which emitted FrameSize direct bits. Requires
// FrameSize to be a power of two >= 2 (enforced by Validate).
func (p *Pipeline) quantizeWHT(frame []float64) {
	n := len(frame)
	bits := p.thresholdBits(frame)
	a := make([]int, n)
	wht.FillBoolToBipolar(a, bits)
	wht.FWHT(a)
	pow := make([]int64, n)
	wht.PowerInto(pow, a)

	width := mbits.Len(uint(n)) - 1 // log2(n)
	var low, high float64
	for k := 1; k < n; k++ {
		rank := sequencyRank(k, width)
		if rank < n/2 {
			low += float64(pow[k])
		} else {
			high += float64(pow[k])
		}
	}
	p.emitThermometer(ratioOf(high, low+high))
}

// sequencyRank converts a natural-order Walsh-Hadamard index (width bits)
// to its sequency rank: bit-reverse, then Gray-decode.
func sequencyRank(k, width int) int {
	r := int(mbits.Reverse(uint(k)) >> (mbits.UintSize - width))
	for s := 1; s < width; s <<= 1 {
		r ^= r >> s
	}
	return r
}

func ratioOf(num, total float64) float64 {
	if total == 0 {
		return 0
	}
	return num / total
}

// quantizeAutocorr emits one bit from the lag-1 autocorrelation of the
// thresholded frame (amplitude beyond the threshold is discarded):
// 1 if autocorr.AtLag(bits, 1) >= 0, else 0 (zero maps to 1). QuantLevels
// does not apply; output arity is always 1 bit. Frames with fewer than 2
// samples emit 0.
func (p *Pipeline) quantizeAutocorr(frame []float64) {
	if len(frame) < 2 {
		p.out = append(p.out, 0)
		return
	}
	r := autocorr.AtLag(p.thresholdBits(frame), 1)
	if r >= 0 {
		p.out = append(p.out, 1)
	} else {
		p.out = append(p.out, 0)
	}
}

// ------------------------------------------------------------------
// Telemetry
// ------------------------------------------------------------------

// Stats reports pipeline performance.
type Stats struct {
	Medium          string
	FrameSize       int
	Overlap         int
	Transform       string
	FramesProcessed uint64
	QueueDepth      int // bits currently queued
}

// Stats returns a snapshot of pipeline telemetry.
func (p *Pipeline) Stats() Stats {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Stats{
		Medium:          p.cfg.Medium.String(),
		FrameSize:       p.cfg.FrameSize,
		Overlap:         p.cfg.Overlap,
		Transform:       p.cfg.Transform.String(),
		FramesProcessed: p.frameCount,
		QueueDepth:      len(p.out) - p.outPos,
	}
}

// Summaries returns multiscale summaries computed from the quantized output
// bit stream.  Returns nil if multiscale analysis is not enabled.
func (p *Pipeline) Summaries() []multiscale.Summary {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.slider == nil {
		return nil
	}
	return p.slider.Summaries()
}
