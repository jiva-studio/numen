//go:build windows

package machine

import (
	"unsafe"

	"golang.org/x/sys/windows"

	machinedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func readPlatformHardware() machinedomain.Specs {
	var hw machinedomain.Specs
	if total, available, err := readWindowsMemory(); err == nil {
		hw.TotalRAMMB = total
		hw.AvailableRAMMB = available
	}
	if cores, err := readWindowsCores(); err == nil && len(cores) > 0 {
		hw.PhysicalCPUs = len(cores)
		hw.PerformanceCPUs = countPerformanceCores(cores)
	}
	return hw
}

func readWindowsMemory() (total, available int64, err error) {
	procGlobalMemoryStatusEx := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	status := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	ret, _, callErr := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ret == 0 {
		return 0, 0, callErr
	}
	return checkedint.ClampUint64ToInt64(status.TotalPhys / bytesPerMB), checkedint.ClampUint64ToInt64(status.AvailPhys / bytesPerMB), nil
}

func readWindowsCores() ([]windowsCore, error) {
	procGetLogicalProcessorInfoEx := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetLogicalProcessorInformationEx")
	var size uint32
	// The first call reports the buffer size through ERROR_INSUFFICIENT_BUFFER.
	_, _, sizeErr := procGetLogicalProcessorInfoEx.Call(uintptr(windowsRelationProcessorCore), 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return nil, sizeErr
	}
	buffer := make([]byte, size)
	ret, _, err := procGetLogicalProcessorInfoEx.Call(uintptr(windowsRelationProcessorCore), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)))
	if ret == 0 {
		return nil, err
	}
	return parseWindowsCores(buffer[:size], int(unsafe.Sizeof(uintptr(0))))
}
