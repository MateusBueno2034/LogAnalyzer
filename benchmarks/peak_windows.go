package main

import (
	"syscall"
	"unsafe"
)

type memoryCounters struct {
	size, pageFaults                                                                                                 uint32
	peakWorkingSet, workingSet, quotaPeakPaged, quotaPaged, quotaPeakNonPaged, quotaNonPaged, pageFile, peakPageFile uintptr
}

func peakWorkingSet() (uint64, error) {
	var counters memoryCounters
	counters.size = uint32(unsafe.Sizeof(counters))
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	call := syscall.NewLazyDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")
	status, _, err := call.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size))
	if status == 0 {
		return 0, err
	}
	return uint64(counters.peakWorkingSet), nil
}
