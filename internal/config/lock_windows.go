//go:build windows

package config

import (
	"errors"
	"syscall"
)

// errSharingViolation is ERROR_SHARING_VIOLATION (not in package syscall).
const errSharingViolation syscall.Errno = 32

// lockFile opens path without sharing: a second open fails until the
// handle is closed, also when the process ends or crashes.
func lockFile(path string) (func(), error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if errors.Is(err, errSharingViolation) {
			return nil, ErrProfileInUse
		}
		return nil, err
	}
	return func() { _ = syscall.CloseHandle(h) }, nil
}
