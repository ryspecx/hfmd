// Package logger 提供同时输出到控制台与日志文件的线程安全日志记录器。
package logger

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Logger 是一个简单的线程安全日志记录器。
type Logger struct {
	mu   sync.Mutex
	file *os.File
}

// Init 创建或追加打开日志文件。
func Init(path string) (*Logger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &Logger{file: f}, nil
}

// output 将日志同时写入控制台和文件。
func (l *Logger) output(level, format string, args ...any) {
	line := fmt.Sprintf("%s [%s] %s", time.Now().Format("2006-01-02 15:04:05.000"), level, fmt.Sprintf(format, args...))
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Println(line)
	if l.file != nil {
		_, _ = l.file.WriteString(line + "\n")
	}
}

// Info 记录普通信息。
func (l *Logger) Info(format string, args ...any) { l.output("INFO", format, args...) }

// Warn 记录警告信息。
func (l *Logger) Warn(format string, args ...any) { l.output("WARN", format, args...) }

// Error 记录错误信息。
func (l *Logger) Error(format string, args ...any) { l.output("ERROR", format, args...) }

// Writer 返回同时写入控制台和日志文件的输出流，供标准 log 包使用。
func (l *Logger) Writer() io.Writer {
	return &writer{l: l}
}

// Close 关闭日志文件。
func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

// writer 将标准库日志桥接到 Logger。
type writer struct {
	l *Logger
}

func (w *writer) Write(p []byte) (int, error) {
	msg := string(p)
	if len(msg) > 0 && msg[len(msg)-1] == '\n' {
		msg = msg[:len(msg)-1]
	}
	w.l.Info("%s", msg)
	return len(p), nil
}
