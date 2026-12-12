package memopt

import (
	"runtime"
	"runtime/debug"
	"sync"
)

const (
	// DefaultGCPercent matches Go's standard GC target while the UI is active.
	DefaultGCPercent = 100
	// BackgroundGCPercent tightens Go heap growth while resident in the system tray.
	BackgroundGCPercent = 50
)

// TrimReport summarizes one OS working-set trim pass.
type TrimReport struct {
	SelfTrimmed       bool
	DescendantsFound  int
	DescendantsTrimmed int
}

// Optimizer coordinates Go heap reclamation and OS working-set trimming
// when the application transitions between foreground and tray residency.
type Optimizer struct {
	mu               sync.Mutex
	inBackground     bool
	prevGCPercent    int
	hasPrevGCPercent bool

	// Injectable hooks for deterministic unit tests.
	setGCPercent func(int) int
	reclaimGo    func()
	trimOS       func() TrimReport
}

// NewOptimizer creates a production memory optimizer.
func NewOptimizer() *Optimizer {
	return &Optimizer{
		setGCPercent: debug.SetGCPercent,
		reclaimGo: func() {
			runtime.GC()
			debug.FreeOSMemory()
		},
		trimOS: TrimProcessTreeWorkingSet,
	}
}

// SetBackgroundState synchronously updates the background flag and Go GC target
// without running blocking GC or OS working-set trims.
func (o *Optimizer) SetBackgroundState(bg bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if bg {
		if !o.inBackground {
			o.inBackground = true
			if o.setGCPercent != nil {
				o.prevGCPercent = o.setGCPercent(BackgroundGCPercent)
				o.hasPrevGCPercent = true
			}
		}
		return
	}

	if !o.inBackground {
		return
	}
	o.inBackground = false
	if o.setGCPercent != nil {
		target := DefaultGCPercent
		if o.hasPrevGCPercent {
			target = o.prevGCPercent
		}
		o.setGCPercent(target)
	}
}

// EnterBackground lowers Go GC target, releases unused Go heap pages, and trims
// OS working sets for the current process and its WebView2 child processes.
func (o *Optimizer) EnterBackground() TrimReport {
	o.SetBackgroundState(true)
	report, _ := o.TrimIfBackground()
	return report
}

// TrimIfBackground performs an additional GC + working-set trim pass only if
// the application is still resident in the background (e.g., right after the
// frontend finishes unmounting hibernated views/WebGL contexts).
func (o *Optimizer) TrimIfBackground() (TrimReport, bool) {
	o.mu.Lock()
	bg := o.inBackground
	reclaimGo := o.reclaimGo
	trimOS := o.trimOS
	o.mu.Unlock()

	if !bg {
		return TrimReport{}, false
	}
	if reclaimGo != nil {
		reclaimGo()
	}
	if trimOS != nil {
		return trimOS(), true
	}
	return TrimReport{}, true
}

// EnterForeground restores the previous Go GC target when the main window is shown again.
func (o *Optimizer) EnterForeground() {
	o.SetBackgroundState(false)
}

// IsBackground reports whether the optimizer is currently in background low-memory mode.
func (o *Optimizer) IsBackground() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.inBackground
}

// collectDescendantPIDs performs a BFS over a parent->children map starting at rootPID,
// returning all descendant PIDs without duplicates or cycles.
func collectDescendantPIDs(rootPID uint32, childrenByParent map[uint32][]uint32) []uint32 {
	if len(childrenByParent) == 0 {
		return nil
	}
	visited := map[uint32]struct{}{rootPID: {}}
	queue := []uint32{rootPID}
	var descendants []uint32

	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, child := range childrenByParent[curr] {
			if _, seen := visited[child]; seen {
				continue
			}
			visited[child] = struct{}{}
			descendants = append(descendants, child)
			queue = append(queue, child)
		}
	}
	return descendants
}
