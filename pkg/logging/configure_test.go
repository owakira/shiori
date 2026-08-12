package logging_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/owakira/shiori/pkg/logging"
)

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe: %v", err)
	}

	orig := os.Stderr
	os.Stderr = w

	done := make(chan string, 1)
	go func() {
		var sb strings.Builder
		_, _ = io.Copy(&sb, r)
		done <- sb.String()
	}()

	func() {
		defer func() {
			os.Stderr = orig
			_ = w.Close()
		}()

		fn()
	}()

	out := <-done
	_ = r.Close()

	return out
}

func TestConfigureReturnsLogger(t *testing.T) {
	for _, debug := range []bool{true, false} {
		if got := logging.Configure(debug); got == nil {
			t.Errorf("Configure(%t) = nil, want a logger", debug)
		}
	}
}

func TestConfigureLevels(t *testing.T) {
	tests := []struct {
		name    string
		debug   bool
		level   slog.Level
		enabled bool
	}{
		{name: "debug mode logs debug", debug: true, level: slog.LevelDebug, enabled: true},
		{name: "debug mode logs info", debug: true, level: slog.LevelInfo, enabled: true},
		{name: "debug mode logs error", debug: true, level: slog.LevelError, enabled: true},
		{name: "production mode drops debug", debug: false, level: slog.LevelDebug, enabled: false},
		{name: "production mode logs info", debug: false, level: slog.LevelInfo, enabled: true},
		{name: "production mode logs warn", debug: false, level: slog.LevelWarn, enabled: true},
		{name: "production mode logs error", debug: false, level: slog.LevelError, enabled: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := logging.Configure(tt.debug)

			if got := logger.Enabled(context.Background(), tt.level); got != tt.enabled {
				t.Errorf("Enabled(%s) = %t, want %t", tt.level, got, tt.enabled)
			}
		})
	}
}

func TestConfigureDebugWritesText(t *testing.T) {
	out := captureStderr(t, func() {
		logging.Configure(true).Debug("hello", "key", "value")
	})

	if json.Valid([]byte(strings.TrimSpace(out))) {
		t.Errorf("debug mode wrote JSON, want text format: %q", out)
	}

	for _, want := range []string{"level=DEBUG", "msg=hello", "key=value"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q missing %q", out, want)
		}
	}
}

func TestConfigureProductionWritesJSON(t *testing.T) {
	out := captureStderr(t, func() {
		logging.Configure(false).Info("hello", "key", "value")
	})

	var record map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &record); err != nil {
		t.Fatalf("unmarshal %q: %v", out, err)
	}

	want := map[string]any{
		slog.LevelKey:   "INFO",
		slog.MessageKey: "hello",
		"key":           "value",
	}

	for k, v := range want {
		if got := record[k]; got != v {
			t.Errorf("record[%q] = %v, want %v", k, got, v)
		}
	}

	if _, ok := record[slog.TimeKey]; !ok {
		t.Errorf("record %v missing %q", record, slog.TimeKey)
	}
}

func TestConfigureProductionDropsDebugOutput(t *testing.T) {
	out := captureStderr(t, func() {
		logging.Configure(false).Debug("should not appear")
	})

	if out != "" {
		t.Errorf("Configure(false) wrote debug output: %q", out)
	}
}

func TestConfigureWritesToStderrNotStdout(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create pipe: %v", err)
	}
	defer func() { _ = r.Close() }()

	origStdout := os.Stdout
	os.Stdout = w

	stderr := captureStderr(t, func() {
		logging.Configure(false).Info("hello")
	})

	os.Stdout = origStdout
	_ = w.Close()

	stdout, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}

	if len(stdout) != 0 {
		t.Errorf("wrote %q to stdout, want stderr only", stdout)
	}

	if stderr == "" {
		t.Error("wrote nothing to stderr")
	}
}
