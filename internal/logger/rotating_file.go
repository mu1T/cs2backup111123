package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	DefaultMaxLogFileBytes = 2 * 1024 * 1024 // 2 MiB per file
	DefaultMaxLogBackups   = 3
)

// RotatingFileSink persists formatted log lines to a size-bounded rotating log file on disk.
// Disk errors are swallowed rather than crashing callers, so logging remains non-fatal.
type RotatingFileSink struct {
	mu         sync.Mutex
	filePath   string
	maxBytes   int64
	maxBackups int
}

// NewRotatingFileSink creates a rotating log sink at filePath (e.g., <configDir>/logs/app.log).
func NewRotatingFileSink(filePath string, maxBytes int64, maxBackups int) *RotatingFileSink {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxLogFileBytes
	}
	if maxBackups <= 0 {
		maxBackups = DefaultMaxLogBackups
	}
	return &RotatingFileSink{
		filePath:   filepath.Clean(filePath),
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
	}
}

// FormatEntryLine renders a LogEntry as a readable single/multi-line plain text record with full timestamp.
func FormatEntryLine(entry LogEntry) string {
	var sb strings.Builder
	datePrefix := time.Now().Format("2006-01-02")
	sb.WriteString(fmt.Sprintf("[%s %s] [%s]", datePrefix, entry.Timestamp, strings.ToUpper(entry.Level)))
	if entry.Category != "" {
		sb.WriteString(fmt.Sprintf(" [%s]", entry.Category))
	}
	if entry.Target != "" {
		sb.WriteString(fmt.Sprintf(" (%s)", entry.Target))
	}
	sb.WriteByte(' ')
	sb.WriteString(strings.ReplaceAll(entry.Message, "\n", " "))
	sb.WriteByte('\n')

	for _, c := range entry.Changes {
		sb.WriteString(fmt.Sprintf("    - [%s] %s", c.Action, c.Key))
		if c.OldValue != "" && c.NewValue != "" {
			sb.WriteString(fmt.Sprintf(": %s -> %s", c.OldValue, c.NewValue))
		} else if c.NewValue != "" {
			sb.WriteString(fmt.Sprintf(": %s", c.NewValue))
		} else if c.OldValue != "" {
			sb.WriteString(fmt.Sprintf(": %s", c.OldValue))
		}
		if c.Note != "" {
			sb.WriteString(fmt.Sprintf(" (%s)", c.Note))
		}
		sb.WriteByte('\n')
	}
	if entry.TruncatedCount > 0 {
		sb.WriteString(fmt.Sprintf("    ... (+%d more changes)\n", entry.TruncatedCount))
	}
	return sb.String()
}

// WriteEntry appends a formatted LogEntry and rotates files when maxBytes is exceeded.
func (s *RotatingFileSink) WriteEntry(entry LogEntry) error {
	if s == nil || strings.TrimSpace(s.filePath) == "" {
		return nil
	}
	payload := []byte(FormatEntryLine(entry))

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o755); err != nil {
		return err
	}

	if fi, err := os.Stat(s.filePath); err == nil && fi.Size()+int64(len(payload)) > s.maxBytes {
		s.rotateLocked()
	}

	f, err := os.OpenFile(s.filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(payload)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func (s *RotatingFileSink) rotateLocked() {
	// Drop oldest backup first, then shift .2 -> .3, .1 -> .2, current -> .1
	oldest := fmt.Sprintf("%s.%d", s.filePath, s.maxBackups)
	_ = os.Remove(oldest)

	for i := s.maxBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", s.filePath, i)
		dst := fmt.Sprintf("%s.%d", s.filePath, i+1)
		if _, err := os.Stat(src); err == nil {
			_ = os.Rename(src, dst)
		}
	}
	if _, err := os.Stat(s.filePath); err == nil {
		_ = os.Rename(s.filePath, fmt.Sprintf("%s.1", s.filePath))
	}
}

// FilePath returns the active log file path.
func (s *RotatingFileSink) FilePath() string {
	if s == nil {
		return ""
	}
	return s.filePath
}

// ListLogFiles returns existing active and rotated log files ordered newest first.
func (s *RotatingFileSink) ListLogFiles() []string {
	if s == nil || strings.TrimSpace(s.filePath) == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []string
	if _, err := os.Stat(s.filePath); err == nil {
		out = append(out, s.filePath)
	}
	for i := 1; i <= s.maxBackups; i++ {
		cand := fmt.Sprintf("%s.%d", s.filePath, i)
		if _, err := os.Stat(cand); err == nil {
			out = append(out, cand)
		}
	}
	return out
}
