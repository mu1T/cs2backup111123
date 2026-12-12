//go:build !windows

package memopt

// TrimProcessTreeWorkingSet is a no-op on non-Windows platforms where
// Go's runtime.GC() + debug.FreeOSMemory() handles heap reclamation.
func TrimProcessTreeWorkingSet() TrimReport {
	return TrimReport{}
}
