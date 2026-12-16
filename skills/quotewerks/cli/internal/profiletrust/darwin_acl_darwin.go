//go:build darwin

// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package profiletrust

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"reflect"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// Match the LP64 declarations in Apple's unistd.h and membership.h.
// Both functions consume their pointer arguments synchronously. The
// first reads attributes from the open descriptor, never a pathname.
type darwinAPI struct {
	fgetattrlist func(int32, *unix.Attrlist, *byte, uintptr, uint32) int32
	uidToUUID    func(uint32, *[16]byte) int32
}

// Release builds disable cgo. Bind only these two public libSystem APIs.
// RTLD_NOLOAD (dlfcn.h) requires the system image already in the process.
// Hold the reference for the lifetime of the cached functions.
var systemACL = sync.OnceValues(func() (darwinAPI, error) {
	var api darwinAPI
	t := reflect.TypeFor[unix.Attrlist]()
	common, ok := t.FieldByName("Commonattr")
	if !ok || t.Size() != 24 || common.Offset != 4 {
		return api, errDarwinACLDecode
	}
	const rtldNoLoad = 0x10
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL|rtldNoLoad)
	if err != nil {
		return api, err
	}
	getattr, err := purego.Dlsym(lib, "fgetattrlist")
	if err != nil {
		return api, err
	}
	membership, err := purego.Dlsym(lib, "mbr_uid_to_uuid")
	if err != nil {
		return api, err
	}
	purego.RegisterFunc(&api.fgetattrlist, getattr)
	purego.RegisterFunc(&api.uidToUUID, membership)
	return api, nil
})

func init() {
	activeDarwinACLReader = readDarwinFileSec
	activeDarwinOwnerUUID = darwinOwnerUUID
}

// Neither the file UUID nor the filesec owner is the membership UUID.
func darwinOwnerUUID(f *os.File) ([16]byte, error) {
	var zero, owner [16]byte
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return zero, err
	}
	runtime.KeepAlive(f)
	api, err := systemACL()
	if err != nil {
		return zero, err
	}
	if api.uidToUUID(st.Uid, &owner) != 0 || owner == zero {
		return zero, errors.New("cannot resolve profile owner UUID")
	}
	return owner, nil
}

func readDarwinFileSec(fd uintptr) ([]byte, error) {
	if fd > math.MaxInt32 {
		return nil, unix.EBADF
	}
	api, err := systemACL()
	if err != nil {
		return nil, err
	}
	// FSOPT_REPORT_FULLSIZE reports the full length even on truncation.
	// Never judge partial data. Bound retries and allocation independently.
	size := 4096
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, size)
		attr := unix.Attrlist{
			Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
			Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_EXTENDED_SECURITY | unix.ATTR_CMN_UUID,
		}
		if api.fgetattrlist(int32(fd), &attr, &buf[0], uintptr(len(buf)), unix.FSOPT_REPORT_FULLSIZE) != 0 {
			continue
		}
		need := binary.NativeEndian.Uint32(buf[:4])
		if need < 4 || need > 1<<20 {
			return nil, errDarwinACLDecode
		}
		if int(need) <= len(buf) {
			return buf[:need], nil
		}
		size = int(need)
	}
	return nil, errors.New("fgetattrlist failed or returned incomplete profile ACL data")
}
