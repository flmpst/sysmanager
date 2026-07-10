package log

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type Level int

const (
	LevelError Level = iota
	LevelWarn
	LevelInfo
	LevelDebug
	LevelTrace
)

var levelNames = map[Level]string{
	LevelError: "ERROR",
	LevelWarn:  "WARN",
	LevelInfo:  "INFO",
	LevelDebug: "DEBUG",
	LevelTrace: "TRACE",
}

func LevelFromName(name string) Level {
	switch strings.ToUpper(name) {
	case "ERROR":
		return LevelError
	case "WARN":
		return LevelWarn
	case "INFO":
		return LevelInfo
	case "DEBUG":
		return LevelDebug
	case "TRACE":
		return LevelTrace
	default:
		return LevelInfo
	}
}

type Logger struct {
	mu     sync.Mutex
	out    io.Writer
	level  Level
	prefix string
}

var defaultLogger = &Logger{out: os.Stderr, level: LevelInfo}

func Init(level Level) {
	defaultLogger.mu.Lock()
	defer defaultLogger.mu.Unlock()
	defaultLogger.level = level
}

func SetOutput(w io.Writer) {
	defaultLogger.mu.Lock()
	defer defaultLogger.mu.Unlock()
	defaultLogger.out = w
}

func (l *Logger) log(level Level, msg string, kv ...any) {
	if level > l.level {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	fmt.Fprintf(l.out, "%s %s %s", time.Now().Format(time.RFC3339), levelNames[level], msg)
	for i := 0; i < len(kv); i += 2 {
		k, ok := kv[i].(string)
		if !ok {
			continue
		}
		var v string
		if i+1 < len(kv) {
			v = fmt.Sprint(kv[i+1])
		}
		fmt.Fprintf(l.out, " %s=%s", k, v)
	}
	fmt.Fprintln(l.out)
}

func Error(msg string, kv ...any)  { defaultLogger.log(LevelError, msg, kv...) }
func Warn(msg string, kv ...any)   { defaultLogger.log(LevelWarn, msg, kv...) }
func Info(msg string, kv ...any)   { defaultLogger.log(LevelInfo, msg, kv...) }
func Debug(msg string, kv ...any)  { defaultLogger.log(LevelDebug, msg, kv...) }
func Trace(msg string, kv ...any)  { defaultLogger.log(LevelTrace, msg, kv...) }
