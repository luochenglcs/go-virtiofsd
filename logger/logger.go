// Package logger provides a leveled logging system for go-virtiofsd.
package logger

import (
	"fmt"
	"log"
	"os"
	"strings"
	"sync/atomic"
)

// Level represents the logging level.
type Level int32

const (
	// LevelError logs only errors.
	LevelError Level = iota
	// LevelWarn logs errors and warnings.
	LevelWarn
	// LevelInfo logs informational messages (default).
	LevelInfo
	// LevelDebug logs detailed debug information.
	LevelDebug
	// LevelTrace logs very detailed trace information.
	LevelTrace
)

var levelNames = map[Level]string{
	LevelError: "ERROR",
	LevelWarn:  "WARN",
	LevelInfo:  "INFO",
	LevelDebug: "DEBUG",
	LevelTrace: "TRACE",
}

// String returns the string representation of the log level.
func (l Level) String() string {
	if name, ok := levelNames[l]; ok {
		return name
	}
	return fmt.Sprintf("LEVEL(%d)", l)
}

// ParseLevel parses a string into a Level.
func ParseLevel(s string) (Level, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "ERROR":
		return LevelError, nil
	case "WARN", "WARNING":
		return LevelWarn, nil
	case "INFO":
		return LevelInfo, nil
	case "DEBUG":
		return LevelDebug, nil
	case "TRACE":
		return LevelTrace, nil
	default:
		return LevelInfo, fmt.Errorf("unknown log level: %q", s)
	}
}

// Logger is a leveled logger.
type Logger struct {
	level  atomic.Int32
	prefix string
	logger *log.Logger
}

// global default logger
var defaultLogger = &Logger{
	prefix: "",
	logger: log.New(os.Stderr, "", log.LstdFlags),
}

func init() {
	defaultLogger.level.Store(int32(LevelInfo))
	
	// Check environment variable for default log level
	if envLevel := os.Getenv("VIRTIOFSD_LOG_LEVEL"); envLevel != "" {
		if level, err := ParseLevel(envLevel); err == nil {
			defaultLogger.level.Store(int32(level))
		}
	}
}

// Default returns the default logger.
func Default() *Logger {
	return defaultLogger
}

// New creates a new logger with the given prefix.
func New(prefix string) *Logger {
	l := &Logger{
		prefix: prefix,
		logger: log.New(os.Stderr, "", log.LstdFlags),
	}
	l.level.Store(int32(LevelInfo))
	return l
}

// SetLevel sets the logging level.
func (l *Logger) SetLevel(level Level) {
	l.level.Store(int32(level))
}

// GetLevel returns the current logging level.
func (l *Logger) GetLevel() Level {
	return Level(l.level.Load())
}

// SetOutput sets the output destination for the logger.
func (l *Logger) SetOutput(w *os.File) {
	l.logger = log.New(w, "", log.LstdFlags)
}

func (l *Logger) logf(level Level, format string, args ...interface{}) {
	if Level(l.level.Load()) >= level {
		prefix := ""
		if l.prefix != "" {
			prefix = l.prefix + ": "
		}
		l.logger.Printf("[%s] %s"+format, append([]interface{}{level.String(), prefix}, args...)...)
	}
}

func (l *Logger) log(level Level, args ...interface{}) {
	if Level(l.level.Load()) >= level {
		prefix := ""
		if l.prefix != "" {
			prefix = l.prefix + ": "
		}
		l.logger.Print(append([]interface{}{fmt.Sprintf("[%s] %s", level.String(), prefix)}, args...)...)
	}
}

// Error logs an error message.
func (l *Logger) Error(args ...interface{}) { l.log(LevelError, args...) }

// Errorf logs a formatted error message.
func (l *Logger) Errorf(format string, args ...interface{}) { l.logf(LevelError, format, args...) }

// Warn logs a warning message.
func (l *Logger) Warn(args ...interface{}) { l.log(LevelWarn, args...) }

// Warnf logs a formatted warning message.
func (l *Logger) Warnf(format string, args ...interface{}) { l.logf(LevelWarn, format, args...) }

// Info logs an informational message.
func (l *Logger) Info(args ...interface{}) { l.log(LevelInfo, args...) }

// Infof logs a formatted informational message.
func (l *Logger) Infof(format string, args ...interface{}) { l.logf(LevelInfo, format, args...) }

// Debug logs a debug message.
func (l *Logger) Debug(args ...interface{}) { l.log(LevelDebug, args...) }

// Debugf logs a formatted debug message.
func (l *Logger) Debugf(format string, args ...interface{}) { l.logf(LevelDebug, format, args...) }

// Trace logs a trace message.
func (l *Logger) Trace(args ...interface{}) { l.log(LevelTrace, args...) }

// Tracef logs a formatted trace message.
func (l *Logger) Tracef(format string, args ...interface{}) { l.logf(LevelTrace, format, args...) }

// IsDebugEnabled returns true if the debug level is enabled.
// Use this to guard expensive argument evaluation in hot paths.
func (l *Logger) IsDebugEnabled() bool { return Level(l.level.Load()) >= LevelDebug }

// IsTraceEnabled returns true if the trace level is enabled.
// Use this to guard expensive argument evaluation in hot paths.
func (l *Logger) IsTraceEnabled() bool { return Level(l.level.Load()) >= LevelTrace }

// Package-level functions using the default logger

// SetLevel sets the default logger's level.
func SetLevel(level Level) { defaultLogger.SetLevel(level) }

// GetLevel returns the default logger's level.
func GetLevel() Level { return defaultLogger.GetLevel() }

// Error logs an error message.
func Error(args ...interface{}) { defaultLogger.Error(args...) }

// Errorf logs a formatted error message.
func Errorf(format string, args ...interface{}) { defaultLogger.Errorf(format, args...) }

// Warn logs a warning message.
func Warn(args ...interface{}) { defaultLogger.Warn(args...) }

// Warnf logs a formatted warning message.
func Warnf(format string, args ...interface{}) { defaultLogger.Warnf(format, args...) }

// Info logs an informational message.
func Info(args ...interface{}) { defaultLogger.Info(args...) }

// Infof logs a formatted informational message.
func Infof(format string, args ...interface{}) { defaultLogger.Infof(format, args...) }

// Debug logs a debug message.
func Debug(args ...interface{}) { defaultLogger.Debug(args...) }

// Debugf logs a formatted debug message.
func Debugf(format string, args ...interface{}) { defaultLogger.Debugf(format, args...) }

// Trace logs a trace message.
func Trace(args ...interface{}) { defaultLogger.Trace(args...) }

// Tracef logs a formatted trace message.
func Tracef(format string, args ...interface{}) { defaultLogger.Tracef(format, args...) }

// IsDebugEnabled returns true if the debug level is enabled on the default logger.
func IsDebugEnabled() bool { return defaultLogger.IsDebugEnabled() }

// IsTraceEnabled returns true if the trace level is enabled on the default logger.
func IsTraceEnabled() bool { return defaultLogger.IsTraceEnabled() }
