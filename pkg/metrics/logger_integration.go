package metrics

import (
	"sync/atomic"
	"time"
)

type LoggerStateProvider interface {
	BufferLen() int
	BufferCapacity() int
	ServiceName() string
}

type LoggerMetricsCollector struct {
	provider LoggerStateProvider
	interval time.Duration
	stopCh   chan struct{}
}

func NewLoggerMetricsCollector(p LoggerStateProvider, interval time.Duration) *LoggerMetricsCollector {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return &LoggerMetricsCollector{
		provider: p,
		interval: interval,
		stopCh:   make(chan struct{}),
	}
}

func (c *LoggerMetricsCollector) Run() {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	service := c.provider.ServiceName()

	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			LoggerBufferSize.WithLabelValues(service).Set(float64(c.provider.BufferLen()))
		}
	}
}

func (c *LoggerMetricsCollector) Stop() {
	close(c.stopCh)
}

func OnEventProcessed(level, service, handler string) {
	LoggerEventsTotal.WithLabelValues(level, service, handler).Inc()
}

func OnEventDropped(service, handler string) {
	LoggerDroppedEvents.WithLabelValues(service, handler).Inc()
}

func OnOpenSearchSend(duration time.Duration, err error) {
	OpenSearchSendLatency.Observe(duration.Seconds())
	if err != nil {
		OpenSearchSendErrors.Inc()
	}
}

type AtomicBufferProvider struct {
	service string
	cap     int
	cur     *int64
}

func NewAtomicBufferProvider(service string, capacity int, counter *int64) *AtomicBufferProvider {
	return &AtomicBufferProvider{service: service, cap: capacity, cur: counter}
}

func (p *AtomicBufferProvider) BufferLen() int {
	return int(atomic.LoadInt64(p.cur))
}

func (p *AtomicBufferProvider) BufferCapacity() int {
	return p.cap
}

func (p *AtomicBufferProvider) ServiceName() string {
	return p.service
}
