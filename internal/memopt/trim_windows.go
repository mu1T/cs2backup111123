//go:build windows

package memopt

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procSetProcessWorkingSetSizeEx = kernel32.NewProc("SetProcessWorkingSetSizeEx")
)

const (
	// PROCESS_SET_QUOTA is required by SetProcessWorkingSetSizeEx.
	processAccessForTrim = windows.PROCESS_SET_QUOTA | windows.PROCESS_QUERY_LIMITED_INFORMATION
	// Passing (SIZE_T)-1 for both min and max instructs Windows to empty the working set
	// (equivalent to EmptyWorkingSet) without hard-capping future allocations.
	trimWorkingSetSentinel = ^uintptr(0)
)

// TrimProcessTreeWorkingSet trims the Windows physical RAM working set of the
// current Go process and all descendant processes (such as msedgewebview2.exe).
func TrimProcessTreeWorkingSet() TrimReport {
	var report TrimReport

	report.SelfTrimmed = trimHandleWorkingSet(windows.CurrentProcess())

	descendants := findDescendantPIDs(uint32(os.Getpid()))
	report.DescendantsFound = len(descendants)
	for _, pid := range descendants {
		handle, err := windows.OpenProcess(processAccessForTrim, false, pid)
		if err != nil {
			continue
		}
		if trimHandleWorkingSet(handle) {
			report.DescendantsTrimmed++
		}
		_ = windows.CloseHandle(handle)
	}

	return report
}

func trimHandleWorkingSet(handle windows.Handle) bool {
	if err := procSetProcessWorkingSetSizeEx.Find(); err != nil {
		return false
	}
	r1, _, _ := procSetProcessWorkingSetSizeEx.Call(
		uintptr(handle),
		trimWorkingSetSentinel,
		trimWorkingSetSentinel,
		0,
	)
	return r1 != 0
}

func findDescendantPIDs(rootPID uint32) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil
	}

	childrenByParent := make(map[uint32][]uint32)
	for {
		if entry.ProcessID != 0 && entry.ProcessID != entry.ParentProcessID {
			childrenByParent[entry.ParentProcessID] = append(childrenByParent[entry.ParentProcessID], entry.ProcessID)
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}

	return collectDescendantPIDs(rootPID, childrenByParent)
}
