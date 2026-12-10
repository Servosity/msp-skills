//go:build windows

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cliutil

import (
	"errors"
	"math"
	"os"
	"reflect"
	"runtime"

	"golang.org/x/sys/windows"
)

func openCredentialAt(parent *os.File, name string, writable bool) (*os.File, error) {
	n, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	attr := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(parent.Fd()), ObjectName: n, Attributes: windows.OBJ_CASE_INSENSITIVE}
	size := reflect.TypeFor[windows.OBJECT_ATTRIBUTES]().Size()
	if size > math.MaxUint32 {
		return nil, errors.New("Windows object attributes exceed the kernel length field")
	}
	attr.Length = uint32(size)
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	access := uint32(windows.FILE_GENERIC_READ)
	if writable {
		access |= windows.FILE_GENERIC_WRITE
	}
	err = windows.NtCreateFile(&handle, access, &attr, &status,
		nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_NON_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	runtime.KeepAlive(parent)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), name), nil
}

func checkSingleCredentialLockLink(f *os.File, _ os.FileInfo) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return err
	}
	if info.NumberOfLinks != 1 {
		return errors.New("credential lock requires a single link")
	}
	return nil
}
