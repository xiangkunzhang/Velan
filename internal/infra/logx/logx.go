// Package logx configures application logging to stderr and the platform log directory
// with automatic size-based file rotation.
package logx

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const (
	// DefaultMaxBytes is the default per-file size limit (10 MiB) before rotating.
	DefaultMaxBytes int64 = 10 << 20
	// DefaultMaxBackups is the default number of rotated backup files to keep.
	DefaultMaxBackups = 5
)

// Logger writes timestamped lines to stderr and an optional rotating log file.
type Logger struct {
	mu         sync.Mutex
	file       *os.File
	log        *log.Logger
	path       string
	size       int64
	maxBytes   int64
	maxBackups int
}

// Open creates or appends to the log file at path with default rotation (10 MiB, 5 backups).
func Open(path string) *Logger {
	return OpenWithRotation(path, DefaultMaxBytes, DefaultMaxBackups)
}

// OpenWithRotation creates or appends to the log file at path, rotating when size reaches maxBytes.
func OpenWithRotation(path string, maxBytes int64, maxBackups int) *Logger {
	if maxBackups < 1 {
		maxBackups = DefaultMaxBackups
	}
	l := &Logger{
		path:       path,
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
	}
	l.openFileLocked()
	return l
}

func (l *Logger) openFileLocked() {
	writers := []io.Writer{os.Stderr}
	if l.path != "" && l.path != "-" {
		if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err == nil {
			if info, statErr := os.Stat(l.path); statErr == nil && l.maxBytes > 0 && info.Size() >= l.maxBytes {
				rotateFiles(l.path, l.maxBackups)
			}
			if opened, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				l.file = opened
				if info, err := opened.Stat(); err == nil {
					l.size = info.Size()
				} else {
					l.size = 0
				}
				writers = append(writers, opened)
			}
		}
	}
	l.log = log.New(io.MultiWriter(writers...), "", log.LstdFlags|log.Lmicroseconds)
}

func rotateFiles(path string, maxBackups int) {
	oldest := fmt.Sprintf("%s.%d", path, maxBackups)
	_ = os.Remove(oldest)
	for i := maxBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", path, i)
		dst := fmt.Sprintf("%s.%d", path, i+1)
		_ = os.Rename(src, dst)
	}
	_ = os.Rename(path, path+".1")
}

// Printf formats and writes a log line, rotating the active file if it exceeds maxBytes.
func (l *Logger) Printf(format string, args ...any) {
	if l == nil {
		log.Printf(format, args...)
		return
	}
	msg := fmt.Sprintf(format, args...)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil && l.maxBytes > 0 && l.size >= l.maxBytes {
		_ = l.file.Close()
		l.file = nil
		rotateFiles(l.path, l.maxBackups)
		l.openFileLocked()
	}
	_ = l.log.Output(2, msg)
	if l.file != nil {
		// Approximate formatted prefix + message bytes; exact size is synced on next Stat/Open.
		l.size += int64(len(msg) + 32)
	}
}

// Path returns the active log file path, if any.
func (l *Logger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// LogFiles returns the active log file followed by any rotated backup files that exist on disk.
func (l *Logger) LogFiles() []string {
	if l == nil || l.path == "" || l.path == "-" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var files []string
	if _, err := os.Stat(l.path); err == nil {
		files = append(files, l.path)
	}
	for i := 1; i <= l.maxBackups; i++ {
		p := fmt.Sprintf("%s.%d", l.path, i)
		if _, err := os.Stat(p); err == nil {
			files = append(files, p)
		}
	}
	return files
}

// Close closes the underlying log file.
func (l *Logger) Close() {
	if l == nil || l.file == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.file.Close()
	l.file = nil
}
