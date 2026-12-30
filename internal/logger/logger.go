package logger

import (
	"sync"
	"sync/atomic"
	"time"
)

// Log levels
const (
	LevelInfo    = "info"
	LevelSuccess = "success"
	LevelWarning = "warning"
	LevelError   = "error"
)

// DefaultMaxCapacity limits memory consumption per ADR 0002.
const DefaultMaxCapacity = 1000

// MaxChangesPerEntry caps per-log structured change items to avoid large IPC payloads.
const MaxChangesPerEntry = 80

// LogChange describes a single command, key-value, bind, flag, or file modification.
type LogChange struct {
	Kind     string `json:"kind"`
	Action   string `json:"action"`
	Key      string `json:"key"`
	OldValue string `json:"old_value,omitempty"`
	NewValue string `json:"new_value,omitempty"`
	Note     string `json:"note,omitempty"`
}

// LogEntry represents an individual log line.
type LogEntry struct {
	ID             int64       `json:"id"`
	Timestamp      string      `json:"timestamp"`
	Level          string      `json:"level"`
	Category       string      `json:"category,omitempty"`
	Target         string      `json:"target,omitempty"`
	Message        string      `json:"message"`
	Changes        []LogChange `json:"changes,omitempty"`
	TruncatedCount int         `json:"truncated_count,omitempty"`
}

// LogBuffer stores a bounded list of log entries in memory and optionally mirrors them
// to a size-rotating file sink on disk.
type LogBuffer struct {
	mu       sync.RWMutex
	entries  []LogEntry
	capacity int
	seq      int64
	sink     *RotatingFileSink
}

// SetFileSink attaches a rotating file sink that persists every newly added entry to disk.
func (b *LogBuffer) SetFileSink(sink *RotatingFileSink) {
	b.mu.Lock()
	b.sink = sink
	b.mu.Unlock()
}

// ListLogFiles returns active and rotated on-disk log file paths, if a file sink is attached.
func (b *LogBuffer) ListLogFiles() []string {
	b.mu.RLock()
	sink := b.sink
	b.mu.RUnlock()
	if sink == nil {
		return nil
	}
	return sink.ListLogFiles()
}

// NewLogBuffer initializes a thread-safe bounded log buffer.
func NewLogBuffer(capacity int) *LogBuffer {
	if capacity <= 0 {
		capacity = DefaultMaxCapacity
	}
	return &LogBuffer{
		entries:  make([]LogEntry, 0, capacity),
		capacity: capacity,
	}
}

// Add creates and appends a new LogEntry, evicting the oldest if capacity is exceeded.
func (b *LogBuffer) Add(level, message string) LogEntry {
	return b.AddStructured(level, "", "", message, nil)
}

// AddStructured creates and appends a LogEntry with optional category, target, and bounded change items.
func (b *LogBuffer) AddStructured(level, category, target, message string, changes []LogChange) LogEntry {
	id := atomic.AddInt64(&b.seq, 1)

	var bounded []LogChange
	truncated := 0
	if len(changes) > 0 {
		limit := len(changes)
		if limit > MaxChangesPerEntry {
			truncated = limit - MaxChangesPerEntry
			limit = MaxChangesPerEntry
		}
		bounded = make([]LogChange, limit)
		copy(bounded, changes[:limit])
	}

	entry := LogEntry{
		ID:             id,
		Timestamp:      time.Now().Format("15:04:05.000"),
		Level:          level,
		Category:       category,
		Target:         target,
		Message:        message,
		Changes:        bounded,
		TruncatedCount: truncated,
	}

	b.mu.Lock()
	if len(b.entries) >= b.capacity {
		// Evict oldest entries by slicing
		b.entries = b.entries[1:]
	}
	b.entries = append(b.entries, entry)
	sink := b.sink
	b.mu.Unlock()

	if sink != nil {
		_ = sink.WriteEntry(entry)
	}

	return entry
}

// GetAll returns a deep-enough copy of all current log entries.
func (b *LogBuffer) GetAll() []LogEntry {
	b.mu.RLock()
	defer b.mu.RUnlock()

	result := make([]LogEntry, len(b.entries))
	for i, e := range b.entries {
		if len(e.Changes) > 0 {
			c := make([]LogChange, len(e.Changes))
			copy(c, e.Changes)
			e.Changes = c
		}
		result[i] = e
	}
	return result
}

// Clear removes all log entries from the buffer.
func (b *LogBuffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.entries = b.entries[:0]
}
