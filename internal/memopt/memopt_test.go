package memopt

import (
	"reflect"
	"sort"
	"testing"
)

func TestOptimizer_BackgroundForegroundTransitions(t *testing.T) {
	gcTarget := DefaultGCPercent
	var gcHistory []int
	reclaimCount := 0
	trimCount := 0

	opt := &Optimizer{
		setGCPercent: func(v int) int {
			prev := gcTarget
			gcTarget = v
			gcHistory = append(gcHistory, v)
			return prev
		},
		reclaimGo: func() {
			reclaimCount++
		},
		trimOS: func() TrimReport {
			trimCount++
			return TrimReport{SelfTrimmed: true, DescendantsFound: 2, DescendantsTrimmed: 2}
		},
	}

	if opt.IsBackground() {
		t.Fatalf("expected initial IsBackground=false")
	}

	// TrimIfBackground is a no-op while in foreground.
	if _, ran := opt.TrimIfBackground(); ran {
		t.Fatalf("expected TrimIfBackground to skip while foreground")
	}

	report := opt.EnterBackground()
	if !opt.IsBackground() {
		t.Fatalf("expected IsBackground=true after EnterBackground")
	}
	if !report.SelfTrimmed || report.DescendantsTrimmed != 2 {
		t.Errorf("unexpected report: %+v", report)
	}
	if gcTarget != BackgroundGCPercent {
		t.Errorf("gcTarget = %d, want %d", gcTarget, BackgroundGCPercent)
	}
	if reclaimCount != 1 || trimCount != 1 {
		t.Errorf("expected 1 reclaim & 1 trim, got %d / %d", reclaimCount, trimCount)
	}

	// Second delayed pass while still in background runs cleanly.
	if _, ran := opt.TrimIfBackground(); !ran {
		t.Fatalf("expected TrimIfBackground to run while in background")
	}
	if reclaimCount != 2 || trimCount != 2 {
		t.Errorf("expected 2 reclaims & 2 trims, got %d / %d", reclaimCount, trimCount)
	}

	// Returning to foreground restores original GC percent.
	opt.EnterForeground()
	if opt.IsBackground() {
		t.Fatalf("expected IsBackground=false after EnterForeground")
	}
	if gcTarget != DefaultGCPercent {
		t.Errorf("gcTarget = %d, want %d", gcTarget, DefaultGCPercent)
	}

	// Calling EnterForeground again is idempotent.
	opt.EnterForeground()
	if !reflect.DeepEqual(gcHistory, []int{BackgroundGCPercent, DefaultGCPercent}) {
		t.Errorf("unexpected gcHistory: %v", gcHistory)
	}
}

func TestCollectDescendantPIDs(t *testing.T) {
	tree := map[uint32][]uint32{
		100: {200, 201},
		200: {300, 301},
		300: {100, 301}, // cycle + duplicate should be ignored
		999: {1000},     // unrelated process tree
	}

	got := collectDescendantPIDs(100, tree)
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	want := []uint32{200, 201, 300, 301}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("collectDescendantPIDs = %v, want %v", got, want)
	}
}

func TestTrimProcessTreeWorkingSet_Smoke(t *testing.T) {
	// Ensures the real OS call does not crash or panic.
	_ = TrimProcessTreeWorkingSet()
}
