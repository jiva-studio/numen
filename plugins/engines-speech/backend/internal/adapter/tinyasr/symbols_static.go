//go:build numen_speech_static

package tinyasr

/*
#cgo android,arm64 LDFLAGS: ${SRCDIR}/../../../../library/android_arm64/libnumen_speech.a -lm -ldl
#cgo android,amd64 LDFLAGS: ${SRCDIR}/../../../../library/android_amd64/libnumen_speech.a -lm -ldl
#include <stdlib.h>
#include <string.h>

#define EACH(X) \
	X(numen_speech_open_model) X(numen_speech_list_languages) X(numen_speech_close_model) \
	X(numen_speech_open_live) X(numen_speech_push_live) X(numen_speech_finish_live) X(numen_speech_close_live) \
	X(numen_speech_open_file) X(numen_speech_push_file) X(numen_speech_finish_file) \
	X(numen_speech_read_piece) X(numen_speech_close_file) X(numen_speech_free_text)

// Only the addresses are read here, so the types of the arguments are left out.
#define DECLARE(name) extern void name(void);
EACH(DECLARE)

#define COMPARE(function) if (strcmp(name, #function) == 0) return (void *)function;
static void *numen_speech_find(const char *name) {
	EACH(COMPARE)
	return NULL;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

const isLinkedIn = true

var errNoSymbol = errors.New("the program has no such function")

func openSymbols(string) (findSymbol, error) {
	return func(name string) (uintptr, error) {
		text := C.CString(name)
		defer C.free(unsafe.Pointer(text))
		if address := C.numen_speech_find(text); address != nil {
			return uintptr(address), nil
		}
		return 0, errNoSymbol
	}, nil
}
