package logger_kim

import (
	"context"
	"math/rand"
	"sync"
	"time"
)

type SamplingHandler struct {
	inner     Handler
	config    SamplingConfig
	mu        sync.Mutex
	counters  [5]uint64
	lastReset time.Time
}

type SamplingConfig struct {
	Tick        time.Duration
	First       uint64
	Thereafter  uint64
	AlwaysPass  []Level
}

func NewSamplingHandler(inner Handler, cfg SamplingConfig) *SamplingHandler {
	if cfg.Tick <= 0 {
		cfg.Tick = time.Second
	}
	if cfg.First == 0 {
		cfg.First = 10
	}
	if cfg.Thereafter == 0 {
		cfg.Thereafter = 100
	}
	if len(cfg.AlwaysPass) == 0 {
		cfg.AlwaysPass = []Level{LevelError, LevelFatal}
	}
	return &SamplingHandler{
		inner:     inner,
		config:    cfg,
		lastReset: time.Now(),
	}
}

func (h *SamplingHandler) levelIndex(l Level) int {
	idx := int(l) + 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(h.counters) {
		idx = len(h.counters) - 1
	}
	return idx
}

func (h *SamplingHandler) shouldLog(level Level) bool {
	for _, al := range h.config.AlwaysPass {
		if level >= al {
			return true
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if now.Sub(h.lastReset) >= h.config.Tick {
		for i := range h.counters {
			h.counters[i] = 0
		}
		h.lastReset = now
	}
	idx := h.levelIndex(level)
	h.counters[idx]++
	n := h.counters[idx]
	if n <= h.config.First {
		return true
	}
	return (n-h.config.First)%h.config.Thereafter == 0
}

func (h *SamplingHandler) Handle(ctx context.Context, entry Entry) error {
	if !h.shouldLog(entry.Level) {
		return nil
	}
	return h.inner.Handle(ctx, entry)
}

func (h *SamplingHandler) Close() error             { return h.inner.Close() }
func (h *SamplingHandler) Enabled(l Level) bool     { return h.inner.Enabled(l) }
func (h *SamplingHandler) SetLevel(l Level)          { h.inner.SetLevel(l) }

type ProbabilisticHandler struct {
	inner Handler
	rate  float64
	rng   *rand.Rand
	mu    sync.Mutex
}

func NewProbabilisticHandler(inner Handler, rate float64) *ProbabilisticHandler {
	if rate < 0 {
		rate = 0
	}
	if rate > 1 {
		rate = 1
	}
	return &ProbabilisticHandler{
		inner: inner,
		rate:  rate,
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

func (h *ProbabilisticHandler) Handle(ctx context.Context, entry Entry) error {
	if entry.Level >= LevelError {
		return h.inner.Handle(ctx, entry)
	}
	h.mu.Lock()
	pass := h.rng.Float64() < h.rate
	h.mu.Unlock()
	if !pass {
		return nil
	}
	return h.inner.Handle(ctx, entry)
}

func (h *ProbabilisticHandler) Close() error         { return h.inner.Close() }
func (h *ProbabilisticHandler) Enabled(l Level) bool  { return h.inner.Enabled(l) }
func (h *ProbabilisticHandler) SetLevel(l Level)      { h.inner.SetLevel(l) }
