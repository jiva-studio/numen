//go:build windows

package usercheck

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const verifierClass = "Windows.Security.Credentials.UI.UserConsentVerifier"

const pollInterval = 100 * time.Millisecond

// The slots of the vtables this file calls: IUnknown takes 0-2, IInspectable 3-5.
const (
	slotQueryInterface        = 0
	slotRelease               = 2
	slotCheckAvailability     = 6
	slotRequestForWindow      = 6
	slotAsyncStatus           = 7
	slotAsyncCancel           = 9
	slotAsyncOperationResults = 8
)

// AsyncStatus of IAsyncInfo.
const (
	asyncStarted   = 0
	asyncCompleted = 1
)

// The answers of CoInitializeEx that leave the thread in the multithreaded apartment.
const (
	errAlreadyInitialized = syscall.Errno(1)          // S_FALSE
	errOtherApartment     = syscall.Errno(0x80010106) // RPC_E_CHANGED_MODE
)

// The values of UserConsentVerifierAvailability that mean the person set up no check.
const (
	availabilityDeviceNotPresent     = 1
	availabilityNotConfiguredForUser = 2
	availabilityDisabledByPolicy     = 3
)

// UserConsentVerificationResult.
const (
	verificationVerified             = 0
	verificationDeviceNotPresent     = 1
	verificationNotConfiguredForUser = 2
	verificationDisabledByPolicy     = 3
	verificationDeviceBusy           = 4
	verificationRetriesExhausted     = 5
	verificationCanceled             = 6
)

func getUserConsentVerifierStaticsIID() windows.GUID {
	return windows.GUID{Data1: 0xaf4f3f91, Data2: 0x564c, Data3: 0x4ddc, Data4: [8]byte{0xb8, 0xb5, 0x97, 0x34, 0x47, 0x62, 0x7c, 0x65}}
}

func getUserConsentVerifierInteropIID() windows.GUID {
	return windows.GUID{Data1: 0x39e050c3, Data2: 0x4e74, Data3: 0x441a, Data4: [8]byte{0x8d, 0xc0, 0xb8, 0x11, 0x04, 0xdf, 0x94, 0x9c}}
}

func getAsyncInfoIID() windows.GUID {
	return windows.GUID{Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
}

func getVerificationOperationIID() windows.GUID {
	// IAsyncOperation<UserConsentVerificationResult>. Windows derives the IID of a parameterized interface as a
	// name-based UUID (SHA-1) of its signature: pinterface({9fc2b0bb-e446-44e2-aa61-9cab8f636af2};
	// enum(Windows.Security.Credentials.UI.UserConsentVerificationResult;i4)).
	return windows.GUID{Data1: 0xfd596ffd, Data2: 0x2318, Data3: 0x558f, Data4: [8]byte{0x9d, 0xbe, 0xd2, 0x1d, 0xf4, 0x37, 0x64, 0xa5}}
}

// procedures are the functions of the Windows Runtime this file calls.
type procedures struct {
	getFactory, createString, deleteString *windows.LazyProc
}

func loadProcedures() procedures {
	combase := windows.NewLazySystemDLL("combase.dll")
	return procedures{
		getFactory:   combase.NewProc("RoGetActivationFactory"),
		createString: combase.NewProc("WindowsCreateString"),
		deleteString: combase.NewProc("WindowsDeleteString"),
	}
}

func readHRESULT(hr, _ uintptr, _ syscall.Errno) error {
	// A method that answers an HRESULT reports its failure there alone; the error of the thread is not part of it.
	return newResultError(hr)
}

func readProcedureHRESULT(hr, _ uintptr, _ error) error { return newResultError(hr) }

func dropCount(uintptr, uintptr, syscall.Errno) {
	// IUnknown::Release answers the count of references left, which nothing here needs.
}

func newResultError(hr uintptr) error {
	// An HRESULT fills the low 32 bits of the register it is returned in.
	if hr&0x80000000 == 0 {
		return nil
	}
	return syscall.Errno(hr & 0xffffffff)
}

// comObject is a COM object: its first word points to its vtable.
type comObject struct{ vtable *[16]uintptr }

func (o *comObject) release() {
	dropCount(syscall.SyscallN(o.vtable[slotRelease], uintptr(unsafe.Pointer(o))))
}

func (o *comObject) query(iid windows.GUID) (*comObject, error) {
	var other *comObject
	err := readHRESULT(syscall.SyscallN(o.vtable[slotQueryInterface], uintptr(unsafe.Pointer(o)), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&other))))
	if err != nil {
		return nil, fmt.Errorf("query interface %s: %w", iid, err)
	}
	return other, nil
}

func checkUser(ctx context.Context, reason string) error {
	procs := loadProcedures()
	stop, err := startRuntime()
	if err != nil {
		return err
	}
	defer stop()
	present, err := readAvailability(ctx, procs)
	if err != nil {
		return err
	}
	if isCheckAbsent(present) {
		return nil
	}
	result, err := requestVerification(ctx, procs, getMessage(reason))
	if err != nil {
		return err
	}
	return readVerification(result)
}

func startRuntime() (func(), error) {
	runtime.LockOSThread()
	err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	if errors.Is(err, errOtherApartment) {
		return runtime.UnlockOSThread, nil
	}
	if err != nil && !errors.Is(err, errAlreadyInitialized) {
		runtime.UnlockOSThread()
		return nil, fmt.Errorf("start the Windows Runtime: %w", err)
	}
	return func() {
		windows.CoUninitialize()
		runtime.UnlockOSThread()
	}, nil
}

func getMessage(reason string) string {
	if reason == "" {
		return reason
	}
	first, size := utf8.DecodeRuneInString(reason)
	return string(unicode.ToUpper(first)) + reason[size:] + "."
}

func isCheckAbsent(present int32) bool {
	return present == availabilityDeviceNotPresent || present == availabilityNotConfiguredForUser ||
		present == availabilityDisabledByPolicy
}

func readVerification(result int32) error {
	switch result {
	case verificationVerified, verificationDeviceNotPresent, verificationNotConfiguredForUser, verificationDisabledByPolicy:
		return nil
	case verificationDeviceBusy:
		return newCheckError("Windows Hello is busy")
	case verificationRetriesExhausted:
		return newCheckError("Windows Hello was tried too many times")
	case verificationCanceled:
		return newCheckError("the check of Windows Hello was canceled")
	default:
		return newCheckError(fmt.Sprintf("Windows Hello answered %d", result))
	}
}

func readAvailability(ctx context.Context, procs procedures) (int32, error) {
	statics, err := getFactory(procs, getUserConsentVerifierStaticsIID())
	if err != nil {
		return 0, err
	}
	defer statics.release()
	var operation *comObject
	err = readHRESULT(syscall.SyscallN(statics.vtable[slotCheckAvailability], uintptr(unsafe.Pointer(statics)), uintptr(unsafe.Pointer(&operation))))
	if err != nil {
		return 0, fmt.Errorf("check the availability of Windows Hello: %w", err)
	}
	defer operation.release()
	return waitForResult(ctx, operation)
}

func requestVerification(ctx context.Context, procs procedures, message string) (result int32, err error) {
	interop, err := getFactory(procs, getUserConsentVerifierInteropIID())
	if err != nil {
		return 0, err
	}
	defer interop.release()
	text, err := createString(procs, message)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, deleteString(procs, text)) }()
	// A desktop app asks over its window; the foreground window is the one the person clicked in.
	iid := getVerificationOperationIID()
	var operation *comObject
	err = readHRESULT(syscall.SyscallN(interop.vtable[slotRequestForWindow], uintptr(unsafe.Pointer(interop)), uintptr(windows.GetForegroundWindow()), text,
		uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&operation))))
	if err != nil {
		return 0, fmt.Errorf("ask for Windows Hello: %w", err)
	}
	defer operation.release()
	return waitForResult(ctx, operation)
}

func getFactory(procs procedures, iid windows.GUID) (factory *comObject, err error) {
	name, err := createString(procs, verifierClass)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, deleteString(procs, name)) }()
	if callErr := readProcedureHRESULT(procs.getFactory.Call(name, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&factory)))); callErr != nil {
		return nil, fmt.Errorf("get the factory of %s: %w", verifierClass, callErr)
	}
	return factory, nil
}

func createString(procs procedures, text string) (uintptr, error) {
	chars, err := windows.UTF16FromString(text)
	if err != nil {
		return 0, err
	}
	var handle uintptr
	err = readProcedureHRESULT(procs.createString.Call(uintptr(unsafe.Pointer(&chars[0])), uintptr(len(chars)-1), uintptr(unsafe.Pointer(&handle))))
	if err != nil {
		return 0, fmt.Errorf("create a Windows Runtime string: %w", err)
	}
	return handle, nil
}

func deleteString(procs procedures, handle uintptr) error {
	return readProcedureHRESULT(procs.deleteString.Call(handle))
}

func waitForResult(ctx context.Context, operation *comObject) (int32, error) {
	info, err := operation.query(getAsyncInfoIID())
	if err != nil {
		return 0, err
	}
	defer info.release()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		var status int32
		if err := readHRESULT(syscall.SyscallN(info.vtable[slotAsyncStatus], uintptr(unsafe.Pointer(info)), uintptr(unsafe.Pointer(&status)))); err != nil {
			return 0, fmt.Errorf("read the status of Windows Hello: %w", err)
		}
		if status != asyncStarted {
			return readResult(operation, status)
		}
		select {
		case <-ctx.Done():
			// A canceled operation closes the dialog of Windows Hello.
			cancelErr := readHRESULT(syscall.SyscallN(info.vtable[slotAsyncCancel], uintptr(unsafe.Pointer(info))))
			return 0, errors.Join(newCheckError(ctx.Err().Error()), cancelErr)
		case <-ticker.C:
		}
	}
}

func readResult(operation *comObject, status int32) (int32, error) {
	if status != asyncCompleted {
		return 0, newCheckError(fmt.Sprintf("Windows Hello stopped with status %d", status))
	}
	var result int32
	if err := readHRESULT(syscall.SyscallN(operation.vtable[slotAsyncOperationResults], uintptr(unsafe.Pointer(operation)), uintptr(unsafe.Pointer(&result)))); err != nil {
		return 0, fmt.Errorf("read the answer of Windows Hello: %w", err)
	}
	return result, nil
}
