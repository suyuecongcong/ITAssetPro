package logger

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
)

var (
	defaultLogger *slog.Logger
	once          sync.Once
)

func init() {
	once.Do(func() {
		defaultLogger = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		}))
	})
}

// Config 日志配置
type Config struct {
	Level  string // debug, info, warn, error
	Format string // json, text
}

// Init 使用配置初始化日志
func Init(cfg Config) {
	level := parseLevel(cfg.Level)
	handlerOpts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if cfg.Format == "json" {
		handler = slog.NewJSONHandler(os.Stdout, handlerOpts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, handlerOpts)
	}

	defaultLogger = slog.New(handler)
	slog.SetDefault(defaultLogger)
}

func parseLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// L 返回默认 logger
func L() *slog.Logger {
	return defaultLogger
}

// With 返回带有预设字段的 logger
func With(args ...any) *slog.Logger {
	return defaultLogger.With(args...)
}

func prepareLog(msg string, args []any) (string, []any) {
	verbCount := formatVerbCount(msg)
	if verbCount == 0 && structuredLogArgs(args) {
		return msg, args
	}

	data, attrs, ok := legacyDataArgs(args)
	if !ok || verbCount > len(data) {
		return msg, args
	}

	if verbCount > 0 {
		msg = fmt.Sprintf(msg, data[:verbCount]...)
		data = data[verbCount:]
	}
	if len(data) > 0 {
		attrs = append([]any{"data", data}, attrs...)
	}
	return msg, attrs
}

func structuredLogArgs(args []any) bool {
	for len(args) > 0 {
		if _, ok := args[0].(slog.Attr); ok {
			args = args[1:]
			continue
		}
		if _, ok := args[0].(string); !ok || len(args) < 2 {
			return false
		}
		args = args[2:]
	}
	return true
}

func formatVerbCount(msg string) int {
	count := 0
	for i := 0; i+1 < len(msg); i++ {
		if msg[i] != '%' {
			continue
		}
		i++
		if msg[i] != '%' {
			count++
		}
	}
	return count
}

func legacyDataArgs(args []any) ([]any, []any, bool) {
	if len(args) == 0 {
		return nil, nil, false
	}
	key, ok := args[0].(string)
	if !ok || key != "data" {
		return nil, nil, false
	}

	data := args[1:]
	var attrs []any
	if len(data) >= 2 {
		if key, ok := data[len(data)-2].(string); ok && key == "error" {
			attrs = data[len(data)-2:]
			data = data[:len(data)-2]
		}
	}
	return data, attrs, true
}

// Info 记录 info 级别日志
func Info(msg string, args ...any) {
	msg, args = prepareLog(msg, args)
	defaultLogger.Info(msg, args...)
}

// Warn 记录 warn 级别日志
func Warn(msg string, args ...any) {
	msg, args = prepareLog(msg, args)
	defaultLogger.Warn(msg, args...)
}

// Error 记录 error 级别日志
func Error(msg string, args ...any) {
	msg, args = prepareLog(msg, args)
	defaultLogger.Error(msg, args...)
}

// Debug 记录 debug 级别日志
func Debug(msg string, args ...any) {
	msg, args = prepareLog(msg, args)
	defaultLogger.Debug(msg, args...)
}

// Ctx 从上下文中提取 logger（带 request_id 等信息）
func Ctx(ctx context.Context) *slog.Logger {
	if ctx == nil {
		return defaultLogger
	}
	if l, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok {
		return l
	}
	return defaultLogger
}

type loggerKey struct{}

// WithContext 将 logger 注入到 context 中
func WithContext(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, l)
}
