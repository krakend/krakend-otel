// Package logger provides a Lura logging.Logger implementation that emits
// the log lines as OpenTelemetry log records.
package logger

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"

	"github.com/luraproject/lura/v3/logging"
)

// DefaultName is the instrumentation scope name used by NewGlobal
// when no name is provided.
const DefaultName = "krakend"

var _ logging.Logger = (*Logger)(nil)

// exit is a package var so tests can intercept the os.Exit call
// performed by Fatal.
var exit = os.Exit

// Logger is a Lura logging.Logger that emits every log line as an
// OpenTelemetry log record. Lines below the configured level are
// discarded before being formatted.
type Logger struct {
	logger log.Logger
	level  int
	next   logging.Logger
}

// Option configures a Logger.
type Option func(*Logger)

// WithNext makes the Logger forward every call to the given logger too
// (i.e. to keep writing to stdout while also emitting OTEL records).
// The next logger applies its own level filtering. Note that Fatal is
// forwarded as Critical, so the process exit is handled by this Logger
// after the OTEL record has been emitted.
func WithNext(next logging.Logger) Option {
	return func(l *Logger) {
		l.next = next
	}
}

// New wraps the given OTEL logger. The level must be one of the Lura
// log levels (DEBUG, INFO, WARNING, ERROR, CRITICAL). An invalid level
// returns a logger set at CRITICAL level along with
// logging.ErrInvalidLogLevel, mimicking logging.NewLogger.
func New(l log.Logger, level string, opts ...Option) (*Logger, error) {
	lvl, err := parseLevel(level)
	res := &Logger{
		logger: l,
		level:  lvl,
	}
	for _, opt := range opts {
		opt(res)
	}
	return res, err
}

// NewGlobal creates a Logger using the global OTEL LoggerProvider. The
// global provider delegates lazily, so the returned logger starts emitting
// records once a provider is set with global.SetLoggerProvider, even if it
// happens after this call.
func NewGlobal(name, level string, opts ...Option) (*Logger, error) {
	if name == "" {
		name = DefaultName
	}
	return New(global.Logger(name), level, opts...)
}

// Debug logs a message using DEBUG as log level.
func (l *Logger) Debug(v ...interface{}) {
	if l.next != nil {
		l.next.Debug(v...)
	}
	if l.level > logging.LEVEL_DEBUG {
		return
	}
	l.emit(log.SeverityDebug, "DEBUG", v)
}

// Info logs a message using INFO as log level.
func (l *Logger) Info(v ...interface{}) {
	if l.next != nil {
		l.next.Info(v...)
	}
	if l.level > logging.LEVEL_INFO {
		return
	}
	l.emit(log.SeverityInfo, "INFO", v)
}

// Warning logs a message using WARNING as log level.
func (l *Logger) Warning(v ...interface{}) {
	if l.next != nil {
		l.next.Warning(v...)
	}
	if l.level > logging.LEVEL_WARNING {
		return
	}
	l.emit(log.SeverityWarn, "WARNING", v)
}

// Error logs a message using ERROR as log level.
func (l *Logger) Error(v ...interface{}) {
	if l.next != nil {
		l.next.Error(v...)
	}
	if l.level > logging.LEVEL_ERROR {
		return
	}
	l.emit(log.SeverityError, "ERROR", v)
}

// Critical logs a message using CRITICAL as log level. As in the Lura
// BasicLogger, critical messages are always emitted.
func (l *Logger) Critical(v ...interface{}) {
	if l.next != nil {
		l.next.Critical(v...)
	}
	l.emit(log.SeverityError4, "CRITICAL", v)
}

// Fatal emits the message using FATAL as log level, and then calls
// os.Exit(1). Since the process exits right away, records buffered by a
// batching processor may be lost unless the LoggerProvider is flushed.
func (l *Logger) Fatal(v ...interface{}) {
	if l.next != nil {
		l.next.Critical(v...)
	}
	l.emit(log.SeverityFatal, "FATAL", v)
	exit(1)
}

func (l *Logger) emit(severity log.Severity, severityText string, v []interface{}) {
	ctx := context.Background()
	if !l.logger.Enabled(ctx, log.EnabledParameters{Severity: severity}) {
		return
	}

	var r log.Record
	r.SetTimestamp(time.Now())
	r.SetSeverity(severity)
	r.SetSeverityText(severityText)
	r.SetBody(attribute.StringValue(format(v)))
	l.logger.Emit(ctx, r)
}

// format follows the Lura BasicLogger formatting (fmt.Println semantics)
// without the trailing new line.
func format(v []interface{}) string {
	return strings.TrimSuffix(fmt.Sprintln(v...), "\n")
}

func parseLevel(level string) (int, error) {
	switch strings.ToUpper(level) {
	case "DEBUG":
		return logging.LEVEL_DEBUG, nil
	case "INFO":
		return logging.LEVEL_INFO, nil
	case "WARNING":
		return logging.LEVEL_WARNING, nil
	case "ERROR":
		return logging.LEVEL_ERROR, nil
	case "CRITICAL":
		return logging.LEVEL_CRITICAL, nil
	}
	return logging.LEVEL_CRITICAL, logging.ErrInvalidLogLevel
}
