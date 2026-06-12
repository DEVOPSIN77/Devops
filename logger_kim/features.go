package logger_kim

import "time"

type Features struct {
	Async              bool
	AsyncOpts          AsyncOptions
	Sampling           bool
	SamplingOpts       SamplingConfig
	SlogBridge          bool
	PrettyColor        bool
	ColorScheme        ColorScheme
	StructuredFields   bool
	MultipleOutputs    bool
	FileOutput         bool
	OpenSearchOutput   bool
}

func DefaultFeatures() Features {
	return Features{
		PrettyColor:      true,
		StructuredFields: true,
		MultipleOutputs:  true,
		FileOutput:       true,
		OpenSearchOutput: true,
	}
}

func MinimalFeatures() Features {
	return Features{
		StructuredFields: true,
		MultipleOutputs:  false,
		FileOutput:       false,
		OpenSearchOutput: false,
	}
}

func ProductionFeatures() Features {
	return Features{
		Async: true,
		AsyncOpts: AsyncOptions{
			BufferSize:   4096,
			FlushTimeout: 10 * time.Second,
			DropOnFull:   true,
		},
		Sampling: true,
		SamplingOpts: SamplingConfig{
			Tick:       0,
			First:      10,
			Thereafter: 100,
		},
		SlogBridge:       true,
		PrettyColor:      false,
		StructuredFields: true,
		MultipleOutputs:  true,
		FileOutput:       true,
		OpenSearchOutput: true,
	}
}

func applyFeatures(handlers []Handler, f Features) []Handler {
	filtered := handlers
	if !f.FileOutput || !f.OpenSearchOutput {
		kept := make([]Handler, 0, len(handlers))
		for _, h := range handlers {
			switch h.(type) {
			case *FileHandler:
				if f.FileOutput {
					kept = append(kept, h)
				}
			case *OpenSearchHandler:
				if f.OpenSearchOutput {
					kept = append(kept, h)
				}
			default:
				kept = append(kept, h)
			}
		}
		filtered = kept
	}

	if !f.MultipleOutputs && len(filtered) > 1 {
		filtered = filtered[:1]
	}

	if f.PrettyColor {
		scheme := f.ColorScheme
		if scheme.LevelInfo == nil {
			scheme = DefaultColorScheme()
		}
		for _, h := range filtered {
			if sh, ok := h.(*StdoutHandler); ok && sh.GetFormat() == FormatPretty {
				sh.SetFormatter(NewPrettyFormatterWithScheme(scheme))
			}
		}
	}

	if !f.Async && !f.Sampling {
		return filtered
	}

	wrapped := make([]Handler, len(filtered))
	for i, h := range filtered {
		wh := h
		if f.Async {
			opts := f.AsyncOpts
			if opts.BufferSize <= 0 {
				opts.BufferSize = 1024
			}
			wh = NewAsyncHandler(wh, opts)
		}
		if f.Sampling {
			wh = NewSamplingHandler(wh, f.SamplingOpts)
		}
		wrapped[i] = wh
	}
	return wrapped
}
