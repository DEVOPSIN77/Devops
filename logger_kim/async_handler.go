package logger_kim

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type AsyncHandler struct {
	inner    Handler
	ch       chan Entry
	wg       sync.WaitGroup
	once     sync.Once
	stopCh   chan struct{}
	opts     AsyncOptions
	overflow uint64
}

type AsyncOptions struct {
	BufferSize   int
	FlushTimeout time.Duration
	DropOnFull   bool
}

func NewAsyncHandler(inner Handler, opts AsyncOptions) *AsyncHandler {
	if opts.BufferSize <= 0 {
		opts.BufferSize = 1024
	}
	if opts.FlushTimeout <= 0 {
		opts.FlushTimeout = 10 * time.Second
	}
	h := &AsyncHandler{
		inner:  inner,
		ch:     make(chan Entry, opts.BufferSize),
		stopCh: make(chan struct{}),
		opts:   opts,
	}
	h.wg.Add(1)
	go h.worker()
	return h
}

func (h *AsyncHandler) worker() {
	defer h.wg.Done()
	for {
		select {
		case entry, ok := <-h.ch:
			if !ok {
				return
			}
			if err := h.inner.Handle(context.Background(), entry); err != nil {
				fmt.Printf("logger_kim/async: inner handler error: %v\n", err)
			}
		case <-h.stopCh:
			deadline := time.After(h.opts.FlushTimeout)
		drainLoop:
			for {
				select {
				case entry := <-h.ch:
					_ = h.inner.Handle(context.Background(), entry)
				case <-deadline:
					break drainLoop
				}
			}
			return
		}
	}
}

func (h *AsyncHandler) Handle(_ context.Context, entry Entry) error {
	if h.opts.DropOnFull {
		select {
		case h.ch <- entry:
		default:
			atomic.AddUint64(&h.overflow, 1)
		}
		return nil
	}
	h.ch <- entry
	return nil
}

func (h *AsyncHandler) Close() error {
	var err error
	h.once.Do(func() {
		close(h.stopCh)
		done := make(chan struct{})
		go func() { h.wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(h.opts.FlushTimeout):
		}
		err = h.inner.Close()
	})
	return err
}

func (h *AsyncHandler) Enabled(level Level) bool  { return h.inner.Enabled(level) }
func (h *AsyncHandler) SetLevel(level Level)       { h.inner.SetLevel(level) }
func (h *AsyncHandler) DroppedCount() uint64       { return atomic.LoadUint64(&h.overflow) }
func (h *AsyncHandler) BufferLen() int             { return len(h.ch) }
