//go:build darwin

package vzbridge

/*
#include "vnc.h"
#include <stdlib.h>
*/
import "C"

import (
	"runtime"
	"unsafe"

	"github.com/jaredfolkins/vmvz/internal/objc"
)

func NewVNCServer(vm objc.NSObject, port uint16, password string, hasPassword bool) unsafe.Pointer {
	var cPW *C.char
	if hasPassword {
		cPW = C.CString(password)
		defer C.free(unsafe.Pointer(cPW))
	}
	res := C.vmvz_newVNCServer(objc.Ptr(vm), C.uint16_t(port), cPW, C.bool(hasPassword))
	runtime.KeepAlive(vm)
	return res
}

func VNCServerPort(srv unsafe.Pointer) uint16 {
	return uint16(C.vmvz_vncServerPort(srv))
}

func StopVNCServer(srv unsafe.Pointer) {
	C.vmvz_stopVNCServer(srv)
}
