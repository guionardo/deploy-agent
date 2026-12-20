//go:build windows

package health

import (
	"syscall"

	"golang.org/x/sys/windows"
)

func availableSpace(path string) (uint64, error) {
	directory, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var freeBytes uint64
	if err := windows.GetDiskFreeSpaceEx(directory, &freeBytes, nil, nil); err != nil {
		return 0, err
	}
	return freeBytes, nil
}
