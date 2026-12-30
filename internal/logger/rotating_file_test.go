package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestRotatingFileSink_WritesAndRotates(t *testing.T) {
	dir := testutil.TempDir(t)
	logPath := filepath.Join(dir, "logs", "app.log")
	sink := NewRotatingFileSink(logPath, 200, 2)

	buf := NewLogBuffer(50)
	buf.SetFileSink(sink)

	for i := 0; i < 12; i++ {
		buf.AddStructured(LevelInfo, "backup", "123456", strings.Repeat("A", 40), []LogChange{
			{Kind: "file", Action: "add", Key: "autoexec.cfg", NewValue: "ok"},
		})
	}

	files := buf.ListLogFiles()
	if len(files) < 2 {
		t.Fatalf("expected rotated log files, got %v", files)
	}
	if len(files) > 3 { // active + 2 backups max
		t.Fatalf("exceeded max backups: %v", files)
	}
	// .3 should never exist when maxBackups == 2
	if _, err := os.Stat(logPath + ".3"); !os.IsNotExist(err) {
		t.Fatalf("unexpected 3rd backup file")
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read active log: %v", err)
	}
	if !strings.Contains(string(data), "[backup]") {
		t.Fatalf("expected structured category in active log, got %q", string(data))
	}
}
