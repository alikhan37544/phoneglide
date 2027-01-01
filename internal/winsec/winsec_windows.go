//go:build windows

// Package winsec applies an explicit protected DACL to PhoneGlide's per-user
// config directory and token file on Windows using advapi32 directly (no
// external dependencies). POSIX builds use fileutil.Chmod instead.
package winsec

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procConvertStringSD      = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	procGetSecurityDacl      = advapi32.NewProc("GetSecurityDescriptorDacl")
	procSetNamedSecurityInfo = advapi32.NewProc("SetNamedSecurityInfoW")
	procLocalFree            = kernel32.NewProc("LocalFree")
)

const (
	seFileObject                     = 1
	daclSecurityInformation          = 0x00000004
	protectedDaclSecurityInformation = 0x80000000
	sddlRevision                     = 1
)

// SecurePath replaces path's DACL with a protected DACL granting full control
// only to the object owner (OW), SYSTEM (SY) and Administrators (BA). Directories
// use inheritable ACEs so files created inside them inherit the same protection.
func SecurePath(path string) error {
	if path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	sddl := "D:P(A;;FA;;;OW)(A;;FA;;;SY)(A;;FA;;;BA)"
	if info.IsDir() {
		sddl = "D:P(A;OICI;FA;;;OW)(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	}
	sddlPtr, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return err
	}
	var sd uintptr
	r1, _, callErr := procConvertStringSD.Call(
		uintptr(unsafe.Pointer(sddlPtr)),
		uintptr(sddlRevision),
		uintptr(unsafe.Pointer(&sd)),
		0,
	)
	if r1 == 0 {
		return fmt.Errorf("winsec: convert security descriptor: %v", callErr)
	}
	if sd == 0 {
		return errors.New("winsec: empty security descriptor")
	}
	defer procLocalFree.Call(sd)

	var present, defaulted int32
	var dacl uintptr
	r1, _, callErr = procGetSecurityDacl.Call(
		sd,
		uintptr(unsafe.Pointer(&present)),
		uintptr(unsafe.Pointer(&dacl)),
		uintptr(unsafe.Pointer(&defaulted)),
	)
	if r1 == 0 {
		return fmt.Errorf("winsec: read DACL from descriptor: %v", callErr)
	}
	if present == 0 || dacl == 0 {
		return errors.New("winsec: security descriptor has no DACL")
	}

	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r1, _, _ = procSetNamedSecurityInfo.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		uintptr(seFileObject),
		uintptr(daclSecurityInformation|protectedDaclSecurityInformation),
		0,
		0,
		dacl,
		0,
	)
	if r1 != 0 {
		return fmt.Errorf("winsec: set DACL on %s: %w", path, syscall.Errno(r1))
	}
	return nil
}
