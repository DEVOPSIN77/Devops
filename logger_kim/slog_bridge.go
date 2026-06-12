package logger_kim

import (
	"bytes"
	"context"
	"log"
	"log/slog"
	"strings"
	"time"
)

type SlogHandler struct {
	logger Logger
	attrs  []slog.Attr
	group  string
}

func NewSlogHandler(l Logger) *SlogHandler {
	return &SlogHandler{logger: l}
}

func (h *SlogHandler) Enabled(_ context.Context, level slog.Level) bool {
	switch {
	case level >= slog.LevelError:
		return true
	case level >= slog.LevelWarn:
		return true
	default:
		return true
	}
}

func (h *SlogHandler) Handle(ctx context.Context, r slog.Record) error {
	args := make([]any, 0, r.NumAttrs()*2+len(h.attrs)*2)

	for _, a := range h.attrs {
		key := h.prefixKey(a.Key)
		args = append(args, key, a.Value.Any())
	}

	r.Attrs(func(a slog.Attr) bool {
		key := h.prefixKey(a.Key)
		args = append(args, key, a.Value.Any())
		return true
	})

	msg := r.Message
	switch {
	case r.Level >= slog.LevelError:
		h.logger.WithContext(ctx).Error(msg, args...)
	case r.Level >= slog.LevelWarn:
		h.logger.WithContext(ctx).Warn(msg, args...)
	case r.Level >= slog.LevelInfo:
		h.logger.WithContext(ctx).Info(msg, args...)
	default:
		h.logger.WithContext(ctx).Debug(msg, args...)
	}
	return nil
}

func (h *SlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, len(h.attrs)+len(attrs))
	copy(merged, h.attrs)
	copy(merged[len(h.attrs):], attrs)
	return &SlogHandler{logger: h.logger, attrs: merged, group: h.group}
}

func (h *SlogHandler) WithGroup(name string) slog.Handler {
	prefix := name
	if h.group != "" {
		prefix = h.group + "." + name
	}
	return &SlogHandler{logger: h.logger, attrs: h.attrs, group: prefix}
}

func (h *SlogHandler) prefixKey(key string) string {
	if h.group == "" {
		return key
	}
	return h.group + "." + key
}

func SetAsDefault(l Logger) {
	slog.SetDefault(slog.New(NewSlogHandler(l)))
	log.SetOutput(&stdBridgeWriter{logger: l})
	log.SetFlags(0)
}

type stdBridgeWriter struct {
	logger Logger
}

func (w *stdBridgeWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(bytes.TrimSpace(p)), "\n")
	if msg != "" {
		w.logger.Info(msg, "source", "stdlib/log")
	}
	return len(p), nil
}

type slogToKim struct {
	sl *slog.Logger
}

func FromSlog(sl *slog.Logger) Logger {
	return &slogToKim{sl: sl}
}

func (s *slogToKim) Debug(msg string, args ...any) { s.sl.Debug(msg, args...) }
func (s *slogToKim) Info(msg string, args ...any)  { s.sl.Info(msg, args...) }
func (s *slogToKim) Warn(msg string, args ...any)  { s.sl.Warn(msg, args...) }
func (s *slogToKim) Error(msg string, args ...any) { s.sl.Error(msg, args...) }
func (s *slogToKim) Fatal(msg string, args ...any) {
	s.sl.Error("[FATAL] "+msg, args...)
	panic(msg)
}
func (s *slogToKim) With(args ...any) Logger {
	return &slogToKim{sl: s.sl.With(args...)}
}
func (s *slogToKim) WithContext(ctx context.Context) Logger {
	return &slogToKim{sl: s.sl.With("ctx", ctx)}
}
func (s *slogToKim) SetLevel(_ Level)   {}
func (s *slogToKim) GetLevel() Level    { return LevelDebug }
func (s *slogToKim) Close() error       { return nil }

var _ Logger = (*slogToKim)(nil)
var _ slog.Handler = (*SlogHandler)(nil)

func NewSlogLogger(l Logger) *slog.Logger {
	return slog.New(NewSlogHandler(l))
}

func TimeFromRecord(r slog.Record) time.Time {
	if !r.Time.IsZero() {
		return r.Time
	}
	return time.Now()
}
