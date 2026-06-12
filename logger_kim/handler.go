package logger_kim

import "context"

type Handler interface {
	Handle(ctx context.Context, entry Entry) error
	Close() error
	Enabled(level Level) bool
	SetLevel(level Level)
}

type BaseHandler struct {
	minLevel Level
	format   Format
}

func NewBaseHandler(level Level, format Format) BaseHandler {
	return BaseHandler{minLevel: level, format: format}
}

func (h *BaseHandler) Enabled(level Level) bool {
	return level >= h.minLevel
}

func (h *BaseHandler) SetLevel(level Level) {
	h.minLevel = level
}

func (h *BaseHandler) GetFormat() Format {
	return h.format
}
