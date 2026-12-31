package store

/*
#include <stdio.h>
#include <stdlib.h>
*/
import "C"
import "unsafe"

func renameExclusive(a, b string) error {
	x, y := C.CString(a), C.CString(b)
	defer C.free(unsafe.Pointer(x))
	defer C.free(unsafe.Pointer(y))
	if rc, err := C.renamex_np(x, y, C.RENAME_EXCL); rc != 0 {
		return err
	}
	return nil
}
