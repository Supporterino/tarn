package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
)

// Upstream (winston) levels that slog does not have. The rest map to the slog levels.
const (
	// LevelVerbose sits between info and debug.
	LevelVerbose slog.Level = -2
	// LevelSilly is below debug.
	LevelSilly slog.Level = -8
)

// Format selects the record encoding.
type Format string

const (
	// FormatJSON writes one JSON object per line with winston's field names.
	FormatJSON Format = "json"
	// FormatText writes slog text lines with slog's default keys.
	FormatText Format = "text"
)

// ParseLevel maps an upstream level name to a slog level. Names are case-sensitive.
func ParseLevel(name string) (slog.Level, error) {
	switch name {
	case "error":
		return slog.LevelError, nil
	case "warn":
		return slog.LevelWarn, nil
	case "info":
		return slog.LevelInfo, nil
	case "verbose":
		return LevelVerbose, nil
	case "debug":
		return slog.LevelDebug, nil
	case "silly":
		return LevelSilly, nil
	}
	return 0, fmt.Errorf("unknown log level %q (want error, warn, info, verbose, debug, silly)", name)
}

// ParseFormat maps "json" or "text" to a Format. Names are case-sensitive.
func ParseFormat(name string) (Format, error) {
	switch Format(name) {
	case FormatJSON, FormatText:
		return Format(name), nil
	}
	return "", fmt.Errorf("unknown log format %q (want json, text)", name)
}

// levelName returns the upstream name of a slog level.
func levelName(l slog.Level) string {
	switch {
	case l >= slog.LevelError:
		return "error"
	case l >= slog.LevelWarn:
		return "warn"
	case l >= slog.LevelInfo:
		return "info"
	case l >= LevelVerbose:
		return "verbose"
	case l >= slog.LevelDebug:
		return "debug"
	}
	return "silly"
}

// New returns a logger that writes records at level or more severe to w. Any format other
// than [FormatText] is treated as [FormatJSON]. Every record carries the upstream metadata
// service=democratic-csi and host, plus product=tarn.
func New(level slog.Level, format Format, w io.Writer) *slog.Logger {
	asJSON := format != FormatText
	opts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) != 0 {
				return a
			}
			switch a.Key {
			case slog.LevelKey:
				if l, ok := a.Value.Any().(slog.Level); ok {
					return slog.String(slog.LevelKey, levelName(l))
				}
			case slog.MessageKey:
				if asJSON {
					a.Key = "message"
				}
			case slog.TimeKey:
				// ReplaceAttr also sees caller fields named "time"; Time() panics on non-time kinds.
				if asJSON && a.Value.Kind() == slog.KindTime {
					// Date.toISOString() form, as winston's timestamp().
					return slog.String("timestamp", a.Value.Time().UTC().Format("2006-01-02T15:04:05.000Z"))
				}
			}
			return a
		},
	}
	var h slog.Handler
	if asJSON {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	host, err := os.Hostname()
	if err != nil {
		host = ""
	}
	return slog.New(h).With("service", "democratic-csi", "host", host, "product", "tarn")
}
