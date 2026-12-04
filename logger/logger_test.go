package logger

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/embedded"

	"github.com/luraproject/lura/v3/logging"
)

type recorder struct {
	embedded.Logger
	mu       sync.Mutex
	records  []log.Record
	disabled bool
}

func (r *recorder) Emit(_ context.Context, rec log.Record) {
	r.mu.Lock()
	r.records = append(r.records, rec)
	r.mu.Unlock()
}

func (r *recorder) Enabled(_ context.Context, _ log.EnabledParameters) bool {
	return !r.disabled
}

func TestLogger_levels(t *testing.T) {
	for _, tc := range []struct {
		level    string
		expected []string
	}{
		{"DEBUG", []string{"DEBUG", "INFO", "WARNING", "ERROR", "CRITICAL"}},
		{"info", []string{"INFO", "WARNING", "ERROR", "CRITICAL"}},
		{"WARNING", []string{"WARNING", "ERROR", "CRITICAL"}},
		{"ERROR", []string{"ERROR", "CRITICAL"}},
		{"CRITICAL", []string{"CRITICAL"}},
	} {
		t.Run(tc.level, func(t *testing.T) {
			rec := &recorder{}
			l, err := New(rec, tc.level)
			if err != nil {
				t.Fatal(err)
			}
			logAll(l)

			if len(rec.records) != len(tc.expected) {
				t.Fatalf("unexpected number of records: %d, want %d", len(rec.records), len(tc.expected))
			}
			for i, r := range rec.records {
				if r.SeverityText() != tc.expected[i] {
					t.Errorf("record %d: unexpected severity text %q, want %q", i, r.SeverityText(), tc.expected[i])
				}
			}
		})
	}
}

func TestLogger_record(t *testing.T) {
	rec := &recorder{}
	l, _ := New(rec, "DEBUG")
	l.Error("[SERVICE: foo]", "something failed:", errors.New("boom"), 42)

	if len(rec.records) != 1 {
		t.Fatalf("unexpected number of records: %d", len(rec.records))
	}
	r := rec.records[0]
	if r.Severity() != log.SeverityError {
		t.Errorf("unexpected severity: %v", r.Severity())
	}
	if want := "[SERVICE: foo] something failed: boom 42"; r.Body().AsString() != want {
		t.Errorf("unexpected body: %q, want %q", r.Body().AsString(), want)
	}
	if r.Timestamp().IsZero() {
		t.Error("timestamp not set")
	}
}

func TestLogger_disabled(t *testing.T) {
	rec := &recorder{disabled: true}
	l, _ := New(rec, "DEBUG")
	logAll(l)
	if len(rec.records) != 0 {
		t.Errorf("unexpected records: %d", len(rec.records))
	}
}

func TestLogger_fatal(t *testing.T) {
	code := -1
	exit = func(c int) { code = c }
	defer func() { exit = defaultExit }()

	rec := &recorder{}
	buf := new(bytes.Buffer)
	next, _ := logging.NewLogger("ERROR", buf, "[NEXT]")
	l, _ := New(rec, "CRITICAL", WithNext(next))
	l.Fatal("bye")

	if code != 1 {
		t.Errorf("unexpected exit code: %d", code)
	}
	if len(rec.records) != 1 || rec.records[0].Severity() != log.SeverityFatal {
		t.Errorf("unexpected records: %+v", rec.records)
	}
	if !strings.Contains(buf.String(), "[NEXT] CRITICAL: bye") {
		t.Errorf("unexpected next logger output: %q", buf.String())
	}
}

func TestLogger_next(t *testing.T) {
	rec := &recorder{}
	buf := new(bytes.Buffer)
	next, _ := logging.NewLogger("DEBUG", buf, "[NEXT]")
	l, _ := New(rec, "ERROR", WithNext(next))
	logAll(l)

	if len(rec.records) != 2 {
		t.Errorf("unexpected number of records: %d", len(rec.records))
	}
	for _, lvl := range []string{"DEBUG", "INFO", "WARNING", "ERROR", "CRITICAL"} {
		if !strings.Contains(buf.String(), "[NEXT] "+lvl+": msg") {
			t.Errorf("next logger did not receive the %s message: %q", lvl, buf.String())
		}
	}
}

func TestNew_invalidLevel(t *testing.T) {
	rec := &recorder{}
	l, err := New(rec, "nope")
	if !errors.Is(err, logging.ErrInvalidLogLevel) {
		t.Errorf("unexpected error: %v", err)
	}
	logAll(l)
	if len(rec.records) != 1 || rec.records[0].SeverityText() != "CRITICAL" {
		t.Errorf("unexpected records: %+v", rec.records)
	}
}

func TestNewGlobal(t *testing.T) {
	l, err := NewGlobal("", "DEBUG")
	if err != nil {
		t.Fatal(err)
	}
	// the default global provider is a noop: it must not panic
	logAll(l)
}

var defaultExit = exit

func logAll(l logging.Logger) {
	l.Debug("msg")
	l.Info("msg")
	l.Warning("msg")
	l.Error("msg")
	l.Critical("msg")
}
