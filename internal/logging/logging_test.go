package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"testing"
)

var allLevels = []struct {
	name  string
	level slog.Level
}{
	{"error", slog.LevelError},
	{"warn", slog.LevelWarn},
	{"info", slog.LevelInfo},
	{"verbose", LevelVerbose},
	{"debug", slog.LevelDebug},
	{"silly", LevelSilly},
}

func TestParseLevel(t *testing.T) {
	want := map[string]slog.Level{"error": 8, "warn": 4, "info": 0, "verbose": -2, "debug": -4, "silly": -8}
	for name, w := range want {
		t.Run("Parse every name "+name, func(t *testing.T) {
			got, err := ParseLevel(name)
			if err != nil || got != w {
				t.Errorf("ParseLevel(%q) = %v, %v, want %v, nil", name, got, err, w)
			}
		})
	}
	t.Run("Unknown name", func(t *testing.T) {
		_, err := ParseLevel("trace")
		if err == nil || !strings.Contains(err.Error(), "trace") {
			t.Errorf("ParseLevel(%q) error = %v, want error naming input", "trace", err)
		}
	})
}

func TestParseFormat(t *testing.T) {
	for _, name := range []string{"json", "text"} {
		got, err := ParseFormat(name)
		if err != nil || string(got) != name {
			t.Errorf("ParseFormat(%q) = %q, %v, want %q, nil", name, got, err, name)
		}
	}
	t.Run("Invalid format", func(t *testing.T) {
		_, err := ParseFormat("xml")
		if err == nil || !strings.Contains(err.Error(), "xml") {
			t.Errorf("ParseFormat(%q) error = %v, want error naming input", "xml", err)
		}
	})
}

// logAll writes one record at each of the six levels.
func logAll(l *slog.Logger) {
	ctx := context.Background()
	for _, lv := range allLevels {
		l.Log(ctx, lv.level, "m")
	}
}

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line %q is not JSON: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestLevelNamesInJSONOutput(t *testing.T) {
	var buf bytes.Buffer
	logAll(New(LevelSilly, FormatJSON, &buf))
	recs := decodeLines(t, &buf)
	if len(recs) != len(allLevels) {
		t.Fatalf("got %d records, want %d", len(recs), len(allLevels))
	}
	for i, lv := range allLevels {
		if recs[i]["level"] != lv.name {
			t.Errorf("record %d level = %v, want %q", i, recs[i]["level"], lv.name)
		}
	}
}

func TestLevelNamesInTextOutput(t *testing.T) {
	var buf bytes.Buffer
	logAll(New(LevelSilly, FormatText, &buf))
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != len(allLevels) {
		t.Fatalf("got %d lines, want %d", len(lines), len(allLevels))
	}
	for i, lv := range allLevels {
		if !strings.Contains(lines[i], "level="+lv.name+" ") {
			t.Errorf("line %d = %q, want level=%s", i, lines[i], lv.name)
		}
	}
}

func TestLevelFiltering(t *testing.T) {
	tests := []struct {
		name  string
		level slog.Level
		want  []string
	}{
		{"Info filters verbose and below", slog.LevelInfo, []string{"error", "warn", "info"}},
		{"Verbose sits between info and debug", LevelVerbose, []string{"error", "warn", "info", "verbose"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logAll(New(tc.level, FormatJSON, &buf))
			var got []string
			for _, r := range decodeLines(t, &buf) {
				got = append(got, r["level"].(string))
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("levels written at %v = %v, want %v", tc.level, got, tc.want)
			}
		})
	}
}

func TestJSONRecord(t *testing.T) {
	var buf bytes.Buffer
	New(slog.LevelInfo, FormatJSON, &buf).Info("hello", "k", "v")
	if n := strings.Count(strings.TrimSuffix(buf.String(), "\n"), "\n"); n != 0 {
		t.Fatalf("output has %d extra newlines, want one line: %q", n, buf.String())
	}
	recs := decodeLines(t, &buf)
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1", len(recs))
	}
	r := recs[0]
	if r["message"] != "hello" || r["level"] != "info" || r["k"] != "v" {
		t.Errorf("record = %v, want message=hello level=info k=v", r)
	}
}

func TestTextRecord(t *testing.T) {
	var buf bytes.Buffer
	New(slog.LevelInfo, FormatText, &buf).Info("hello")
	line := buf.String()
	if !strings.Contains(line, "level=info") || !strings.Contains(line, "msg=hello") || strings.HasPrefix(line, "{") {
		t.Errorf("text line = %q, want level=info msg=hello and not JSON", line)
	}
}

func TestWinstonFieldNames(t *testing.T) {
	var buf bytes.Buffer
	New(slog.LevelInfo, FormatJSON, &buf).Info("hello", "k", "v")
	r := decodeLines(t, &buf)[0]
	if r["message"] != "hello" || r["level"] != "info" || r["k"] != "v" {
		t.Errorf("record = %v, want message=hello level=info k=v", r)
	}
	ts, _ := r["timestamp"].(string)
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$`).MatchString(ts) {
		t.Errorf("timestamp = %q, want ISO 8601 UTC with milliseconds", ts)
	}
	for _, k := range []string{"msg", "time"} {
		if _, ok := r[k]; ok {
			t.Errorf("record has key %q, want none", k)
		}
	}
}

func TestStringValuedTimeField(t *testing.T) {
	for _, f := range []Format{FormatJSON, FormatText} {
		t.Run(string(f), func(t *testing.T) {
			var buf bytes.Buffer
			New(slog.LevelInfo, f, &buf).Info("x", "time", "5s")
			if !strings.Contains(buf.String(), "5s") {
				t.Errorf("Info(%q, time=5s) output = %q, want it to contain the field value", "x", buf.String())
			}
		})
	}
	t.Run("JSON keeps field and timestamp", func(t *testing.T) {
		var buf bytes.Buffer
		New(slog.LevelInfo, FormatJSON, &buf).Info("x", "time", "5s")
		r := decodeLines(t, &buf)[0]
		if r["time"] != "5s" {
			t.Errorf("record = %v, want time=5s", r)
		}
		if _, ok := r["timestamp"]; !ok {
			t.Errorf("record = %v, want a timestamp key", r)
		}
	})
}

func TestMetadataAndProduct(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Skipf("no hostname: %v", err)
	}
	t.Run("Metadata in JSON", func(t *testing.T) {
		var buf bytes.Buffer
		New(slog.LevelInfo, FormatJSON, &buf).Info("hello")
		r := decodeLines(t, &buf)[0]
		if r["service"] != "democratic-csi" || r["host"] != host {
			t.Errorf("record = %v, want service=democratic-csi host=%s", r, host)
		}
	})
	t.Run("Metadata in text", func(t *testing.T) {
		var buf bytes.Buffer
		New(slog.LevelInfo, FormatText, &buf).Info("hello")
		if l := buf.String(); !strings.Contains(l, "service=democratic-csi") || !strings.Contains(l, "host=") {
			t.Errorf("text line = %q, want service and host", l)
		}
	})
	t.Run("Product in JSON", func(t *testing.T) {
		var buf bytes.Buffer
		New(slog.LevelInfo, FormatJSON, &buf).Info("hello")
		if r := decodeLines(t, &buf)[0]; r["product"] != "tarn" {
			t.Errorf("record = %v, want product=tarn", r)
		}
	})
	t.Run("Product in text", func(t *testing.T) {
		var buf bytes.Buffer
		New(slog.LevelInfo, FormatText, &buf).Info("hello")
		if l := buf.String(); !strings.Contains(l, "product=tarn") {
			t.Errorf("text line = %q, want product=tarn", l)
		}
	})
}
